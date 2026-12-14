package config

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

func TestReadEnvOverrides(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configFile, []byte("server:\n  port: 9000\ndatabase:\n  driver: mysql\n  dbname: backplane\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_HOST", "remote-db")
	t.Setenv("REDIS_DB", "4")
	t.Setenv("REDIS_KEY_PREFIX", "ci:")
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	t.Setenv("SERVER_TRUSTED_PROXIES", "127.0.0.1,10.0.0.0/8")

	v, err := Read(configFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Host != "remote-db" || cfg.Redis.DB != 4 || cfg.Redis.KeyPrefix != "ci:" || cfg.Log.Directory != os.Getenv("LOG_DIRECTORY") {
		t.Error("common config did not pick up the environment overrides")
	}
	if got := strings.Join(cfg.Server.TrustedProxies, ","); got != "127.0.0.1,10.0.0.0/8" {
		t.Errorf("server.trusted_proxies = %q", got)
	}
}

func TestReadDatabaseDefaults(t *testing.T) {
	for _, key := range []string{"DATABASE_DRIVER", "DATABASE_PORT", "DATABASE_USERNAME"} {
		t.Setenv(key, "")
	}
	for _, tt := range []struct {
		name     string
		yaml     string
		env      map[string]string
		driver   string
		port     int
		username string
	}{
		{
			name:     "defaults to postgres",
			yaml:     "database:\n  dbname: backplane\n",
			driver:   "postgres",
			port:     5432,
			username: "backplane",
		},
		{
			name:   "uses mysql port for explicit mysql",
			yaml:   "database:\n  driver: mysql\n",
			driver: "mysql",
			port:   3306,
		},
		{
			name:   "uses mysql port for environment driver",
			yaml:   "database:\n  driver: postgres\n",
			env:    map[string]string{"DATABASE_DRIVER": "mysql"},
			driver: "mysql",
			port:   3306,
		},
		{
			name:     "preserves explicit connection fields",
			yaml:     "database:\n  port: 15432\n  username: local_user\n",
			driver:   "postgres",
			port:     15432,
			username: "local_user",
		},
		{
			name:     "honors environment connection fields",
			yaml:     "database:\n  driver: mysql\n  port: 3307\n  username: local_user\n",
			env:      map[string]string{"DATABASE_PORT": "13306", "DATABASE_USERNAME": "remote_user"},
			driver:   "mysql",
			port:     13306,
			username: "remote_user",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			cfgFile := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(cfgFile, []byte(tt.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			v, err := Read(cfgFile, nil)
			if err != nil {
				t.Fatal(err)
			}
			var cfg Config
			if err := v.Unmarshal(&cfg); err != nil {
				t.Fatal(err)
			}
			db := cfg.Database
			if db.Driver != tt.driver || db.Port != tt.port || db.Username != tt.username {
				t.Fatalf("database driver, port, username = %q, %d, %q; want %q, %d, %q",
					db.Driver, db.Port, db.Username, tt.driver, tt.port, tt.username)
			}
		})
	}
}

func TestDatabaseRequiresDriverAndName(t *testing.T) {
	for _, cfg := range []DatabaseConfig{{Driver: "mysql"}, {DBName: "backplane"}} {
		if err := cfg.Validate(); err == nil {
			t.Error("Validate() accepted missing database configuration")
		}
	}
}
