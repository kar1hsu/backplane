package handler

import (
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
)

func RegisterOperationLogCleanup(scheduler *asynq.Scheduler) error {
	// Keep the JSON null payload used for existing cleanup tasks.
	job := asynq.NewTask(task.TypeCleanup, []byte("null"))
	_, err := scheduler.Register("0 2 * * *", job, asynq.Queue("low"), asynq.Unique(23*time.Hour))
	if err != nil {
		return fmt.Errorf("register cron task [%s]: %w", task.TypeCleanup, err)
	}
	return nil
}
