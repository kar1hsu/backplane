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
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type inspectorStub struct {
	err     error
	servers []*asynq.ServerInfo
}

func (i inspectorStub) Servers() ([]*asynq.ServerInfo, error) { return i.servers, i.err }

func monitorForTest(t *testing.T) *task.Monitor {
	t.Helper()
	srv := miniredis.RunT(t)
	pool := redis.NewClient(&redis.Options{Addr: srv.Addr(), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = pool.Close() })
	return task.NewMonitor(pool, "test:")
}

func (i inspectorStub) Queues() ([]string, error) {
	return []string{"test:low", "test:default", "test:other:low", "other:low", "low"}, i.err
}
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
	monitor := monitorForTest(t)
	s := NewTaskService(inspectorStub{}, monitor, location)
	view, err := s.Overview(t.Context())
	if err != nil || view.Timezone != location.String() || len(view.Schedules) != 1 || view.Schedules[0].NextRun.Hour() != 2 || view.Schedules[0].Timezone != "Asia/Shanghai" || len(view.Queues) != 2 || view.Queues[0].Name != "default" || view.Queues[0].Pending != 3 {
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
	s = NewTaskService(inspectorStub{err: errors.New("offline")}, monitor, location)
	if _, err := s.Overview(t.Context()); err == nil {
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
	prefix := fmt.Sprintf("backplane-monitor-test-%d:", time.Now().UnixNano())
	queue := prefix + "low"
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
	s := NewTaskService(inspector, task.NewMonitor(pool, prefix), time.UTC)
	checkConsumers := func(want int, wantState string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			view, err := s.Overview(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range view.Queues {
				if q.Name == "low" && q.Consumers == want && q.Status == wantState {
					return
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("queue = %+v, want %d consumers, state %s", view.Queues, want, wantState)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	checkConsumers(0, "unserved")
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
	checkConsumers(1, "running")
	other := NewTaskService(inspector, task.NewMonitor(pool, prefix+"other:"), time.UTC)
	if view, err := other.Overview(t.Context()); err != nil || len(view.Queues) != 0 || len(view.Workers) != 0 {
		t.Fatalf("unrelated project saw queue or workers: %+v, %v", view, err)
	}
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
	checkConsumers(0, "unserved")
	for _, state := range []string{"retry", "archived"} {
		for _, name := range []string{"low", queue} {
			rows, total, err := other.Failures(name, state, 1, 20)
			if err != nil || total != 0 || len(rows) != 0 {
				t.Fatalf("unrelated project saw failures: %+v, %d, %v", rows, total, err)
			}
		}
		rows, total, err := s.Failures("low", state, 1, 20)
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
	s := NewTaskService(asynq.NewInspectorFromRedisClient(pool), task.NewMonitor(pool, "test:"), time.UTC)
	view, err := s.Overview(t.Context())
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

func TestTaskMonitorLiveInstancesAndHistory(t *testing.T) {
	ctx := t.Context()
	monitor := monitorForTest(t)
	at := time.Now().Truncate(time.Millisecond)
	if err := monitor.Heartbeat(ctx, "scheduler-a", at); err != nil {
		t.Fatal(err)
	}
	if err := monitor.Dispatched(ctx, task.OperationLogCleanupSchedule().Name, at); err != nil {
		t.Fatal(err)
	}
	deleted := int64(8)
	if err := monitor.Record(ctx, task.Execution{ID: "attempt", Queue: "test:low", Status: "success", Deleted: &deleted}); err != nil {
		t.Fatal(err)
	}
	inspector := inspectorStub{servers: []*asynq.ServerInfo{
		{ID: "other", Status: "active", Concurrency: 10, Queues: map[string]int{"test:other:low": 1}},
		{ID: "stopping", Status: "stopped", Queues: map[string]int{"test:low": 1}},
		{ID: "active", Status: "active", Concurrency: 3, Queues: map[string]int{"test:default": 1, "other:low": 1}, ActiveWorkers: []*asynq.WorkerInfo{
			{TaskID: "other-task", TaskType: "work", Queue: "other:low"},
			{TaskID: "busy", TaskType: "work", Queue: "test:default", TaskPayload: []byte("private payload")}}},
	}}
	s := NewTaskService(inspector, monitor, time.UTC)
	view, err := s.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Schedulers) != 1 || view.SchedulerHeartbeatAt == nil || !view.SchedulerHeartbeatAt.Equal(at) ||
		view.Schedules[0].LastDispatchedAt == nil || !view.Schedules[0].LastDispatchedAt.Equal(at) ||
		len(view.Executions) != 1 || view.Executions[0].Deleted == nil || *view.Executions[0].Deleted != deleted {
		t.Fatalf("monitor data = %+v", view)
	}
	if len(view.Queues) != 2 || view.Queues[0].Name != "default" || view.Queues[1].Name != "low" || view.Queues[0].Consumers != 1 || view.Queues[0].Status != "running" || view.Queues[1].Consumers != 0 || view.Queues[1].Status != "unserved" || view.Queues[1].LatencySeconds != 5 {
		t.Fatalf("queue consumers = %+v", view.Queues)
	}
	if len(view.Workers) != 2 || view.Workers[0].Concurrency != 3 || len(view.Workers[0].Active) != 1 || view.Workers[0].Active[0].ID != "busy" || view.Workers[0].Active[0].Queue != "default" || len(view.Workers[0].Queues) != 1 || view.Workers[0].Queues[0] != "default" {
		t.Fatalf("workers = %+v", view.Workers)
	}
	data, err := json.Marshal(view)
	if err != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), "payload") {
		t.Fatalf("payload exposed: %s, %v", data, err)
	}
}

func TestQueueStatus(t *testing.T) {
	for _, test := range []struct {
		info      asynq.QueueInfo
		consumers int
		want      string
	}{
		{asynq.QueueInfo{Pending: 1}, 0, "unserved"},
		{asynq.QueueInfo{Retry: 1}, 0, "unserved"},
		{asynq.QueueInfo{Scheduled: 1}, 0, "unserved"},
		{asynq.QueueInfo{Archived: 2, Completed: 1}, 0, "idle"},
		{asynq.QueueInfo{Pending: 1, Paused: true}, 0, "paused"},
		{asynq.QueueInfo{Pending: 1, Paused: true}, 1, "paused"},
		{asynq.QueueInfo{Pending: 1}, 2, "running"},
	} {
		if got := queueStatus(&test.info, test.consumers); got != test.want {
			t.Errorf("queue %+v subscribers %d: %s, want %s", test.info, test.consumers, got, test.want)
		}
	}
}
