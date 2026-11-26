package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRunRejectsShortSeedPasswordBeforeConnecting(t *testing.T) {
	t.Setenv("SEED_ADMIN_PASSWORD", "short")
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(file); err == nil || !strings.Contains(err.Error(), "seed.admin_password") {
		t.Fatalf("run() error = %v, want seed password validation", err)
	}
}

func TestSeedDataGeneratesAdminPassword(t *testing.T) {
	output := setupSeedTest(t)

	if err := seedData(""); err != nil {
		t.Fatalf("seedData() error = %v", err)
	}

	match := regexp.MustCompile(`初始密码：(\S+)`).FindStringSubmatch(output.String())
	if match == nil {
		t.Fatalf("no password banner in output %q", output.String())
	}
	hash := adminPasswordHash(t)
	if !password.Check(match[1], hash) {
		t.Fatal("printed password does not match the stored hash")
	}
	if password.Check("admin123", hash) {
		t.Fatal("seed still uses the old fixed password admin123")
	}

	output.Reset()
	if err := autoMigrate(); err != nil {
		t.Fatalf("retry autoMigrate() error = %v", err)
	}
	if err := seedData("different-password"); err != nil {
		t.Fatalf("retry seedData() error = %v", err)
	}
	if output.Len() != 0 || adminPasswordHash(t) != hash {
		t.Fatal("retry changed the initial admin credentials")
	}
}

func TestSeedDataUsesConfiguredAdminPassword(t *testing.T) {
	output := setupSeedTest(t)

	if err := seedData("configured-secret"); err != nil {
		t.Fatalf("seedData() error = %v", err)
	}
	if !password.Check("configured-secret", adminPasswordHash(t)) {
		t.Fatal("admin password is not seed.admin_password")
	}
	if strings.Contains(output.String(), "configured-secret") {
		t.Fatal("a configured password must not be printed")
	}
}

func TestMigrationRetainsCasbinPolicy(t *testing.T) {
	setupMigrationTestDB(t)
	if err := autoMigrate(); err != nil {
		t.Fatal(err)
	}
	if !app.DB.Migrator().HasIndex(&gormadapter.CasbinRule{}, "idx_casbin_rule") {
		t.Fatal("missing policy unique index")
	}
	rule := gormadapter.CasbinRule{Ptype: "p", V0: "editor", V1: "/admin/users/:id", V2: "GET"}
	if err := app.DB.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	if err := autoMigrate(); err != nil {
		t.Fatal(err)
	}
	var stored gormadapter.CasbinRule
	if err := app.DB.First(&stored, rule.ID).Error; err != nil || stored != rule {
		t.Fatalf("existing policy after migration = %+v, %v", stored, err)
	}
}

func setupSeedTest(t *testing.T) *bytes.Buffer {
	t.Helper()

	setupMigrationTestDB(t)
	previousOutput := seedPasswordOutput
	t.Cleanup(func() { seedPasswordOutput = previousOutput })
	output := &bytes.Buffer{}
	seedPasswordOutput = output

	if err := autoMigrate(); err != nil {
		t.Fatalf("autoMigrate() error = %v", err)
	}
	return output
}

func setupMigrationTestDB(t *testing.T) {
	t.Helper()

	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQLite pool: %v", err)
	}
	previousDB, previousLog := app.DB, app.Log
	t.Cleanup(func() {
		_ = sqlDB.Close()
		app.DB, app.Log = previousDB, previousLog
	})
	app.DB = db
	app.Log = zap.NewNop().Sugar()
}

func adminPasswordHash(t *testing.T) string {
	t.Helper()
	var admin model.SysUser
	if err := app.DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatalf("load admin: %v", err)
	}
	return admin.Password
}
