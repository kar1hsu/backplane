package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/kar1hsu/backplane/internal/config"
)

func TestCheckUsesConfigAndEnvironmentWithoutExposingSecrets(t *testing.T) {
	mini := miniredis.RunT(t)
	mini.RequireAuth("test-redis-password")
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("server:\n  mode: invalid\n  trusted_proxies: [bad]\ntimezone: invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SERVER_MODE", "debug")
	t.Setenv("SERVER_TRUSTED_PROXIES", "")
	t.Setenv("TIMEZONE", "")
	t.Setenv("JWT_SECRET", "short-secret")
	t.Setenv("DATABASE_DRIVER", "unsupported")
	t.Setenv("DATABASE_PASSWORD", "test-db-password")
	t.Setenv("REDIS_HOST", mini.Host())
	t.Setenv("REDIS_PORT", mini.Port())
	t.Setenv("REDIS_PASSWORD", "test-redis-password")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("SERVER_PORT", "0")
	t.Setenv("SERVER_ADMIN_PORT", "65536")
	var out bytes.Buffer
	if check(&out, file, -1) {
		t.Fatal("invalid configuration passed")
	}
	for _, want := range []string{
		"[OK] server.mode", "[FAIL] server.trusted_proxies", "[FAIL] timezone",
		"[FAIL] jwt.secret", "[FAIL] Database", "[OK] Redis",
		"[FAIL] API port 0", "[FAIL] Admin port 65536", "[FAIL] Vite port -1",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if len(mini.DB(2).Keys()) != 0 {
		t.Fatal("Redis check wrote keys")
	}
	for _, secret := range []string{"short-secret", "test-db-password", "test-redis-password"} {
		if strings.Contains(out.String(), secret) {
			t.Error("diagnostics leaked credentials")
		}
	}
	out.Reset()
	t.Setenv("DATABASE_PORT", "private-invalid-port")
	if check(&out, file, 0) || strings.Contains(out.String(), "private-invalid-port") {
		t.Error("malformed setting was ignored or exposed")
	}
}

func TestLocalPorts(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ready":
			_, _ = io.WriteString(w, `{"data":{"status":"ok","checks":{"database":"up","redis":"up"}}}`)
		case "/admin/ready":
			_, _ = io.WriteString(w, `{"data":{"status":"ok"}}`)
		case "/":
			_, _ = io.WriteString(w, `<script src="/@vite/client"></script><link href="/backplane.svg">`)
		default:
			http.Redirect(w, r, "/api/ready", http.StatusFound)
		}
	}))
	defer ts.Close()
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	if freePort(port, false) || freePort(port, true) {
		t.Fatal("occupied port marked available")
	}
	if !running(port, "/api/ready") || !running(port, "/") || running(port, "/admin/ready") || running(port, "/redirect") {
		t.Fatal("failed to distinguish ready services from unrelated responses")
	}
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_DRIVER", "invalid")
	t.Setenv("REDIS_PORT", "0")
	t.Setenv("SERVER_PORT", strconv.Itoa(port))
	t.Setenv("SERVER_ADMIN_PORT", strconv.Itoa(port))
	var out bytes.Buffer
	if check(&out, file, 0) || !strings.Contains(out.String(), "already running") || !strings.Contains(out.String(), "conflicts with API") {
		t.Fatalf("missing port conflict: %s", out.String())
	}
	ts.Close()
	if !freePort(port, true) {
		t.Fatal("released port marked occupied")
	}
}

func TestPingDatabaseRejectsNonDatabaseListener(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	for _, driver := range []string{"postgres", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			db := config.DatabaseConfig{Driver: driver, Host: "127.0.0.1", Port: server.Listener.Addr().(*net.TCPAddr).Port,
				Username: "test", DBName: "test", Charset: "utf8mb4"}
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			if pingDatabase(ctx, db, "UTC") {
				t.Fatal("ping accepted a non-database listener")
			}
		})
	}
}
