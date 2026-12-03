package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type inspectorStub struct {
	err error
}

func (i inspectorStub) Queues() ([]string, error) { return []string{"low", "default"}, i.err }
func (i inspectorStub) GetQueueInfo(queue string) (*asynq.QueueInfo, error) {
	return &asynq.QueueInfo{Queue: queue, Pending: 3, Retry: 1, Archived: 1, Latency: 5 * time.Second}, i.err
}
func (i inspectorStub) ListRetryTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error) {
	return []*asynq.TaskInfo{{ID: "retry", Type: "test", Payload: []byte("private payload"), State: asynq.TaskStateRetry, LastErr: "temporary failure"}}, i.err
}
func (i inspectorStub) ListArchivedTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error) {
	return []*asynq.TaskInfo{{ID: "archived", Type: "test", State: asynq.TaskStateArchived, LastErr: "permanent failure"}}, i.err
}

func TestTaskMonitorViewsAndDependencyFailure(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	s := NewTaskService(inspectorStub{}, location)
	view, err := s.Overview()
	if err != nil || len(view.Schedules) != 1 || view.Schedules[0].NextRun.Hour() != 2 || view.Schedules[0].Timezone != "Asia/Shanghai" || len(view.Queues) != 2 || view.Queues[0].Name != "default" || view.Queues[0].Pending != 3 {
		t.Fatalf("overview = %+v, error %v", view, err)
	}
	for _, state := range []string{"retry", "archived"} {
		rows, total, err := s.Failures("low", state, 1, 20)
		if err != nil || len(rows) != 1 || total != 1 || rows[0].State != state {
			t.Fatalf("%s failures = %+v, total %d, error %v", state, rows, total, err)
		}
		body, err := json.Marshal(rows)
		if err != nil || strings.Contains(string(body), "payload") || strings.Contains(string(body), "private") {
			t.Fatalf("monitor leaked task payload: %s, %v", body, err)
		}
	}
	s = NewTaskService(inspectorStub{err: errors.New("offline")}, location)
	if _, err := s.Overview(); err == nil {
		t.Fatal("dependency outage was reported as empty queues")
	}
}

func TestTaskMonitorWithRealRedis(t *testing.T) {
	addr := os.Getenv("BACKPLANE_TASK_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set BACKPLANE_TASK_TEST_REDIS_ADDR to verify read-only task inspection")
	}
	pool := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("BACKPLANE_TASK_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = pool.Close() })
	queue := fmt.Sprintf("backplane-monitor-test-%d", time.Now().UnixNano())
	inspector := asynq.NewInspectorFromRedisClient(pool)
	t.Cleanup(func() {
		if err := inspector.DeleteQueue(queue, true); err != nil {
			t.Errorf("clean up owned test queue: %v", err)
		}
	})
	client := asynq.NewClientFromRedisClient(pool)
	for _, taskType := range []string{"retry", "archived"} {
		if _, err := client.EnqueueContext(t.Context(), asynq.NewTask(taskType, []byte("private payload")), asynq.Queue(queue), asynq.MaxRetry(1)); err != nil {
			t.Fatal(err)
		}
	}
	worker := asynq.NewServerFromRedisClient(pool, asynq.Config{
		Concurrency: 1, Queues: map[string]int{queue: 1}, Logger: zap.NewNop().Sugar(), TaskCheckInterval: 10 * time.Millisecond,
		RetryDelayFunc: func(int, error, *asynq.Task) time.Duration { return time.Hour }, ShutdownTimeout: time.Second,
	})
	if err := worker.Start(asynq.HandlerFunc(func(_ context.Context, task *asynq.Task) error {
		if task.Type() == "archived" {
			return fmt.Errorf("permanent test failure: %w", asynq.SkipRetry)
		}
		return errors.New("temporary test failure")
	})); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worker.Shutdown)
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, err := inspector.GetQueueInfo(queue)
		if err == nil && info.Retry == 1 && info.Archived == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("failed tasks did not settle: %+v, %v", info, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	worker.Stop()
	worker.Shutdown()
	s := NewTaskService(inspector, time.UTC)
	for _, state := range []string{"retry", "archived"} {
		rows, total, err := s.Failures(queue, state, 1, 20)
		if err != nil || total != 1 || len(rows) != 1 || rows[0].State != state || rows[0].LastError == "" || rows[0].LastFailedAt == nil {
			t.Fatalf("%s inspection = %+v, total %d, error %v", state, rows, total, err)
		}
	}
	info, err := inspector.GetQueueInfo(queue)
	if err != nil || info.Retry != 1 || info.Archived != 1 {
		t.Fatalf("inspection changed task state: %+v, %v", info, err)
	}
}

func TestTaskMonitorReturnsEmptyForMissingQueue(t *testing.T) {
	mini := miniredis.RunT(t)
	pool := redis.NewClient(&redis.Options{Addr: mini.Addr(), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = pool.Close() })
	s := NewTaskService(asynq.NewInspectorFromRedisClient(pool), time.UTC)
	view, err := s.Overview()
	if err != nil || len(view.Queues) != 0 {
		t.Fatalf("empty queue catalog = %+v, %v", view, err)
	}
	for _, state := range []string{"retry", "archived"} {
		rows, total, err := s.Failures("missing", state, 1, 20)
		if err != nil || len(rows) != 0 || total != 0 {
			t.Fatalf("missing %s queue = %+v, total %d, error %v", state, rows, total, err)
		}
	}
}
