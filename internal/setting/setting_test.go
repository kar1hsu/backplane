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

	if got := reader.Get(ctx, "site.name"); got != "" {
		t.Fatalf("missing setting fallback = %q", got)
	}
	rows := []model.SysConfig{
		{Key: "site.name", Value: "Stored", Enabled: true},
		{Key: "log.operation_retain_days", Value: "17", Enabled: true},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, "site.name"); got != "Stored" {
		t.Fatalf("database read = %q", got)
	}
	if _, hit := cfgCache.Get("site.name"); hit {
		t.Fatal("a reader repopulated the shared cache from its own snapshot")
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
	if err := cfgCache.Set("user.allow_register", "true"); err != nil {
		t.Fatal(err)
	}
	if !reader.GetBool(ctx, "user.allow_register") || reader.GetInt64(ctx, "log.operation_retain_days") != 17 {
		t.Fatal("unexpected typed settings")
	}

	other := NewReader(testDatabase(t), testCache(t, redisServer, "other:"))
	if got := other.Get(ctx, "site.name"); got != "" {
		t.Fatalf("reader on another database and Redis namespace returned %q", got)
	}
	if got := reader.Get(ctx, "site.name"); got != "Stored" {
		t.Fatalf("first reader changed after constructing the second: %q", got)
	}
}

func TestReaderInactiveAndUnavailableSettings(t *testing.T) {
	ctx := t.Context()
	db := testDatabase(t)
	server := miniredis.RunT(t)
	cfgCache := testCache(t, server, "reader:")
	reader := NewReader(db, cfgCache)
	rows := []model.SysConfig{
		{Key: LoginFailLimitKey, Value: "19", Enabled: true},
		{Key: PasswordMinLengthKey, Value: "14", Enabled: true},
		{Key: LoginLockMinutesKey, Value: "31", Enabled: true},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := cfgCache.RefreshAll(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&rows[0]).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&rows[1]).Error; err != nil {
		t.Fatal(err)
	}
	if err := cfgCache.RefreshAll(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{LoginFailLimitKey, PasswordMinLengthKey} {
		if got := reader.Get(ctx, key); got != "" {
			t.Fatalf("inactive %s = %q", key, got)
		}
	}
	server.SetError("ERR unavailable")
	if got := reader.GetInt(ctx, LoginLockMinutesKey); got != 31 {
		t.Fatalf("database read with unavailable Redis = %d", got)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, LoginLockMinutesKey); got != "" {
		t.Fatalf("unavailable setting = %q", got)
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
