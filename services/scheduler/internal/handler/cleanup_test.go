package handler

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

func TestRegisterOperationLogCleanup(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisOpts := asynq.RedisClientOpt{Addr: redisServer.Addr()}
	location := time.FixedZone("UTC+08", 8*60*60)
	scheduler := asynq.NewScheduler(redisOpts, &asynq.SchedulerOpts{
		Location:          location,
		Logger:            zap.NewNop().Sugar(),
		HeartbeatInterval: 10 * time.Millisecond,
	})
	if err := RegisterOperationLogCleanup(scheduler); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scheduler.Shutdown)
	inspector := asynq.NewInspector(redisOpts)
	t.Cleanup(func() { _ = inspector.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var entries []*asynq.SchedulerEntry
	for len(entries) == 0 {
		select {
		case <-ctx.Done():
			t.Fatal("scheduler did not publish its entries")
		case <-ticker.C:
			var err error
			entries, err = inspector.SchedulerEntries()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Spec != "0 2 * * *" || entry.Task.Type() != task.TypeCleanup || string(entry.Task.Payload()) != "null" {
		t.Fatalf("cleanup entry = %q, %q, %q", entry.Spec, entry.Task.Type(), entry.Task.Payload())
	}
	if next := entry.Next.In(location); next.Hour() != 2 || next.Minute() != 0 {
		t.Fatalf("next run = %v, want 02:00 in %v", next, location)
	}
	if len(entry.Opts) != 2 || entry.Opts[0].String() != asynq.Queue("low").String() || entry.Opts[1].String() != asynq.Unique(23*time.Hour).String() {
		t.Fatalf("cleanup options = %v, want low queue and 23h uniqueness", entry.Opts)
	}
}
