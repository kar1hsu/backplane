package handler

import (
	"context"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

const recordTimeout = 500 * time.Millisecond

type recorder interface {
	Record(context.Context, task.Execution) error
}

type executionKey struct{}

// Observe keeps telemetry off the task's deadline and retry path. Call flush
// after Asynq shutdown and before closing the Redis client.
func Observe(log *zap.SugaredLogger, store recorder) (middleware asynq.MiddlewareFunc, flush func()) {
	pending := make(chan task.Execution, 100)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	write := func(parent context.Context, run task.Execution) {
		defer func() {
			if recover() != nil {
				log.Warn("task recorder panicked")
			}
		}()
		ctx, cancel := context.WithTimeout(parent, recordTimeout)
		defer cancel()
		if err := store.Record(ctx, run); err != nil {
			log.Warnw("task observation failed", "type", run.Type)
		}
	}
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			select {
			case run := <-pending:
				write(context.Background(), run)
			case <-ctx.Done():
			}
		}
		drain, cancel := context.WithTimeout(context.Background(), recordTimeout)
		defer cancel()
		for len(pending) > 0 && drain.Err() == nil {
			write(drain, <-pending)
		}
	}()
	// A timed-out handler can finish after Asynq has stopped. Never close
	// pending under a late sender and never block a handler on a full queue.
	return executions(func(run task.Execution) {
		select {
		case pending <- run:
		default:
			log.Warnw("task observation queue full", "type", run.Type)
		}
	}), func() { stop(); <-done }
}

func executions(record func(task.Execution)) asynq.MiddlewareFunc {
	return func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, t *asynq.Task) (err error) {
			run := task.Execution{Type: t.Type(), Status: "success", StartedAt: time.Now()}
			run.ID, _ = asynq.GetTaskID(ctx)
			run.Queue, _ = asynq.GetQueueName(ctx)
			run.Retried, _ = asynq.GetRetryCount(ctx)
			defer func() {
				failure := recover()
				run.FinishedAt = time.Now()
				run.DurationMS = run.FinishedAt.Sub(run.StartedAt).Milliseconds()
				switch {
				case failure != nil:
					run.Status, run.Reason = "failed", "任务处理出现异常"
				case err != nil:
					run.Status, run.Reason = "failed", failureReason(err)
				case ctx.Err() != nil:
					run.Status, run.Reason = "failed", failureReason(ctx.Err())
				}
				record(run)
				if failure != nil {
					panic(failure) // Asynq must still handle the panic and retry.
				}
			}()
			return next.ProcessTask(context.WithValue(ctx, executionKey{}, &run), t)
		})
	}
}

func failureReason(err error) string {
	var cleanup *cleanupError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "任务执行超时"
	case errors.Is(err, context.Canceled):
		return "任务已取消"
	case errors.As(err, &cleanup):
		return cleanup.reason
	case errors.Is(err, asynq.ErrHandlerNotFound):
		return "未找到任务处理器"
	default:
		return "任务执行失败"
	}
}
