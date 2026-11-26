package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateConfigJWTSecret(t *testing.T) {
	strongSecret := strings.Repeat("s", minJWTSecretLen)

	tests := []struct {
		name    string
		mode    string
		secret  string
		wantErr bool
	}{
		{name: "empty secret", mode: "debug", secret: "", wantErr: true},
		{name: "blank secret", mode: "debug", secret: strings.Repeat(" ", minJWTSecretLen), wantErr: true},
		{name: "default secret in debug mode", mode: "debug", secret: defaultJWTSecret, wantErr: true},
		{name: "default secret in release mode", mode: "release", secret: defaultJWTSecret, wantErr: true},
		{name: "padded default secret", mode: "release", secret: " " + defaultJWTSecret, wantErr: true},
		{name: "short secret in debug mode", mode: "debug", secret: strongSecret[:minJWTSecretLen-1], wantErr: true},
		{name: "strong secret in debug mode", mode: "debug", secret: strongSecret},
		{name: "strong secret in release mode", mode: "release", secret: strongSecret},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Server.Mode = tt.mode
			cfg.JWT.Secret = tt.secret

			err := validateConfig(cfg, ServiceAdmin)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			for _, service := range []Service{ServiceAPI, ServiceWorker, ServiceScheduler, ServiceMigrate} {
				if err := validateConfig(cfg, service); err != nil {
					t.Errorf("validateConfig(%s) error = %v", service, err)
				}
			}
		})
	}
}

func TestValidateConfigTrustedProxies(t *testing.T) {
	tests := []struct {
		name    string
		proxies []string
		wantErr bool
	}{
		{name: "none", proxies: nil},
		{name: "ip and cidr", proxies: []string{"127.0.0.1", "10.0.0.0/8", "::1"}},
		{name: "invalid entry", proxies: []string{"nginx"}, wantErr: true},
		{name: "invalid cidr", proxies: []string{"10.0.0.0/33"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Server.TrustedProxies = tt.proxies

			for _, service := range []Service{ServiceAPI, ServiceAdmin} {
				err := validateConfig(cfg, service)
				if (err != nil) != tt.wantErr {
					t.Errorf("validateConfig(%s) error = %v, wantErr %v", service, err, tt.wantErr)
				}
			}
		})
	}
}

func TestValidateConfigSeedAdminPassword(t *testing.T) {
	cfg := validConfig()
	cfg.Seed.AdminPassword = "short"
	if err := validateConfig(cfg, ServiceMigrate); err == nil {
		t.Fatal("validateConfig() accepted a too-short seed.admin_password")
	}
	for _, service := range []Service{ServiceAPI, ServiceAdmin, ServiceWorker, ServiceScheduler} {
		if err := validateConfig(cfg, service); err != nil {
			t.Errorf("validateConfig(%s) error = %v", service, err)
		}
	}
	cfg.Seed.AdminPassword = "long-enough"
	if err := validateConfig(cfg, ServiceMigrate); err != nil {
		t.Fatalf("validateConfig() error = %v", err)
	}
}

func TestInitConfigLegacyPortsAndEnvOverrides(t *testing.T) {
	previous := Cfg
	t.Cleanup(func() { Cfg = previous })
	for _, key := range []string{"SERVER_PORT", "SERVER_ADMIN_PORT", "JWT_SECRET", "LOG_DIRECTORY"} {
		t.Setenv(key, "")
	}
	cfgFile := filepath.Join(t.TempDir(), "config.yaml")
	const legacyConfig = "server:\n  port: 9000\ndatabase:\n  driver: mysql\n  dbname: backplane\n"
	if err := os.WriteFile(cfgFile, []byte(legacyConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if err := InitConfig(cfgFile, ServiceAPI); err != nil {
		t.Fatal(err)
	}
	if Cfg.Server.Port != 9000 || Cfg.Server.AdminPort != 8081 {
		t.Fatalf("unexpected API and admin ports %d and %d", Cfg.Server.Port, Cfg.Server.AdminPort)
	}

	t.Setenv("SERVER_PORT", "9100")
	t.Setenv("SERVER_ADMIN_PORT", "9101")
	t.Setenv("JWT_SECRET", strings.Repeat("s", minJWTSecretLen))
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	if err := InitConfig(cfgFile, ServiceAdmin); err != nil {
		t.Fatal(err)
	}
	if Cfg.Server.Port != 9100 || Cfg.Server.AdminPort != 9101 {
		t.Fatalf("unexpected overridden API and admin ports %d and %d", Cfg.Server.Port, Cfg.Server.AdminPort)
	}
	if Cfg.Log.Directory != os.Getenv("LOG_DIRECTORY") {
		t.Fatalf("log.directory = %q, want %q", Cfg.Log.Directory, os.Getenv("LOG_DIRECTORY"))
	}
}

func validConfig() Config {
	return Config{
		Server:   ServerConfig{Mode: "debug"},
		Database: DatabaseConfig{Driver: "mysql", DBName: "backplane"},
		JWT:      JWTConfig{Secret: strings.Repeat("s", minJWTSecretLen)},
	}
}
