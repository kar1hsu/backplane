package migration

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRunRejectsInvalidSeedPasswordBeforeConnecting(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, password := range []string{"short", "密码太短", strings.Repeat("x", 73), strings.Repeat("密", 25)} {
		t.Setenv("SEED_ADMIN_PASSWORD", password)
		if err := Run(file); err == nil || !strings.Contains(err.Error(), "seed.admin_password") {
			t.Fatalf("Run() error = %v, want seed password validation", err)
		}
	}
}

func TestStatusSkipsSeedPasswordValidation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEED_ADMIN_PASSWORD", "short")
	t.Setenv("DATABASE_DBNAME", "status")
	t.Setenv("DATABASE_DRIVER", "unsupported")
	if err := Status(file); err == nil || !strings.Contains(err.Error(), "unsupported database driver") {
		t.Fatalf("Status() error = %v, want database validation", err)
	}
}

func TestSeedDataGeneratesAdminPassword(t *testing.T) {
	db := setupSeedTest(t)
	log := zap.NewNop().Sugar()
	var output bytes.Buffer

	if err := seedData(db, log, &output, ""); err != nil {
		t.Fatalf("seedData() error = %v", err)
	}

	match := regexp.MustCompile(`初始密码：(\S+)`).FindStringSubmatch(output.String())
	if match == nil {
		t.Fatalf("no password banner in output %q", output.String())
	}
	hash := adminPasswordHash(t, db)
	if !password.Check(match[1], hash) {
		t.Fatal("printed password does not match the stored hash")
	}
	if password.Check("admin123", hash) {
		t.Fatal("seed still uses the old fixed password admin123")
	}

	output.Reset()
	if err := applySQLMigrations(db); err != nil {
		t.Fatalf("retry schema migration error = %v", err)
	}
	if err := seedData(db, log, &output, "different-password"); err != nil {
		t.Fatalf("retry seedData() error = %v", err)
	}
	if output.Len() != 0 || adminPasswordHash(t, db) != hash {
		t.Fatal("retry changed the initial admin credentials")
	}
}

func TestSeedDataUsesConfiguredAdminPassword(t *testing.T) {
	db := setupSeedTest(t)
	var output bytes.Buffer

	if err := seedData(db, zap.NewNop().Sugar(), &output, "configured-secret"); err != nil {
		t.Fatalf("seedData() error = %v", err)
	}
	if !password.Check("configured-secret", adminPasswordHash(t, db)) {
		t.Fatal("admin password is not seed.admin_password")
	}
	if strings.Contains(output.String(), "configured-secret") {
		t.Fatal("a configured password must not be printed")
	}
}

func TestMigrationRetainsCasbinPolicy(t *testing.T) {
	db := setupMigrationTestDB(t)
	if err := applySQLMigrations(db); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasIndex(&gormadapter.CasbinRule{}, "idx_casbin_rule") {
		t.Fatal("missing policy unique index")
	}
	rule := gormadapter.CasbinRule{Ptype: "p", V0: "editor", V1: "/" + strings.Repeat("a", 254), V2: "GET"}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db); err != nil {
		t.Fatal(err)
	}
	var stored gormadapter.CasbinRule
	if err := db.First(&stored, rule.ID).Error; err != nil || stored != rule {
		t.Fatalf("existing policy after migration = %+v, %v", stored, err)
	}
}

func setupSeedTest(t *testing.T) *gorm.DB {
	t.Helper()

	db := setupMigrationTestDB(t)
	if err := applySQLMigrations(db); err != nil {
		t.Fatalf("schema migration error = %v", err)
	}
	return db
}

func setupMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := "file:" + strings.ReplaceAll(t.Name(), "/", "_") + "?mode=memory&cache=shared&_pragma=foreign_keys(1)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQLite pool: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func adminPasswordHash(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var admin model.SysUser
	if err := db.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatalf("load admin: %v", err)
	}
	return admin.Password
}
