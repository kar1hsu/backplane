package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kar1hsu/backplane/internal/config"
)

func TestServicesWriteSeparateLogFilesInOneDirectory(t *testing.T) {
	dir := t.TempDir()
	services := []string{"api", "admin", "worker", "scheduler", "migrate"}
	for _, service := range services {
		log, closeLog := New(service, config.LogConfig{Directory: dir, Format: "json"})
		log.Info("started " + service)
		closeLog()
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != len(services) {
		t.Fatalf("log directory contains %d files, want %d: %v", len(files), len(services), err)
	}
	for _, service := range services {
		data, err := os.ReadFile(filepath.Join(dir, service+".log"))
		if err != nil {
			t.Fatal(err)
		}
		var entry struct{ Service, Msg string }
		if err := json.Unmarshal(data, &entry); err != nil {
			t.Fatalf("%s.log should contain one JSON entry: %v", service, err)
		}
		if entry.Service != service || entry.Msg != "started "+service {
			t.Errorf("%s.log contains %+v", service, entry)
		}
	}
}
