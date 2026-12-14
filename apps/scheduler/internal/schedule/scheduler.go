// Package schedule submits one Asynq task for each planned cron occurrence.
package schedule

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

const (
	retryWindow    = task.ScheduleRetryWindow
	retention      = task.ScheduleRetention
	pollInterval   = time.Second
	enqueueTimeout = 2 * time.Second
)

type Job struct {
	Name  string // Stable and unique across all Scheduler replicas.
	Spec  string // Five-field cron, interpreted in the application's timezone.
	Queue string
	Task  *asynq.Task
}

type enqueuer interface {
	EnqueueContext(context.Context, *asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error)
}

type entry struct {
	Job
	schedule cron.Schedule
	next     time.Time
}

// Scheduler owns its cursors; Run must only be called once, in one goroutine.
// Replicas use the same job definitions, timezone and Redis database.
type Scheduler struct {
	client   enqueuer
	location *time.Location
	entries  []entry
	log      *zap.SugaredLogger
	now      func() time.Time
	dispatch chan dispatch
}

func New(client enqueuer, location *time.Location, log *zap.SugaredLogger, keyPrefix string, jobs ...Job) (*Scheduler, error) {
	s := &Scheduler{client: client, location: location, log: log, now: time.Now}
	if client == nil || location == nil || log == nil {
		return nil, fmt.Errorf("scheduler requires an enqueuer, timezone and logger")
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	names := make(map[string]bool, len(jobs))
	queues := task.NewQueueNames(keyPrefix)
	for _, job := range jobs {
		if strings.TrimSpace(job.Name) == "" || names[job.Name] || strings.TrimSpace(job.Queue) == "" || job.Task == nil || strings.TrimSpace(job.Task.Type()) == "" {
			return nil, fmt.Errorf("invalid or duplicate scheduled job %q", job.Name)
		}
		// Relative schedules such as @every depend on each replica's start time.
		fields := strings.Fields(job.Spec)
		if len(fields) != 5 {
			return nil, fmt.Errorf("job %q requires a five-field cron expression", job.Name)
		}
		parsed, err := parser.Parse(strings.Join(fields, " "))
		if err != nil {
			return nil, fmt.Errorf("parse cron for job %q: %w", job.Name, err)
		}
		names[job.Name] = true
		job.Queue = queues.Physical(job.Queue)
		s.entries = append(s.entries, entry{Job: job, schedule: parsed})
	}
	return s, nil
}

func (s *Scheduler) start(at time.Time) error {
	for i := range s.entries {
		job := &s.entries[i]
		// Include an occurrence exactly at startup, but never replay earlier work.
		job.next = job.schedule.Next(at.Add(-time.Nanosecond).In(s.location))
		if job.next.IsZero() {
			return fmt.Errorf("job %q has no future cron occurrence", job.Name)
		}
		s.log.Infow("cron registered", "job", job.Name, "spec", job.Spec, "queue", job.Queue, "next", job.next)
	}
	return nil
}

func (s *Scheduler) Run(ctx context.Context, monitor observer) error {
	if err := s.start(s.now()); err != nil {
		return err
	}
	if monitor != nil {
		stop := s.observe(monitor)
		defer stop()
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		s.tick(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	for i := range s.entries {
		job := &s.entries[i]
		for !job.next.IsZero() && ctx.Err() == nil {
			now := s.now()
			if job.next.After(now) {
				break
			}
			if !now.Before(job.next.Add(retryWindow)) {
				// Jump over expired occurrences after a long pause. A timed-out
				// enqueue might have succeeded, so do not report them as lost.
				s.log.Warnw("cron retry window expired; no further enqueue attempts", "job", job.Name, "scheduled_at", job.next)
				job.next = job.schedule.Next(now.Add(-retryWindow).In(s.location))
				continue
			}
			slot := job.next
			id := fmt.Sprintf("schedule:%s:%d", job.Name, slot.Unix())
			timeout := enqueueTimeout
			if remaining := slot.Add(retryWindow).Sub(now); remaining < timeout {
				timeout = remaining
			}
			attempt, cancel := context.WithTimeout(ctx, timeout)
			_, err := s.client.EnqueueContext(attempt, job.Task,
				asynq.Queue(job.Queue), asynq.TaskID(id), asynq.Retention(retention))
			cancel()
			if err == nil && s.dispatch != nil {
				select {
				case s.dispatch <- dispatch{name: job.Name, at: s.now()}:
				default:
					s.log.Warnw("scheduler observation queue full", "job", job.Name)
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
				s.log.Warnw("cron enqueue failed; retrying the same occurrence", "job", job.Name, "task_id", id, "scheduled_at", slot, "err", err)
				break
			}
			if err == nil {
				s.log.Infow("cron task enqueued", "job", job.Name, "task_id", id, "scheduled_at", slot)
			} else {
				s.log.Debugw("cron occurrence already enqueued", "job", job.Name, "task_id", id)
			}
			// Advance from the planned occurrence, never from the retry time.
			job.next = job.schedule.Next(slot.In(s.location))
		}
	}
}
