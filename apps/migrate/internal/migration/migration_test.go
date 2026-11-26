package migration

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/redis/go-redis/v9"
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
	if err := Run(file); err == nil || !strings.Contains(err.Error(), "seed.admin_password") {
		t.Fatalf("Run() error = %v, want seed password validation", err)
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
	if err := applySQLMigrations(db, "schema"); err != nil {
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
	if err := applySQLMigrations(db, "schema"); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasIndex(&gormadapter.CasbinRule{}, "idx_casbin_rule") {
		t.Fatal("missing policy unique index")
	}
	rule := gormadapter.CasbinRule{Ptype: "p", V0: "editor", V1: "/admin/users/:id", V2: "GET"}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db, "schema"); err != nil {
		t.Fatal(err)
	}
	var stored gormadapter.CasbinRule
	if err := db.First(&stored, rule.ID).Error; err != nil || stored != rule {
		t.Fatalf("existing policy after migration = %+v, %v", stored, err)
	}
}

func TestSQLSettingsRetainExistingValuesAndRefreshCache(t *testing.T) {
	db := setupSeedTest(t)
	custom := model.SysConfig{Key: "site.name", Value: "custom name", Type: "string"}
	deleted := model.SysConfig{Key: "site.logo", Value: "old logo", Type: "string"}
	if err := db.Create(&[]model.SysConfig{custom, deleted}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where(map[string]any{"key": deleted.Key}).Delete(&model.SysConfig{}).Error; err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	mini := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mini.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	settingsCache := setting.NewCache(cache.NewRedisStore(redisClient, "seed-test:"))
	if err := settingsCache.Set(custom.Key, "stale name"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := applySQLMigrations(db, "data"); err != nil {
			t.Fatalf("settings migration: %v", err)
		}
		if err := settingsCache.RefreshAll(ctx, db); err != nil {
			t.Fatalf("refresh migrated settings: %v", err)
		}
	}
	if value, found := settingsCache.Get(custom.Key); !found || value != custom.Value {
		t.Fatalf("cached site.name = %q, found %v; want %q", value, found, custom.Value)
	}
	var stored model.SysConfig
	if err := db.Unscoped().Where(map[string]any{"key": deleted.Key}).First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if !stored.DeletedAt.Valid || stored.Value != deleted.Value {
		t.Fatalf("historical setting was changed: %+v", stored)
	}
	var resourceDomain model.SysConfig
	if err := db.Where(map[string]any{"key": setting.ResourceDomainKey}).First(&resourceDomain).Error; err != nil {
		t.Fatal(err)
	}
	if !resourceDomain.Builtin || !resourceDomain.Editable || !resourceDomain.Enabled || resourceDomain.Revision != 1 {
		t.Fatalf("resource domain default was not seeded with its metadata: %+v", resourceDomain)
	}
}

func setupSeedTest(t *testing.T) *gorm.DB {
	t.Helper()

	db := setupMigrationTestDB(t)
	if err := applySQLMigrations(db, "schema"); err != nil {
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
