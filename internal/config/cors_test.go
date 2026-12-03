package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadCORSOriginsServiceIsolation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	const yaml = `api:
  cors:
    allow_origins: [https://api.example.com]
admin:
  cors:
    allow_origins: []
`
	if err := os.WriteFile(file, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		key    string
		apiEnv string
		want   []string
	}{
		{name: "service YAML", key: "api", want: []string{"https://api.example.com"}},
		{name: "explicit empty list", key: "admin", want: []string{}},
		{name: "service environment overrides YAML", key: "api", apiEnv: " https://a.example.com, https://b.example.com  ", want: []string{"https://a.example.com", "https://b.example.com"}},
		{name: "absent service origins", key: "probe"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, key := range []string{"API_CORS_ALLOW_ORIGINS", "ADMIN_CORS_ALLOW_ORIGINS", "PROBE_CORS_ALLOW_ORIGINS"} {
				t.Setenv(key, "")
			}
			t.Setenv("API_CORS_ALLOW_ORIGINS", tt.apiEnv)
			v, err := Read(file, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ReadCORSOrigins(v, tt.key+".cors.allow_origins")
			if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("ReadCORSOrigins() = %#v, %v, want %#v", got, err, tt.want)
			}
		})
	}
}

func TestReadCORSOriginsRejectsMalformedValues(t *testing.T) {
	t.Setenv("API_CORS_ALLOW_ORIGINS", "")
	for _, value := range []string{`{}`, `[1]`, `[null]`, `[" "]`, `"https://example.com, "`} {
		t.Run(value, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(file, []byte("api:\n  cors:\n    allow_origins: "+value+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			v, err := Read(file, nil)
			if err != nil {
				t.Fatal(err)
			}
			const key = "api.cors.allow_origins"
			if _, err := ReadCORSOrigins(v, key); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("ReadCORSOrigins() error = %v, want %s error", err, key)
			}
		})
	}
}
