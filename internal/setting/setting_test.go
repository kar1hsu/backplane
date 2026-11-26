package setting

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSettingReaderAndCacheRefresh(t *testing.T) {
	ctx := context.Background()
	db := testDatabase(t)
	redisServer := miniredis.RunT(t)
	cfgCache := testCache(t, redisServer, "app:")
	reader := NewReader(db, cfgCache)

	if got := reader.Get(ctx, "site.name"); got != "Backplane Admin" {
		t.Fatalf("missing setting fallback = %q", got)
	}
	for _, row := range Defaults() {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.SysConfig{}).Where(map[string]any{"key": "site.name"}).Update("value", "Stored").Error; err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, "site.name"); got != "Stored" {
		t.Fatalf("database read = %q", got)
	}
	if got := redisServer.HGet("app:config", "site.name"); got != "Stored" {
		t.Fatalf("cache backfill = %q", got)
	}
	if err := cfgCache.Set("site.name", "Cached"); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, "site.name"); got != "Cached" {
		t.Fatalf("cache read = %q", got)
	}
	if err := cfgCache.Set("deleted.setting", "stale"); err != nil {
		t.Fatal(err)
	}
	if err := cfgCache.RefreshAll(ctx, db); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, "site.name"); got != "Stored" {
		t.Fatalf("value after refresh = %q", got)
	}
	if _, exists := cfgCache.Get("deleted.setting"); exists {
		t.Fatal("a full refresh retained a deleted setting")
	}
	if err := cfgCache.Set("user.allow_register", "1"); err != nil {
		t.Fatal(err)
	}
	if !reader.GetBool(ctx, "user.allow_register") || reader.GetInt64(ctx, "log.operation_retain_days") != 30 {
		t.Fatal("unexpected typed settings")
	}

	other := NewReader(testDatabase(t), testCache(t, redisServer, "other:"))
	if got := other.Get(ctx, "site.name"); got != "Backplane Admin" {
		t.Fatalf("reader on another database and Redis namespace returned %q", got)
	}
	if got := reader.Get(ctx, "site.name"); got != "Stored" {
		t.Fatalf("first reader changed after constructing the second: %q", got)
	}
}

func testDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	return db
}
