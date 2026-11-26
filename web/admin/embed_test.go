package admin

import (
	"io/fs"
	"os"
	"testing"
)

func TestAdminDistIncludesEveryBuildFile(t *testing.T) {
	dist := Dist()

	err := fs.WalkDir(os.DirFS("dist"), ".", func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}

		if _, err := fs.Stat(dist, filePath); err != nil {
			t.Errorf("frontend build file %q is not embedded: %v", filePath, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk frontend build directory: %v", err)
	}
}
