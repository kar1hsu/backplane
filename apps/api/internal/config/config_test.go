package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kar1hsu/backplane/apps/api/internal/storage"
)

func TestLoadUsesSharedAndStorageConfig(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	contents := []byte("server:\n  port: 8123\n  admin_port: invalid\njwt:\n  expire: [invalid, admin, config]\n")
	if err := os.WriteFile(file, contents, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SERVER_PORT", "")
	t.Setenv("STORAGE_MAX_SIZE", "2")
	t.Setenv("STORAGE_DIRECTORY", filepath.Join(dir, "uploads"))
	t.Setenv("STORAGE_PUBLIC_URL", "")

	cfg, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8123 {
		t.Fatalf("server.port = %d, want 8123", cfg.Port)
	}
	t.Setenv("SERVER_PORT", "9100")
	override, err := Load(file)
	if err != nil || override.Port != 9100 {
		t.Fatalf("SERVER_PORT override: port %d, error %v", override.Port, err)
	}
	local := cfg.Storage.LocalConfig()
	if local.MaxBytes != 2*1024*1024 || local.Directory != filepath.Join(dir, "uploads") {
		t.Fatalf("storage config did not honor environment overrides: %+v", local)
	}
	if local.PublicURL != "/uploads" || local.AllowedTypes["png"] != "image/png" {
		t.Fatalf("storage defaults missing: %+v", local)
	}
}

func TestLoadRejectsInvalidTrustedProxies(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("server:\n  trusted_proxies: [proxy-hostname]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SERVER_TRUSTED_PROXIES", "")
	if _, err := Load(file); err == nil || !strings.Contains(err.Error(), "server.trusted_proxies") {
		t.Fatalf("Load() error = %v, want invalid trusted proxy error", err)
	}
}

func TestLoadUsesOnlyAPICORS(t *testing.T) {
	const yaml = `api:
  cors:
    allow_origins: [https://api.example.com]
admin:
  cors:
    allow_origins: {}
`
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("API_CORS_ALLOW_ORIGINS", "")
	t.Setenv("ADMIN_CORS_ALLOW_ORIGINS", ",")
	cfg, err := Load(file)
	if err != nil || !slices.Equal(cfg.CORSOrigins, []string{"https://api.example.com"}) {
		t.Fatalf("Load() origins = %v, error = %v", cfg.CORSOrigins, err)
	}
	t.Setenv("API_CORS_ALLOW_ORIGINS", ",")
	if _, err := Load(file); err == nil || !strings.Contains(err.Error(), "api.cors.allow_origins") {
		t.Fatalf("Load() error = %v, want API CORS error", err)
	}
}

func TestLoadUploadEnabled(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		env     string
		enabled bool
		invalid bool
	}{
		{name: "disabled by default"},
		{name: "enabled by YAML", yaml: "true", enabled: true},
		{name: "enabled by environment", env: "true", enabled: true},
		{name: "disabled by environment override", yaml: "true", env: "false"},
		{name: "invalid environment value", env: "enabled", invalid: true},
		{name: "numeric YAML value", yaml: "1", invalid: true},
		{name: "numeric environment value", env: "1", invalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("API_UPLOAD_ENABLED", tt.env)
			file := filepath.Join(t.TempDir(), "config.yaml")
			contents := "{}\n"
			if tt.yaml != "" {
				contents = "api:\n  upload:\n    enabled: " + tt.yaml + "\n"
			}
			if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}

			cfg, err := Load(file)
			if tt.invalid {
				if err == nil || !strings.Contains(err.Error(), "api.upload.enabled") {
					t.Fatalf("Load() error = %v, want api.upload.enabled validation error", err)
				}
				return
			}
			if err != nil || cfg.UploadEnabled != tt.enabled {
				t.Fatalf("Load() enabled = %t, error = %v, want enabled = %t", cfg.UploadEnabled, err, tt.enabled)
			}
		})
	}
}

func TestStorageMaxSizeDefaultAndExplicitNonpositive(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(file, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORAGE_DIRECTORY", filepath.Join(dir, "uploads"))
	for _, tt := range []struct {
		env       string
		wantBytes int64
	}{
		{env: "", wantBytes: 10 * 1024 * 1024},
		{env: "0"},
		{env: "-1", wantBytes: -1024 * 1024},
	} {
		t.Setenv("STORAGE_MAX_SIZE", tt.env)
		cfg, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		local := cfg.Storage.LocalConfig()
		if local.MaxBytes != tt.wantBytes {
			t.Errorf("STORAGE_MAX_SIZE=%q gives %d bytes, want %d", tt.env, local.MaxBytes, tt.wantBytes)
		}
		if _, err := storage.NewLocal(local); (err != nil) != (tt.wantBytes <= 0) {
			t.Errorf("STORAGE_MAX_SIZE=%q gives NewLocal() error %v", tt.env, err)
		}
	}
}

func TestServeLocalDefaultsToUploadAndCanBeOverridden(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	for _, tt := range []struct {
		upload, env, yaml string
		serve, invalid    bool
	}{
		{"false", "", "{}", false, false},
		{"true", "", "{}", true, false},
		{"false", "", "storage: {serve_local: true}", true, false},
		{"true", "false", "storage: {serve_local: true}", false, false},
		{"false", "yes", "{}", false, true},
	} {
		t.Setenv("API_UPLOAD_ENABLED", tt.upload)
		t.Setenv("STORAGE_SERVE_LOCAL", tt.env)
		if err := os.WriteFile(file, []byte(tt.yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(file)
		if (err != nil) != tt.invalid || cfg.ServeLocal != tt.serve {
			t.Fatalf("%+v: serve = %t, error = %v", tt, cfg.ServeLocal, err)
		}
	}
}
