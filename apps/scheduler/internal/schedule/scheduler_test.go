package schedule

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func redisFixture(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mini := miniredis.RunT(t)
	pool := redis.NewClient(&redis.Options{Addr: mini.Addr(), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = pool.Close() })
	return mini, pool
}

func dailyJob(queue string) Job {
	return Job{Name: "cleanup", Spec: "0 2 * * *", Queue: queue, Task: asynq.NewTask("system:cleanup", []byte("null"))}
}

func replica(t *testing.T, client enqueuer, start time.Time, job Job) *Scheduler {
	t.Helper()
	s, err := New(client, start.Location(), zap.NewNop().Sugar(), "", job)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.start(start); err != nil {
		t.Fatal(err)
	}
	return s
}

func tickAt(s *Scheduler, ctx context.Context, at time.Time) {
	s.now = func() time.Time { return at }
	s.tick(ctx)
}

func pendingTasks(t *testing.T, inspector *asynq.Inspector, queue string) []*asynq.TaskInfo {
	t.Helper()
	tasks, err := inspector.ListPendingTasks(queue)
	if err != nil && !errors.Is(err, asynq.ErrQueueNotFound) {
		t.Fatal(err)
	}
	return tasks
}

func TestReplicasDeduplicatePlannedOccurrences(t *testing.T) {
	_, pool := redisFixture(t)
	checkReplicaDelivery(t, pool, "low")
	checkQueueIsolation(t, pool)
}

// Set this only to a dedicated test Redis. Each run owns a fresh queue and
// removes it afterwards; no existing queues or application keys are changed.
func TestSchedulerWithRealRedis(t *testing.T) {
	addr := os.Getenv("BACKPLANE_SCHEDULER_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set BACKPLANE_SCHEDULER_TEST_REDIS_ADDR to test real Redis Lua and Worker completion")
	}
	pool := redis.NewClient(&redis.Options{
		Addr: addr, Password: os.Getenv("BACKPLANE_SCHEDULER_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true,
	})
	t.Cleanup(func() { _ = pool.Close() })
	if err := pool.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	queue := fmt.Sprintf("backplane-scheduler-test-%d", time.Now().UnixNano())
	inspector := asynq.NewInspectorFromRedisClient(pool)
	t.Cleanup(func() {
		if err := inspector.DeleteQueue(queue, true); err != nil {
			t.Errorf("remove test queue: %v", err)
		}
	})
	checkReplicaDelivery(t, pool, queue)
	checkQueueIsolation(t, pool)
}

// Each project owns a queue even when task type, planned time, task ID
// and Redis database are identical. Only replicas of that project deduplicate.
func checkQueueIsolation(t *testing.T, pool *redis.Client) {
	t.Helper()
	client := asynq.NewClientFromRedisClient(pool)
	inspector := asynq.NewInspectorFromRedisClient(pool)
	slot := time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)
	first := fmt.Sprintf("backplane-isolation-%d:", time.Now().UnixNano())
	second := first + "other:"
	for _, prefix := range []string{first, second} {
		for range 2 {
			s, err := New(client, time.UTC, zap.NewNop().Sugar(), prefix, dailyJob("low"))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.start(slot); err != nil {
				t.Fatal(err)
			}
			tickAt(s, t.Context(), slot)
		}
		queue := prefix + "low"
		t.Cleanup(func() {
			if err := inspector.DeleteQueue(queue, true); err != nil {
				t.Errorf("clean up queue %s: %v", queue, err)
			}
		})
		pending := pendingTasks(t, inspector, queue)
		if len(pending) != 1 || pending[0].ID != fmt.Sprintf("schedule:cleanup:%d", slot.Unix()) {
			t.Fatalf("scheduled tasks on %s: %+v", queue, pending)
		}
	}
	worker := asynq.NewServerFromRedisClient(pool, asynq.Config{
		Concurrency: 1, Queues: map[string]int{second + "low": 1}, Logger: zap.NewNop().Sugar(),
		TaskCheckInterval: 10 * time.Millisecond, ShutdownTimeout: time.Second,
	})
	done := make(chan string, 1)
	if err := worker.Start(asynq.HandlerFunc(func(ctx context.Context, _ *asynq.Task) error {
		name, _ := asynq.GetQueueName(ctx)
		done <- name
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	defer worker.Shutdown()
	select {
	case name := <-done:
		if name != second+"low" || len(pendingTasks(t, inspector, first+"low")) != 1 {
			t.Fatal("worker consumed another project's task")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second project's worker did not receive its task")
	}
}

func checkReplicaDelivery(t *testing.T, pool *redis.Client, queue string) {
	t.Helper()
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	slot := time.Date(2026, 12, 3, 2, 0, 0, 0, location)
	job := dailyJob(queue)
	client := asynq.NewClientFromRedisClient(pool)
	first := replica(t, client, slot.Add(-time.Minute), job)
	second := replica(t, asynq.NewClientFromRedisClient(pool), slot.Add(-30*time.Second), job)
	late := replica(t, asynq.NewClientFromRedisClient(pool), slot.Add(-10*time.Second), job)
	var submissions sync.WaitGroup
	for _, scheduler := range []*Scheduler{first, second} {
		submissions.Go(func() { tickAt(scheduler, t.Context(), slot.Add(time.Second)) })
	}
	submissions.Wait()
	inspector := asynq.NewInspectorFromRedisClient(pool)
	pending := pendingTasks(t, inspector, queue)
	if len(pending) != 1 || pending[0].ID != fmt.Sprintf("schedule:cleanup:%d", slot.Unix()) || pending[0].Retention != retention || string(pending[0].Payload) != "null" {
		t.Fatalf("concurrent replicas queued %+v", pending)
	}
	firstID := pending[0].ID
	var processed atomic.Int32
	worker := asynq.NewServerFromRedisClient(pool, asynq.Config{
		Concurrency: 1, Queues: map[string]int{queue: 1}, Logger: zap.NewNop().Sugar(),
		TaskCheckInterval: 10 * time.Millisecond, ShutdownTimeout: time.Second,
	})
	if err := worker.Start(asynq.HandlerFunc(func(context.Context, *asynq.Task) error {
		processed.Add(1)
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worker.Shutdown)
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, err := inspector.GetTaskInfo(queue, firstID)
		if err == nil && info.State == asynq.TaskStateCompleted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("worker did not retain completed task: %+v, %v", info, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	worker.Stop()
	worker.Shutdown()
	tickAt(late, t.Context(), slot.Add(2*time.Minute))
	if pending := pendingTasks(t, inspector, queue); len(pending) != 0 || processed.Load() != 1 {
		t.Fatalf("late replica duplicated completed work: pending=%d, processed=%d", len(pending), processed.Load())
	}
	tickAt(first, t.Context(), slot.AddDate(0, 0, 1))
	tickAt(second, t.Context(), slot.AddDate(0, 0, 1).Add(time.Second))
	pending = pendingTasks(t, inspector, queue)
	if len(pending) != 1 || pending[0].ID == firstID || pending[0].ID != fmt.Sprintf("schedule:cleanup:%d", slot.AddDate(0, 0, 1).Unix()) {
		t.Fatalf("next day did not produce one new task: %+v", pending)
	}
}

func TestRedisOutageRetriesOriginalOccurrence(t *testing.T) {
	mini, pool := redisFixture(t)
	slot := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	s := replica(t, asynq.NewClientFromRedisClient(pool), slot.Add(-time.Minute), dailyJob("low"))
	mini.Close()
	started := time.Now()
	tickAt(s, t.Context(), slot)
	if time.Since(started) > 4*time.Second {
		t.Fatal("Redis outage did not respect the enqueue timeout")
	}
	if s.entries[0].next != slot {
		t.Fatal("failed enqueue advanced the planned occurrence")
	}
	if err := mini.Restart(); err != nil {
		t.Fatal(err)
	}
	tickAt(s, t.Context(), slot.Add(2*time.Minute))
	info, err := asynq.NewInspectorFromRedisClient(pool).GetTaskInfo("low", fmt.Sprintf("schedule:cleanup:%d", slot.Unix()))
	if err != nil || info.State != asynq.TaskStatePending {
		t.Fatalf("recovery did not submit the original slot: %+v, %v", info, err)
	}
}

type lostReply struct{ client *asynq.Client }

func (e lostReply) EnqueueContext(ctx context.Context, task *asynq.Task, options ...asynq.Option) (*asynq.TaskInfo, error) {
	info, err := e.client.EnqueueContext(ctx, task, options...)
	if err == nil {
		return nil, context.DeadlineExceeded // Redis committed, but its reply was lost.
	}
	return info, err
}

func TestUnconfirmedEnqueueRetriesSameID(t *testing.T) {
	_, pool := redisFixture(t)
	slot := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	s := replica(t, lostReply{asynq.NewClientFromRedisClient(pool)}, slot, dailyJob("low"))
	tickAt(s, t.Context(), slot)
	if s.entries[0].next != slot {
		t.Fatal("an unconfirmed enqueue advanced the cursor")
	}
	tickAt(s, t.Context(), slot.Add(time.Second))
	if !s.entries[0].next.Equal(slot.AddDate(0, 0, 1)) || len(pendingTasks(t, asynq.NewInspectorFromRedisClient(pool), "low")) != 1 {
		t.Fatal("retry did not confirm the existing task")
	}
}

func TestStartupAndRetryWindowBoundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		start time.Duration
		at    time.Duration
		count int
	}{
		{"startup includes exact occurrence", 0, 0, 1},
		{"startup does not replay earlier occurrence", time.Nanosecond, time.Second, 0},
		{"before occurrence", -time.Minute, -time.Second, 0},
		{"within retry window", -time.Minute, retryWindow - time.Second, 1},
		{"expired occurrence", -time.Minute, retryWindow, 0},
		{"long downtime skips stale slots", -48 * time.Hour, retryWindow, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, pool := redisFixture(t)
			slot := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
			s := replica(t, asynq.NewClientFromRedisClient(pool), slot.Add(test.start), dailyJob("low"))
			tickAt(s, t.Context(), slot.Add(test.at))
			if got := len(pendingTasks(t, asynq.NewInspectorFromRedisClient(pool), "low")); got != test.count {
				t.Fatalf("queued %d tasks, want %d", got, test.count)
			}
		})
	}
}

func TestConfiguredTimezoneAndDST(t *testing.T) {
	_, pool := redisFixture(t)
	client := asynq.NewClientFromRedisClient(pool)
	for _, test := range []struct{ zone, start, next string }{
		{"Asia/Shanghai", "2026-12-02T17:59:59Z", "2026-12-02T18:00:00Z"},
		{"America/New_York", "2026-03-08T06:59:59Z", "2026-03-09T06:00:00Z"},
	} {
		loc, err := time.LoadLocation(test.zone)
		if err != nil {
			t.Fatal(err)
		}
		start, _ := time.Parse(time.RFC3339, test.start)
		want, _ := time.Parse(time.RFC3339, test.next)
		s := replica(t, client, start.In(loc), dailyJob("low"))
		if !s.entries[0].next.Equal(want) {
			t.Fatalf("%s next = %v, want %v", test.zone, s.entries[0].next, want)
		}
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	job := dailyJob("low")
	job.Spec = "30 1 * * *"
	first := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	s := replica(t, client, first.In(loc), job)
	tickAt(s, t.Context(), first)
	tickAt(s, t.Context(), second)
	if pending := pendingTasks(t, asynq.NewInspectorFromRedisClient(pool), "low"); len(pending) != 2 || pending[0].ID == pending[1].ID {
		t.Fatalf("repeated DST wall-clock times must have different IDs: %+v", pending)
	}
}

func TestRejectRelativeAndInvalidSchedules(t *testing.T) {
	_, pool := redisFixture(t)
	for _, spec := range []string{"@every 1m", "@daily", "61 2 * * *", "CRON_TZ=UTC 0 2 * * *", "CRON_TZ=UTC\t0\t2\t*\t*"} {
		job := dailyJob("low")
		job.Spec = spec
		if _, err := New(asynq.NewClientFromRedisClient(pool), time.UTC, zap.NewNop().Sugar(), "", job); err == nil {
			t.Fatalf("accepted non-standard or invalid cron %q", spec)
		}
	}
}

type blockingEnqueuer struct{ started chan struct{} }

func (e blockingEnqueuer) EnqueueContext(ctx context.Context, _ *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	close(e.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunCancelsInFlightEnqueue(t *testing.T) {
	client := blockingEnqueuer{started: make(chan struct{})}
	s, err := New(client, time.UTC, zap.NewNop().Sugar(), "", dailyJob("low"))
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC) }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, nil) }()
	select {
	case <-client.started:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not submit its startup occurrence")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not cancel its in-flight enqueue")
	}
}
