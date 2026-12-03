package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const minJWTSecretLen = 32
const defaultJWTSecret = "backplane-jwt-secret-key-change-in-production"

func TestValidateConfigJWTSecret(t *testing.T) {
	strongSecret := strings.Repeat("s", minJWTSecretLen)
	t.Setenv("JWT_SECRET", "")

	tests := []struct {
		name    string
		mode    string
		secret  string
		wantErr bool
	}{
		{name: "empty secret", mode: "debug", wantErr: true},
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
			cfgFile := writeTestConfig(t, fmt.Sprintf("server:\n  mode: %s\njwt:\n  secret: %q\n", tt.mode, tt.secret))
			_, err := LoadConfig(cfgFile)
			if (err != nil) != tt.wantErr || err != nil && !strings.Contains(err.Error(), "jwt.secret") {
				t.Fatalf("LoadConfig() error = %v, want JWT error: %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfigAdminPortAndEnvOverrides(t *testing.T) {
	for _, key := range []string{"SERVER_PORT", "SERVER_ADMIN_PORT", "JWT_SECRET", "LOG_DIRECTORY", "CASBIN_MODEL_PATH"} {
		t.Setenv(key, "")
	}
	t.Setenv("JWT_SECRET", strings.Repeat("s", minJWTSecretLen))

	defaultFile := writeTestConfig(t, "server:\n  port: 9000\n")
	cfg, err := LoadConfig(defaultFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8081 {
		t.Fatalf("default admin port = %d, want 8081", cfg.Port)
	}
	if cfg.Casbin.ModelPath != "" {
		t.Fatalf("default Casbin model path = %q, want embedded model", cfg.Casbin.ModelPath)
	}

	configFile := writeTestConfig(t, "server:\n  port: 9000\n  admin_port: 9001\n")
	t.Setenv("SERVER_PORT", "unused-api-setting")
	cfg, err = LoadConfig(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9001 {
		t.Fatalf("configured admin port = %d, want 9001", cfg.Port)
	}

	t.Setenv("SERVER_ADMIN_PORT", "9101")
	t.Setenv("CASBIN_MODEL_PATH", "/custom/rbac.conf")
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	cfg, err = LoadConfig(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9101 {
		t.Fatalf("admin port env override = %d, want 9101", cfg.Port)
	}
	if cfg.Casbin.ModelPath != "/custom/rbac.conf" {
		t.Fatalf("Casbin model path env override = %q", cfg.Casbin.ModelPath)
	}
	if cfg.Log.Directory != os.Getenv("LOG_DIRECTORY") {
		t.Fatalf("log.directory = %q, want %q", cfg.Log.Directory, os.Getenv("LOG_DIRECTORY"))
	}
}

func TestLoadConfigUsesOnlyAdminCORS(t *testing.T) {
	const yaml = `api:
  cors:
    allow_origins: {}
admin:
  cors:
    allow_origins: [https://admin.example.com]
`
	file := writeTestConfig(t, yaml)
	t.Setenv("JWT_SECRET", strings.Repeat("s", minJWTSecretLen))
	t.Setenv("API_CORS_ALLOW_ORIGINS", ",")
	t.Setenv("ADMIN_CORS_ALLOW_ORIGINS", " https://admin-a.example.com, https://admin-b.example.com ")
	cfg, err := LoadConfig(file)
	if err != nil || !slices.Equal(cfg.CORSOrigins, []string{"https://admin-a.example.com", "https://admin-b.example.com"}) {
		t.Fatalf("LoadConfig() origins = %v, error = %v", cfg.CORSOrigins, err)
	}
	t.Setenv("ADMIN_CORS_ALLOW_ORIGINS", ",")
	if _, err := LoadConfig(file); err == nil || !strings.Contains(err.Error(), "admin.cors.allow_origins") {
		t.Fatalf("LoadConfig() error = %v, want Admin CORS error", err)
	}
}

func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	const database = "database:\n  driver: mysql\n  dbname: backplane\n"
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte(content+database), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}
