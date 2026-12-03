package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	adminconfig "github.com/kar1hsu/backplane/apps/admin/config"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInitCasbinLoadsPoliciesWithoutMigrating(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQLite pool: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	// Neither the default model nor policy reloads depend on the working directory.
	t.Chdir(t.TempDir())
	modelPath := ""

	if _, err := newEnforcer(db, modelPath); err == nil {
		t.Fatal("newEnforcer() succeeded with a missing policy table")
	}
	if db.Migrator().HasTable(&gormadapter.CasbinRule{}) {
		t.Fatal("newEnforcer() created the policy table")
	}
	if err := db.AutoMigrate(&gormadapter.CasbinRule{}); err != nil {
		t.Fatalf("migrate policy table: %v", err)
	}
	enforcer, err := newEnforcer(db, modelPath)
	if err != nil {
		t.Fatalf("newEnforcer() error = %v", err)
	}
	if added, err := enforcer.AddPolicy("editor", "/admin/users/:id", "GET"); err != nil || !added {
		t.Fatalf("AddPolicy() = %v, %v", added, err)
	}
	reloaded, err := newEnforcer(db, modelPath)
	if err != nil {
		t.Fatalf("reload newEnforcer() error = %v", err)
	}
	if allowed, err := reloaded.Enforce("editor", "/admin/users/42", "GET"); err != nil || !allowed {
		t.Fatalf("Enforce() = %v, %v", allowed, err)
	}
	customPath := filepath.Join(t.TempDir(), "custom.conf")
	custom := strings.Replace(adminconfig.RBACModel, "keyMatch2(r.obj, p.obj)", "r.obj == p.obj", 1)
	if err := os.WriteFile(customPath, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	overridden, err := newEnforcer(db, customPath)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, err := overridden.Enforce("editor", "/admin/users/42", "GET"); err != nil || allowed {
		t.Fatalf("custom model ignored: allowed=%v, error=%v", allowed, err)
	}
	if _, err := newEnforcer(db, customPath+".missing"); err == nil {
		t.Fatal("invalid explicit model path silently fell back to the default")
	}
}
