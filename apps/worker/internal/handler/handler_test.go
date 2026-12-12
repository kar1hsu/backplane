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

	zero, one := int64(0), int64(1)
	for _, tc := range []struct {
		name       string
		config     *model.SysConfig
		noTable    bool
		invalid    bool
		deleted    *int64
		skipReason string
	}{
		{name: "missing", skipReason: "未配置操作日志保留天数"},
		{name: "disabled", config: &model.SysConfig{Type: "int", Value: "7"}, skipReason: "操作日志保留天数配置已停用"},
		{name: "zero", config: &model.SysConfig{Enabled: true, Type: "int", Value: "0"}, skipReason: "操作日志保留天数设为 0"},
		{name: "extended", config: &model.SysConfig{Enabled: true, Type: "int", Value: "3650"}, deleted: &zero},
		{name: "active", config: &model.SysConfig{Enabled: true, Type: "int", Value: "30"}, deleted: &one},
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
			var run task.Execution
			observed := executions(func(r task.Execution) { run = r })(handle)
			err = observed.ProcessTask(t.Context(), asynq.NewTask(task.TypeCleanup, nil))
			if tc.noTable || tc.invalid {
				if err == nil || !strings.Contains(err.Error(), setting.OperationLogRetainDaysKey) ||
					errors.Is(err, setting.ErrOperationLogRetainDays) != tc.invalid {
					t.Fatalf("expected cleanup failure for %s, got %v", tc.name, err)
				}
				reason := "读取操作日志保留天数失败"
				if tc.invalid {
					reason = setting.ErrOperationLogRetainDays.Error()
				}
				if run.Status != "failed" || run.Reason != reason || run.Deleted != nil || strings.Contains(err.Error(), "sys_config") {
					t.Fatalf("unexpected failure details: %+v, %v", run, err)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if tc.deleted == nil {
				if run.Status != "skipped" || run.Reason != tc.skipReason || run.Deleted != nil {
					t.Fatalf("expected skipped cleanup, got %+v", run)
				}
			} else if run.Status != "success" || run.Reason != "" || run.Deleted == nil || *run.Deleted != *tc.deleted {
				t.Fatalf("expected %d deletions, got %+v", *tc.deleted, run)
			}
			var paths []string
			if err := db.Unscoped().Model(&model.SysOperationLog{}).Order("id").Pluck("path", &paths).Error; err != nil {
				t.Fatal(err)
			}
			want := []string{"/old", "/recent"}
			if tc.deleted != nil && *tc.deleted > 0 {
				want = []string{"/recent"}
			}
			if !slices.Equal(paths, want) {
				t.Fatalf("paths = %v, want %v", paths, want)
			}
		})
	}
}

func TestCleanupReportsPartialDeletionWithoutDatabaseDetails(t *testing.T) {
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
	if err := db.AutoMigrate(&model.SysOperationLog{}, &model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SysConfig{Key: setting.OperationLogRetainDaysKey, Type: "int", Value: "30", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`WITH RECURSIVE logs(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM logs WHERE n < 5001)
		INSERT INTO sys_operation_log (id, created_at) SELECT n, '2000-01-01' FROM logs`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER fail_last BEFORE DELETE ON sys_operation_log
		WHEN OLD.id = 5001 BEGIN SELECT RAISE(ABORT, 'private database details'); END`).Error; err != nil {
		t.Fatal(err)
	}
	var run task.Execution
	handle := Cleanup(zap.NewNop().Sugar(), setting.NewReader(db, nil), repository.NewOperationLogRepo(db))
	err = executions(func(r task.Execution) { run = r })(handle).ProcessTask(t.Context(), asynq.NewTask(task.TypeCleanup, nil))
	if err == nil || strings.Contains(err.Error(), "private") || run.Status != "failed" ||
		run.Reason != "删除过期操作日志失败" || run.Deleted == nil || *run.Deleted != 5000 {
		t.Fatalf("partial cleanup = %+v, %v", run, err)
	}
}
