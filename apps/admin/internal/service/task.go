package service

import (
	"errors"
	"slices"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/robfig/cron/v3"
)

// Only inspection methods are available to this service.
type taskInspector interface {
	Queues() ([]string, error)
	GetQueueInfo(string) (*asynq.QueueInfo, error)
	ListRetryTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error)
	ListArchivedTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error)
}

type TaskService struct {
	inspector taskInspector
	location  *time.Location
}

func NewTaskService(inspector taskInspector, location *time.Location) *TaskService {
	return &TaskService{inspector: inspector, location: location}
}

type ScheduleView struct {
	task.Schedule
	Timezone           string    `json:"timezone"`
	NextRun            time.Time `json:"next_run"`
	RetryWindowSeconds int64     `json:"retry_window_seconds"`
	RetentionSeconds   int64     `json:"retention_seconds"`
}

type QueueView struct {
	Name           string `json:"name"`
	Pending        int    `json:"pending"`
	Active         int    `json:"active"`
	Scheduled      int    `json:"scheduled"`
	Retry          int    `json:"retry"`
	Archived       int    `json:"archived"`
	Completed      int    `json:"completed"`
	LatencySeconds int64  `json:"latency_seconds"`
	Paused         bool   `json:"paused"`
}

type TaskOverview struct {
	Schedules []ScheduleView `json:"schedules"`
	Queues    []QueueView    `json:"queues"`
}

func (s *TaskService) Overview() (*TaskOverview, error) {
	result := &TaskOverview{Schedules: []ScheduleView{}, Queues: []QueueView{}}
	for _, plan := range task.Schedules() {
		parsed, err := cron.ParseStandard(plan.Cron)
		if err != nil {
			return nil, err
		}
		result.Schedules = append(result.Schedules, ScheduleView{
			Schedule: plan, Timezone: s.location.String(), NextRun: parsed.Next(time.Now().In(s.location)),
			RetryWindowSeconds: int64(task.ScheduleRetryWindow.Seconds()), RetentionSeconds: int64(task.ScheduleRetention.Seconds()),
		})
	}
	queues, err := s.inspector.Queues()
	if err != nil {
		return nil, err
	}
	slices.Sort(queues)
	for _, name := range queues {
		info, err := s.queueInfo(name)
		if errors.Is(err, asynq.ErrQueueNotFound) {
			continue // A queue can disappear while the snapshot is being read.
		}
		if err != nil {
			return nil, err
		}
		result.Queues = append(result.Queues, QueueView{
			Name: name, Pending: info.Pending, Active: info.Active, Scheduled: info.Scheduled,
			Retry: info.Retry, Archived: info.Archived, Completed: info.Completed,
			LatencySeconds: int64(info.Latency.Seconds()), Paused: info.Paused,
		})
	}
	return result, nil
}

type FailedTask struct {
	ID            string     `json:"id"`
	Type          string     `json:"type"`
	State         string     `json:"state"`
	Retried       int        `json:"retried"`
	MaxRetry      int        `json:"max_retry"`
	LastError     string     `json:"last_error"`
	LastFailedAt  *time.Time `json:"last_failed_at"`
	NextProcessAt *time.Time `json:"next_process_at"`
}

// Asynq v0.26's GetQueueInfo does not wrap its internal missing-queue error
// with ErrQueueNotFound. Recheck the queue catalog rather than matching error
// text, while keeping Redis failures distinguishable from an empty queue.
func (s *TaskService) queueInfo(queue string) (*asynq.QueueInfo, error) {
	info, err := s.inspector.GetQueueInfo(queue)
	if err != nil {
		queues, listErr := s.inspector.Queues()
		if listErr == nil && !slices.Contains(queues, queue) {
			return nil, asynq.ErrQueueNotFound
		}
	}
	return info, err
}

func (s *TaskService) Failures(queue, state string, page, pageSize int) ([]FailedTask, int, error) {
	result := []FailedTask{}
	info, err := s.queueInfo(queue)
	if errors.Is(err, asynq.ErrQueueNotFound) {
		return result, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var rows []*asynq.TaskInfo
	total := info.Retry
	if state == "archived" {
		total = info.Archived
		rows, err = s.inspector.ListArchivedTasks(queue, asynq.Page(page), asynq.PageSize(pageSize))
	} else {
		rows, err = s.inspector.ListRetryTasks(queue, asynq.Page(page), asynq.PageSize(pageSize))
	}
	if errors.Is(err, asynq.ErrQueueNotFound) {
		return result, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		item := FailedTask{ID: row.ID, Type: row.Type, State: row.State.String(), Retried: row.Retried, MaxRetry: row.MaxRetry, LastError: row.LastErr}
		if !row.LastFailedAt.IsZero() {
			at := row.LastFailedAt
			item.LastFailedAt = &at
		}
		if !row.NextProcessAt.IsZero() {
			at := row.NextProcessAt
			item.NextProcessAt = &at
		}
		result = append(result, item)
	}
	return result, total, nil
}
