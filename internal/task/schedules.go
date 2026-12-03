package task

import "time"

const (
	ScheduleRetryWindow = 5 * time.Minute
	ScheduleRetention   = 24 * time.Hour
)

// Schedule is the shared task contract used by Scheduler and the read-only
// Admin task monitor. Task construction and execution stay in their apps.
type Schedule struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Cron  string `json:"cron"`
	Queue string `json:"queue"`
}

func OperationLogCleanupSchedule() Schedule {
	return Schedule{Name: "operation-log-cleanup", Type: TypeCleanup, Cron: "0 2 * * *", Queue: "low"}
}

func Schedules() []Schedule {
	return []Schedule{OperationLogCleanupSchedule()}
}
