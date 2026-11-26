package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerTrustedProxies(t *testing.T) {
	for _, tt := range []struct {
		name    string
		proxies []string
		wantErr bool
	}{
		{name: "none"},
		{name: "IP and CIDR", proxies: []string{"127.0.0.1", "10.0.0.0/8", "::1"}},
		{name: "invalid address", proxies: []string{"nginx"}, wantErr: true},
		{name: "invalid CIDR", proxies: []string{"10.0.0.0/33"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := (ServerConfig{TrustedProxies: tt.proxies}).Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() = %v, want error %t", err, tt.wantErr)
			}
		})
	}
}

func TestReadConfigEnvOverrides(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configFile, []byte("server:\n  port: 9000\ndatabase:\n  driver: mysql\n  dbname: backplane\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_HOST", "remote-db")
	t.Setenv("REDIS_DB", "4")
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	t.Setenv("SERVER_TRUSTED_PROXIES", "127.0.0.1,10.0.0.0/8")

	v, err := ReadConfig(configFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Host != "remote-db" || cfg.Redis.DB != 4 || cfg.Log.Directory != os.Getenv("LOG_DIRECTORY") {
		t.Error("common config did not pick up the environment overrides")
	}
	if got := strings.Join(cfg.Server.TrustedProxies, ","); got != "127.0.0.1,10.0.0.0/8" {
		t.Errorf("server.trusted_proxies = %q", got)
	}
}

func TestDatabaseRequiresDriverAndName(t *testing.T) {
	for _, cfg := range []DatabaseConfig{{Driver: "mysql"}, {DBName: "backplane"}} {
		if err := cfg.Validate(); err == nil {
			t.Error("Validate() accepted missing database configuration")
		}
	}
}
