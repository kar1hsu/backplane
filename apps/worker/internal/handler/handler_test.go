package handler

import (
	"path/filepath"
	"slices"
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
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

func TestEmailConsumesExistingPayload(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	handle := Email(zap.New(core).Sugar())
	job := asynq.NewTask(task.TypeEmailSend, []byte(`{"to":"user@example.com","subject":"Welcome","body":"Hello"}`))
	if err := handle(t.Context(), job); err != nil {
		t.Fatalf("handle email: %v", err)
	}
	if count := logs.FilterMessage("[task] sending email to=user@example.com subject=Welcome").Len(); count != 1 {
		t.Fatalf("matching log count = %d, want 1", count)
	}
	if err := handle(t.Context(), asynq.NewTask(task.TypeEmailSend, []byte(`{`))); err == nil {
		t.Fatal("malformed JSON was accepted")
	}
}

func TestCleanupUsesOperationLogRetention(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "worker.db")))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	old := model.SysOperationLog{Path: "/old"}
	old.CreatedAt = time.Now().AddDate(0, 0, -40)
	newer := model.SysOperationLog{Path: "/current"}
	if err := db.Create(&[]model.SysOperationLog{old, newer}).Error; err != nil {
		t.Fatal(err)
	}

	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	settingsCache := setting.NewCache(cache.NewRedisStore(redisClient, ""))
	settings := setting.NewReader(db, settingsCache)
	handle := Cleanup(zap.NewNop().Sugar(), settings, repository.NewOperationLogRepo(db))
	job := asynq.NewTask(task.TypeCleanup, []byte("null"))

	for _, tc := range []struct {
		retention string
		wantPaths []string
	}{
		{retention: "0", wantPaths: []string{"/old", "/current"}},
		{retention: "30", wantPaths: []string{"/current"}},
	} {
		if err := settingsCache.Set("log.operation_retain_days", tc.retention); err != nil {
			t.Fatal(err)
		}
		if err := handle(t.Context(), job); err != nil {
			t.Fatalf("handle cleanup with retention %s: %v", tc.retention, err)
		}
		var paths []string
		if err := db.Unscoped().Model(&model.SysOperationLog{}).Order("id").Pluck("path", &paths).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(paths, tc.wantPaths) {
			t.Fatalf("retention %s: paths = %v, want %v", tc.retention, paths, tc.wantPaths)
		}
	}
}
