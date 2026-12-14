package handler

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type recordFunc func(context.Context, task.Execution) error

func (f recordFunc) Record(ctx context.Context, run task.Execution) error { return f(ctx, run) }

func TestWorkerRecordsEachAsynqAttempt(t *testing.T) {
	mini := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mini.Addr(), ContextTimeoutEnabled: true})
	defer func() { _ = client.Close() }()
	monitor := task.NewMonitor(client, "test:")
	observe, flush := Observe(zap.NewNop().Sugar(), monitor)
	defer flush()
	mux := asynq.NewServeMux()
	mux.Use(observe)
	mux.HandleFunc("test:retry", func(ctx context.Context, _ *asynq.Task) error {
		if n, _ := asynq.GetRetryCount(ctx); n == 0 {
			return errors.New("private failure")
		}
		return nil
	})
	server := asynq.NewServerFromRedisClient(client, asynq.Config{
		Concurrency: 1, Queues: map[string]int{"test:low": 1}, Logger: zap.NewNop().Sugar(),
		RetryDelayFunc:    func(int, error, *asynq.Task) time.Duration { return 0 },
		TaskCheckInterval: 10 * time.Millisecond, DelayedTaskCheckInterval: 10 * time.Millisecond,
		ShutdownTimeout: time.Second,
	})
	if err := server.Start(mux); err != nil {
		t.Fatal(err)
	}
	defer server.Shutdown()
	info, err := asynq.NewClientFromRedisClient(client).EnqueueContext(t.Context(),
		asynq.NewTask("test:retry", []byte("private payload")), asynq.Queue("test:low"), asynq.MaxRetry(1))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		history, err := monitor.History(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		attempts := history.Executions
		if len(attempts) >= 2 {
			if len(attempts) != 2 || attempts[0].Status != "success" || attempts[0].Retried != 1 ||
				attempts[1].Status != "failed" || attempts[1].Retried != 0 || attempts[1].Reason == "" {
				t.Fatalf("retry history = %+v", attempts)
			}
			for _, run := range attempts {
				if run.ID != info.ID || run.Queue != "low" || run.Type != info.Type || run.StartedAt.IsZero() ||
					run.FinishedAt.Before(run.StartedAt) || run.DurationMS < 0 || run.Deleted != nil {
					t.Fatalf("attempt metadata = %+v", run)
				}
			}
			if data, err := json.Marshal(attempts); err != nil || strings.Contains(string(data), "private") {
				t.Fatalf("unexpected execution data: %s, %v", data, err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected a recorded retry, got %+v", attempts)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFailedReporterDoesNotChangeHandlerResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var reports []task.Execution
		observe, flush := Observe(zap.NewNop().Sugar(), recordFunc(func(ctx context.Context, run task.Execution) error {
			reports = append(reports, run)
			switch len(reports) {
			case 1:
				panic("recorder panic")
			case 2:
				return errors.New("storage unavailable")
			default:
				<-ctx.Done()
				return ctx.Err()
			}
		}))
		start := time.Now()
		job := asynq.NewTask("test:task", nil)
		for _, want := range []error{nil, asynq.SkipRetry, context.Canceled, nil} {
			h := observe(asynq.HandlerFunc(func(context.Context, *asynq.Task) error {
				time.Sleep(7 * time.Millisecond)
				return want
			}))
			if err := h.ProcessTask(t.Context(), job); err != want {
				t.Fatalf("result = %v, want %v", err, want)
			}
		}
		if elapsed := time.Since(start); elapsed != 28*time.Millisecond {
			t.Fatalf("reporting delayed handlers: %v", elapsed)
		}
		flush()
		if time.Since(start) > 28*time.Millisecond+2*recordTimeout || len(reports) != 4 ||
			reports[0].Status != "success" || reports[1].Status != "failed" || reports[2].Reason != "任务已取消" || reports[3].DurationMS != 7 {
			t.Fatalf("flush time = %s, reports = %+v", time.Since(start), reports)
		}
	})
}

func TestMiddlewareReportsPanicAndRethrowsForAsynq(t *testing.T) {
	var run task.Execution
	handle := executions(func(r task.Execution) { run = r })(asynq.HandlerFunc(func(context.Context, *asynq.Task) error {
		panic("private panic")
	}))
	defer func() {
		if got := recover(); got != "private panic" || run.Status != "failed" || run.Reason != "任务处理出现异常" {
			t.Fatalf("panic = %v, record = %+v", got, run)
		}
	}()
	_ = handle.ProcessTask(t.Context(), asynq.NewTask("test:panic", nil))
}
