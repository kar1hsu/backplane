package handler

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestCleanupUsesOperationLogRetention(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	settingsCache := setting.NewCache(cache.NewRedisStore(redisClient, ""))
	// This stale value would delete both older rows in every case.
	if err := settingsCache.Set(setting.OperationLogRetainDaysKey, "7"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		config     *model.SysConfig
		noTable    bool
		invalid    bool
		wantDelete bool
	}{
		{name: "missing"},
		{name: "disabled", config: &model.SysConfig{Type: "int", Value: "7"}},
		{name: "zero", config: &model.SysConfig{Enabled: true, Type: "int", Value: "0"}},
		{name: "extended", config: &model.SysConfig{Enabled: true, Type: "int", Value: "3650"}},
		{name: "active", config: &model.SysConfig{Enabled: true, Type: "int", Value: "30"}, wantDelete: true},
		{name: "wrong type", config: &model.SysConfig{Enabled: true, Type: "string", Value: "7"}, invalid: true},
		{name: "empty", config: &model.SysConfig{Enabled: true, Type: "int"}, invalid: true},
		{name: "invalid", config: &model.SysConfig{Enabled: true, Type: "int", Value: "7天"}, invalid: true},
		{name: "negative", config: &model.SysConfig{Enabled: true, Type: "int", Value: "-1"}, invalid: true},
		{name: "too large", config: &model.SysConfig{Enabled: true, Type: "int", Value: "3651"}, invalid: true},
		{name: "database error", noTable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"))
			if err != nil {
				t.Fatal(err)
			}
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = pool.Close() })
			if err := db.AutoMigrate(&model.SysOperationLog{}); err != nil {
				t.Fatal(err)
			}
			if !tc.noTable {
				if err := db.AutoMigrate(&model.SysConfig{}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.config != nil {
				tc.config.Key = setting.OperationLogRetainDaysKey
				if err := db.Create(tc.config).Error; err != nil {
					t.Fatal(err)
				}
			}
			old := model.SysOperationLog{Path: "/old"}
			old.CreatedAt = time.Now().AddDate(0, 0, -40)
			recent := model.SysOperationLog{Path: "/recent"}
			recent.CreatedAt = time.Now().AddDate(0, 0, -14)
			if err := db.Create(&[]model.SysOperationLog{old, recent}).Error; err != nil {
				t.Fatal(err)
			}

			settings := setting.NewReader(db, settingsCache)
			handle := Cleanup(zap.NewNop().Sugar(), settings, repository.NewOperationLogRepo(db))
			err = handle(t.Context(), asynq.NewTask(task.TypeCleanup, nil))
			if tc.noTable || tc.invalid {
				if err == nil || !strings.Contains(err.Error(), setting.OperationLogRetainDaysKey) ||
					errors.Is(err, setting.ErrOperationLogRetainDays) != tc.invalid {
					t.Fatalf("expected cleanup failure for %s, got %v", tc.name, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			var paths []string
			if err := db.Unscoped().Model(&model.SysOperationLog{}).Order("id").Pluck("path", &paths).Error; err != nil {
				t.Fatal(err)
			}
			want := []string{"/old", "/recent"}
			if tc.wantDelete {
				want = []string{"/recent"}
			}
			if !slices.Equal(paths, want) {
				t.Fatalf("paths = %v, want %v", paths, want)
			}
		})
	}
}
