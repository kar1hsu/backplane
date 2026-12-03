package handler

import (
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/apps/scheduler/internal/schedule"
	"github.com/kar1hsu/backplane/internal/task"
)

func OperationLogCleanup() schedule.Job {
	plan := task.OperationLogCleanupSchedule()
	return schedule.Job{
		Name:  plan.Name,
		Spec:  plan.Cron,
		Queue: plan.Queue,
		// Keep the JSON null payload used for existing cleanup tasks.
		Task: asynq.NewTask(plan.Type, []byte("null")),
	}
}
