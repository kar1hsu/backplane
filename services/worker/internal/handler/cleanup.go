package handler

import (
	"context"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
)

func Cleanup(log *zap.SugaredLogger, settings *setting.Reader, logs *repository.OperationLogRepo) asynq.HandlerFunc {
	return func(ctx context.Context, _ *asynq.Task) error {
		retainDays := settings.GetInt64(ctx, "log.operation_retain_days")
		if retainDays <= 0 {
			log.Infow("[task] operation log cleanup skipped", "retain_days", retainDays)
			return nil
		}

		cutoff := time.Now().AddDate(0, 0, -int(retainDays))
		deleted, err := logs.DeleteBefore(ctx, cutoff)
		if err != nil {
			return err
		}
		log.Infow("[task] operation log cleanup completed", "retain_days", retainDays, "cutoff", cutoff, "deleted", deleted)
		return nil
	}
}
