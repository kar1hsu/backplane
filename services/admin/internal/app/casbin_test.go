package app

import (
	"path/filepath"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/app"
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
	previousDB, previousEnforcer := app.DB, Enforcer
	app.DB = db
	t.Cleanup(func() {
		_ = sqlDB.Close()
		app.DB, Enforcer = previousDB, previousEnforcer
	})
	modelPath := filepath.Join("..", "..", "config", "rbac_model.conf")

	if err := initCasbin(modelPath); err == nil {
		t.Fatal("initCasbin() succeeded with a missing policy table")
	}
	if db.Migrator().HasTable(&gormadapter.CasbinRule{}) {
		t.Fatal("initCasbin() created the policy table")
	}
	if err := db.AutoMigrate(&gormadapter.CasbinRule{}); err != nil {
		t.Fatalf("migrate policy table: %v", err)
	}
	if err := initCasbin(modelPath); err != nil {
		t.Fatalf("initCasbin() error = %v", err)
	}
	if added, err := Enforcer.AddPolicy("editor", "/admin/users/:id", "GET"); err != nil || !added {
		t.Fatalf("AddPolicy() = %v, %v", added, err)
	}
	if err := initCasbin(modelPath); err != nil {
		t.Fatalf("reload initCasbin() error = %v", err)
	}
	if allowed, err := Enforcer.Enforce("editor", "/admin/users/42", "GET"); err != nil || !allowed {
		t.Fatalf("Enforce() = %v, %v", allowed, err)
	}
}
