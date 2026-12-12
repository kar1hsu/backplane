package handler

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
)

func Cleanup(log *zap.SugaredLogger, settings *setting.Reader, logs *repository.OperationLogRepo) asynq.HandlerFunc {
	return func(ctx context.Context, _ *asynq.Task) error {
		retainDays, err := settings.OperationLogRetainDays(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", setting.OperationLogRetainDaysKey, err)
		}
		if retainDays == 0 {
			log.Infow("[task] operation log cleanup skipped", "retain_days", retainDays)
			return nil
		}

		cutoff := time.Now().AddDate(0, 0, -retainDays)
		deleted, err := logs.DeleteBefore(ctx, cutoff)
		if err != nil {
			return err
		}
		log.Infow("[task] operation log cleanup completed", "retain_days", retainDays, "cutoff", cutoff, "deleted", deleted)
		return nil
	}
}
