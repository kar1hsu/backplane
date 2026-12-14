package service

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/robfig/cron/v3"
)

// Only inspection methods are available to this service.
type taskInspector interface {
	Servers() ([]*asynq.ServerInfo, error)
	Queues() ([]string, error)
	GetQueueInfo(string) (*asynq.QueueInfo, error)
	ListRetryTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error)
	ListArchivedTasks(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error)
}

type TaskService struct {
	inspector taskInspector
	monitor   *task.Monitor
	location  *time.Location
}

func NewTaskService(inspector taskInspector, monitor *task.Monitor, location *time.Location) *TaskService {
	return &TaskService{inspector: inspector, monitor: monitor, location: location}
}

type ScheduleView struct {
	task.Schedule
	LastDispatchedAt   *time.Time `json:"last_dispatched_at"`
	Timezone           string     `json:"timezone"`
	NextRun            time.Time  `json:"next_run"`
	RetryWindowSeconds int64      `json:"retry_window_seconds"`
	RetentionSeconds   int64      `json:"retention_seconds"`
}

type QueueView struct {
	Status         string `json:"status"`
	Consumers      int    `json:"consumers"`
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

type ActiveTask struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Queue     string    `json:"queue"`
	StartedAt time.Time `json:"started_at"`
}

type WorkerView struct {
	ID          string       `json:"id"`
	Host        string       `json:"host"`
	PID         int          `json:"pid"`
	Concurrency int          `json:"concurrency"`
	Status      string       `json:"status"`
	StartedAt   time.Time    `json:"started_at"`
	Queues      []string     `json:"queues"`
	Active      []ActiveTask `json:"active"`
}

type TaskOverview struct {
	Timezone             string                   `json:"timezone"`
	AsOf                 time.Time                `json:"as_of"`
	SchedulerHeartbeatAt *time.Time               `json:"scheduler_heartbeat_at"`
	Schedulers           []task.SchedulerInstance `json:"schedulers"`
	Schedules            []ScheduleView           `json:"schedules"`
	Workers              []WorkerView             `json:"workers"`
	Queues               []QueueView              `json:"queues"`
	Executions           []task.Execution         `json:"executions"`
}

func (s *TaskService) Overview(ctx context.Context) (*TaskOverview, error) {
	result, err := s.live(ctx, time.Now().In(s.location))
	if err != nil {
		return nil, err
	}
	history, err := s.monitor.History(ctx)
	if err != nil {
		return nil, err
	}
	result.Executions = history.Executions
	result.SchedulerHeartbeatAt = history.LastHeartbeat
	result.Schedules = []ScheduleView{}
	for _, plan := range task.Schedules() {
		parsed, err := cron.ParseStandard(plan.Cron)
		if err != nil {
			return nil, err
		}
		view := ScheduleView{
			Schedule: plan, Timezone: s.location.String(), NextRun: parsed.Next(result.AsOf),
			RetryWindowSeconds: int64(task.ScheduleRetryWindow.Seconds()), RetentionSeconds: int64(task.ScheduleRetention.Seconds()),
		}
		if last, ok := history.Dispatched[plan.Name]; ok {
			view.LastDispatchedAt = &last
		}
		result.Schedules = append(result.Schedules, view)
	}
	return result, nil
}

// live is also the source of the dashboard counters. It doesn't load historical
// attempts, failed tasks or their errors for a dashboard request.
func (s *TaskService) live(ctx context.Context, now time.Time) (*TaskOverview, error) {
	schedulers, err := s.monitor.Schedulers(ctx, now)
	if err != nil {
		return nil, err
	}
	servers, err := s.inspector.Servers()
	if err != nil {
		return nil, err
	}
	queues, err := s.inspector.Queues()
	if err != nil {
		return nil, err
	}
	result := &TaskOverview{
		Timezone: s.location.String(), AsOf: now, Schedulers: schedulers,
		Workers: make([]WorkerView, 0, len(servers)), Queues: make([]QueueView, 0, len(queues)),
	}
	names := s.monitor.Queues
	consumers := make(map[string]int)
	for _, server := range servers {
		worker := WorkerView{
			ID: server.ID, Host: server.Host, PID: server.PID, Concurrency: server.Concurrency,
			Status: server.Status, StartedAt: server.Started, Active: []ActiveTask{},
		}
		for physical, weight := range server.Queues {
			name, ok := names.Logical(physical)
			if !ok {
				continue
			}
			worker.Queues = append(worker.Queues, name)
			// Stopped servers can still be finishing a task but won't pick up new ones.
			if server.Status == "active" && weight > 0 {
				consumers[name]++
			}
		}
		if len(worker.Queues) == 0 {
			continue
		}
		slices.Sort(worker.Queues)
		for _, running := range server.ActiveWorkers {
			name, ok := names.Logical(running.Queue)
			if !ok {
				continue
			}
			worker.Active = append(worker.Active, ActiveTask{ID: running.TaskID, Type: running.TaskType, Queue: name, StartedAt: running.Started})
		}
		slices.SortFunc(worker.Active, func(a, b ActiveTask) int { return a.StartedAt.Compare(b.StartedAt) })
		result.Workers = append(result.Workers, worker)
	}
	slices.SortFunc(result.Workers, func(a, b WorkerView) int { return cmp.Compare(a.ID, b.ID) })
	for _, physical := range queues {
		name, ok := names.Logical(physical)
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := s.queueInfo(physical)
		if errors.Is(err, asynq.ErrQueueNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result.Queues = append(result.Queues, QueueView{
			Name: name, Pending: info.Pending, Active: info.Active, Scheduled: info.Scheduled,
			Retry: info.Retry, Archived: info.Archived, Completed: info.Completed,
			LatencySeconds: max(0, int64(info.Latency.Seconds())), Paused: info.Paused,
			Consumers: consumers[name], Status: queueStatus(info, consumers[name]),
		})
	}
	slices.SortFunc(result.Queues, func(a, b QueueView) int { return cmp.Compare(a.Name, b.Name) })
	return result, nil
}

func queueStatus(info *asynq.QueueInfo, consumers int) string {
	switch {
	case info.Paused:
		return "paused"
	case consumers > 0:
		return "running"
	case info.Pending > 0 || info.Scheduled > 0 || info.Retry > 0 || info.Aggregating > 0:
		return "unserved"
	default:
		return "idle"
	}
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
	queue = s.monitor.Queues.Physical(queue)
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
