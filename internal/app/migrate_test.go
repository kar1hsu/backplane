package app

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/pkg/utils"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSeedDataGeneratesAdminPassword(t *testing.T) {
	output := setupSeedTest(t, "")

	if err := SeedData(); err != nil {
		t.Fatalf("SeedData() error = %v", err)
	}

	match := regexp.MustCompile(`初始密码：(\S+)`).FindStringSubmatch(output.String())
	if match == nil {
		t.Fatalf("no password banner in output %q", output.String())
	}
	hash := adminPasswordHash(t)
	if !utils.CheckPassword(match[1], hash) {
		t.Fatal("printed password does not match the stored hash")
	}
	if utils.CheckPassword("admin123", hash) {
		t.Fatal("seed still uses the old fixed password admin123")
	}

	output.Reset()
	Cfg.Seed.AdminPassword = "different-password"
	if err := AutoMigrate(); err != nil {
		t.Fatalf("retry AutoMigrate() error = %v", err)
	}
	if err := SeedData(); err != nil {
		t.Fatalf("retry SeedData() error = %v", err)
	}
	if output.Len() != 0 || adminPasswordHash(t) != hash {
		t.Fatal("retry changed the initial admin credentials")
	}
}

func TestSeedDataUsesConfiguredAdminPassword(t *testing.T) {
	output := setupSeedTest(t, "configured-secret")

	if err := SeedData(); err != nil {
		t.Fatalf("SeedData() error = %v", err)
	}
	if !utils.CheckPassword("configured-secret", adminPasswordHash(t)) {
		t.Fatal("admin password is not seed.admin_password")
	}
	if strings.Contains(output.String(), "configured-secret") {
		t.Fatal("a configured password must not be printed")
	}
}

func TestInitCasbinLoadsPoliciesWithoutMigrating(t *testing.T) {
	setupMigrationTestDB(t)
	previousEnforcer := Enforcer
	t.Cleanup(func() { Enforcer = previousEnforcer })
	Cfg.Casbin.ModelPath = filepath.Join("..", "..", "config", "rbac_model.conf")

	if err := InitCasbin(); err == nil {
		t.Fatal("InitCasbin() succeeded with a missing policy table")
	}
	if DB.Migrator().HasTable(&gormadapter.CasbinRule{}) {
		t.Fatal("InitCasbin() created the policy table")
	}
	if err := AutoMigrate(); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	if !DB.Migrator().HasIndex(&gormadapter.CasbinRule{}, "idx_casbin_rule") {
		t.Fatal("migration did not create the policy unique index")
	}
	if err := InitCasbin(); err != nil {
		t.Fatalf("InitCasbin() error = %v", err)
	}
	if added, err := Enforcer.AddPolicy("editor", "/admin/users/:id", "GET"); err != nil || !added {
		t.Fatalf("AddPolicy() = %v, %v", added, err)
	}
	if err := AutoMigrate(); err != nil {
		t.Fatalf("retry AutoMigrate() error = %v", err)
	}
	if err := InitCasbin(); err != nil {
		t.Fatalf("reload InitCasbin() error = %v", err)
	}
	if allowed, err := Enforcer.Enforce("editor", "/admin/users/42", "GET"); err != nil || !allowed {
		t.Fatalf("Enforce() = %v, %v", allowed, err)
	}
}

func setupSeedTest(t *testing.T, adminPassword string) *bytes.Buffer {
	t.Helper()

	setupMigrationTestDB(t)
	previousOutput := seedPasswordOutput
	t.Cleanup(func() { seedPasswordOutput = previousOutput })
	Cfg.Seed.AdminPassword = adminPassword
	output := &bytes.Buffer{}
	seedPasswordOutput = output

	if err := AutoMigrate(); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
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
	previousDB, previousLog, previousCfg := DB, Log, Cfg
	t.Cleanup(func() {
		_ = sqlDB.Close()
		DB, Log, Cfg = previousDB, previousLog, previousCfg
	})
	DB = db
	Log = zap.NewNop().Sugar()
}

func adminPasswordHash(t *testing.T) string {
	t.Helper()
	var admin model.SysUser
	if err := DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatalf("load admin: %v", err)
	}
	return admin.Password
}
