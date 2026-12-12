// Command doctor checks the local Backplane configuration without starting services.
package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/spf13/viper"
)

const timeout = 3 * time.Second

func main() {
	file := flag.String("config", "", "config file path")
	vitePort := flag.Int("vite-port", 0, "also check the Vite development port")
	flag.Parse()
	if !check(os.Stdout, *file, *vitePort) {
		os.Exit(1)
	}
}

func check(out io.Writer, file string, vitePort int) bool {
	v, err := config.Read(file, func(v *viper.Viper) {
		v.SetDefault("server.port", 8080)
		v.SetDefault("server.admin_port", 8081)
		v.SetDefault("jwt.secret", "")
	})
	// Config decoding and driver errors can contain input values, including passwords.
	var cfg config.Config
	if err != nil || v.Unmarshal(&cfg) != nil {
		_, _ = fmt.Fprintln(out, "[FAIL] Could not read configuration. Check the config path, YAML and environment variable types.")
		return false
	}
	passed := true
	report := func(ok bool, item, problem string) {
		if ok {
			_, _ = fmt.Fprintln(out, "[OK]", item)
		} else {
			_, _ = fmt.Fprintln(out, "[FAIL]", item, "-", problem)
			passed = false
		}
	}
	_, _ = fmt.Fprintln(out, "[OK] Config", v.ConfigFileUsed())
	mode := cfg.Server.Mode
	report(mode == "debug" || mode == "release" || mode == "test", "server.mode", "use debug, release or test")
	report(cfg.Server.Validate() == nil, "server.trusted_proxies", "expected IP addresses or CIDRs")
	for _, key := range []string{"api.cors.allow_origins", "admin.cors.allow_origins"} {
		_, err := config.ReadCORSOrigins(v, key)
		report(err == nil, key, "expected a list of origins")
	}
	_, err = time.LoadLocation(cfg.Timezone)
	report(err == nil, "timezone", "expected an IANA time zone")
	secret := strings.TrimSpace(v.GetString("jwt.secret"))
	report(len(secret) >= 32 && secret != "backplane-jwt-secret-key-change-in-production",
		"jwt.secret", "set a non-default secret of at least 32 bytes")

	db := cfg.Database
	if db.Validate() != nil || (db.Driver != "postgres" && db.Driver != "mysql") ||
		db.Host == "" || !validPort(db.Port) || db.Username == "" {
		report(false, "Database", "check database.driver, host, port, username and dbname")
	} else {
		report(pingDatabase(context.Background(), db, cfg.Timezone), "Database ("+db.Driver+")", "ping failed, check connectivity and credentials")
	}
	if cfg.Redis.Host == "" || !validPort(cfg.Redis.Port) || cfg.Redis.DB < 0 {
		report(false, "Redis", "check redis.host, port and db")
	} else {
		report(pingRedis(cfg.Redis), "Redis", "ping failed, check connectivity, password and db")
	}

	used := make(map[int]string)
	for _, svc := range []struct {
		name string
		port int
		path string
	}{
		{"API", v.GetInt("server.port"), "/api/ready"},
		{"Admin", v.GetInt("server.admin_port"), "/admin/ready"},
		{"Vite", vitePort, "/"},
	} {
		if svc.name == "Vite" && vitePort == 0 {
			continue
		}
		label := fmt.Sprintf("%s port %d", svc.name, svc.port)
		switch {
		case !validPort(svc.port):
			report(false, label, "expected 1 to 65535")
		case used[svc.port] != "":
			report(false, label, "conflicts with "+used[svc.port])
		default:
			used[svc.port] = svc.name
			if freePort(svc.port, svc.name == "Vite") {
				report(true, label+" available", "")
			} else if running(svc.port, svc.path) {
				report(true, label+" already running", "")
			} else {
				report(false, label, "cannot bind, port in use or service not ready")
			}
		}
	}
	return passed
}

func validPort(port int) bool { return port >= 1 && port <= 65535 }

func pingDatabase(ctx context.Context, cfg config.DatabaseConfig, timezone string) bool {
	driver := cfg.Driver
	if driver == "postgres" {
		driver = "pgx"
	}
	db, err := sql.Open(driver, cfg.DSN(timezone))
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return db.PingContext(ctx) == nil
}

func pingRedis(cfg config.RedisConfig) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client, err := cache.Open(ctx, cfg)
	if err != nil {
		return false
	}
	_ = client.Close()
	return true
}

func freePort(port int, localOnly bool) bool {
	// macOS may allow a wildcard bind over an existing loopback listener.
	hosts := []string{"127.0.0.1"}
	if !localOnly {
		hosts = append(hosts, "")
	}
	for _, host := range hosts {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return false
		}
		_ = listener.Close()
	}
	return true
}

func running(port int, path string) bool {
	client := http.Client{
		Timeout:       timeout,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	if err != nil {
		return false
	}
	if path == "/" {
		return bytes.Contains(body, []byte("/@vite/client")) && bytes.Contains(body, []byte("/backplane.svg"))
	}
	var result struct {
		Data struct {
			Status string
			Checks server.DependencyStatus
		}
	}
	return json.Unmarshal(body, &result) == nil && result.Data.Status == "ok" && result.Data.Checks.Ready()
}
