package handler

import (
	"context"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

// Asynq stores err.Error() on retries and archived tasks. Keep the database
// cause available to errors.Is without exposing it in that string.
type cleanupError struct {
	reason string
	cause  error
}

func (e *cleanupError) Error() string { return setting.OperationLogRetainDaysKey + ": " + e.reason }
func (e *cleanupError) Unwrap() error { return e.cause }

func Cleanup(log *zap.SugaredLogger, settings *setting.Reader, logs *repository.OperationLogRepo) asynq.HandlerFunc {
	return func(ctx context.Context, _ *asynq.Task) error {
		run, _ := ctx.Value(executionKey{}).(*task.Execution)
		rule, err := settings.OperationLogRetention(ctx)
		if err != nil {
			reason := "读取操作日志保留天数失败"
			if errors.Is(err, setting.ErrOperationLogRetainDays) {
				reason = setting.ErrOperationLogRetainDays.Error()
			}
			return &cleanupError{reason, err}
		}
		if rule.Days == 0 {
			if run != nil {
				run.Status = "skipped"
				run.Reason = rule.SkipReason
			}
			log.Infow("[task] operation log cleanup skipped", "reason", rule.SkipReason)
			return nil
		}

		cutoff := time.Now().AddDate(0, 0, -rule.Days)
		deleted, err := logs.DeleteBefore(ctx, cutoff)
		if run != nil {
			// A later batch can fail after previous batches have committed.
			run.Deleted = &deleted
		}
		if err != nil {
			return &cleanupError{"删除过期操作日志失败", err}
		}
		log.Infow("[task] operation log cleanup completed", "retain_days", rule.Days, "cutoff", cutoff, "deleted", deleted)
		return nil
	}
}
