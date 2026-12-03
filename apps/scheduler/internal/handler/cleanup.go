package handler

import (
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/apps/scheduler/internal/schedule"
	"github.com/kar1hsu/backplane/internal/task"
)

func OperationLogCleanup() schedule.Job {
	return schedule.Job{
		Name:  "operation-log-cleanup",
		Spec:  "0 2 * * *",
		Queue: "low",
		// Keep the JSON null payload used for existing cleanup tasks.
		Task: asynq.NewTask(task.TypeCleanup, []byte("null")),
	}
}
