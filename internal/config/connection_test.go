package config

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostgresConnectionRoundTrip(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		for _, secret := range []string{"simple", "sample secret", "'sample", `p@ss:/?#&=\word`} {
			db := DatabaseConfig{Driver: "postgres", Host: host, Port: 5432,
				Username: "db user", Password: secret, DBName: "back plane/?#"}
			parsed, err := pgconn.ParseConfig(db.DSN("Asia/Shanghai"))
			if err != nil {
				t.Fatalf("parse postgres connection: %v", err)
			}
			if parsed.Host != host || parsed.Port != 5432 || parsed.User != db.Username ||
				parsed.Password != secret || parsed.Database != db.DBName || parsed.RuntimeParams["TimeZone"] != "Asia/Shanghai" {
				t.Fatal("postgres connection fields changed after parsing")
			}
			if parsed.TLSConfig != nil {
				t.Fatal("postgres TLS default changed")
			}
		}
	}
}

func TestMySQLConnectionRoundTrip(t *testing.T) {
	db := DatabaseConfig{Driver: "mysql", Host: "::1", Port: 3306, Username: "backplane",
		Password: `sample 'p@ss:/?#&=\word`, DBName: "back plane/?#", Charset: "utf8mb4"}
	parsed, err := mysql.ParseDSN(db.DSN("Asia/Shanghai"))
	if err != nil {
		t.Fatalf("parse MySQL connection: %v", err)
	}
	if parsed.Addr != "[::1]:3306" || parsed.User != db.Username || parsed.Passwd != db.Password ||
		parsed.DBName != db.DBName || !parsed.ParseTime || parsed.Loc != time.Local || !strings.Contains(parsed.FormatDSN(), "charset=utf8mb4") {
		t.Fatal("MySQL connection fields changed after parsing")
	}
}

func TestRedisAddressSupportsIPv6(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1", "fe80::1%lo0"} {
		cfg := RedisConfig{Host: host, Port: 6379}
		gotHost, gotPort, err := net.SplitHostPort(cfg.Addr())
		if err != nil || gotHost != host || gotPort != "6379" {
			t.Fatalf("Redis address = %q, error %v", cfg.Addr(), err)
		}
	}
}
