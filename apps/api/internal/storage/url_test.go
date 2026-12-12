package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicBase(t *testing.T) {
	for _, raw := range []string{"", "/", "//example.com/media", "uploads", "/api/../images", "/uploads/*file", "/uploads/:folder", "/files?cache=1", "ftp://cdn.example", "https://user:pass@example.com"} {
		if _, err := publicBase(raw); err == nil {
			t.Errorf("invalid public base %q accepted", raw)
		}
	}
	for _, raw := range []string{"/uploads", "/assets/img", "https://files.example.org", "https://cdn.example.org:9000/media"} {
		base, err := publicBase(" " + raw + "/ ")
		if err != nil || base != raw {
			t.Errorf("publicBase(%q) = %q, %v", raw, base, err)
		}
	}
}

func TestResolveURL(t *testing.T) {
	const req = "https://api.example:8080"
	const path = "/uploads/photo.jpg"
	const domain = "https://cdn.example"
	for _, tt := range []struct {
		url, setting, expectedDomain, full string
	}{
		{path, "", "", req + path},
		{path, "  " + domain + "/ ", domain, domain + path},
		{domain + path, req, req, domain + path},
		{path, "//assets.example", "", req + path},
		{path, domain + "/prefix", "", req + path},
		{path, "https://name@cdn.example", "", req + path},
	} {
		got, full := ResolveURL(tt.url, tt.setting, req)
		if got != tt.expectedDomain || full != tt.full {
			t.Errorf("ResolveURL(%q, %q) = %q, %q", tt.url, tt.setting, got, full)
		}
	}
}

func TestLocalOnlyPublishesUploadedFilesInsideRoot(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	store, err := NewLocal(LocalConfig{Directory: dir, PublicURL: "/uploads", AllowedTypes: testAllowedTypes(), MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("a", 32) + ".png"
	if err := os.WriteFile(filepath.Join(other, name), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "external")); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, name), filepath.Join(dir, "images", name)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"images/" + name, "external/" + name, "images/../external/" + name, ".hidden/" + name, "external\\assets/" + name} {
		if file, _, err := store.Open(invalid); err == nil {
			_ = file.Close()
			t.Errorf("opened %s", invalid)
		}
	}
	header := newFileHeader(t, "photo.jpg", "image/jpeg", []byte{0xff, 0xd8, 0xff, 0xdb})
	if _, err := store.Save(header, "external"); err == nil {
		t.Error("write outside upload directory succeeded")
	}
}
