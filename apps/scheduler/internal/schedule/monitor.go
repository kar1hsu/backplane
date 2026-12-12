package schedule

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/kar1hsu/backplane/internal/task"
)

const observationTimeout = 500 * time.Millisecond

type observer interface {
	Heartbeat(context.Context, string, time.Time) error
	Leave(context.Context, string) error
	Dispatched(context.Context, string, time.Time) error
}

type dispatch struct {
	name string
	at   time.Time
}

// The cron loop must never wait for monitoring I/O. Buffer a full retry
// window for every job, even for the shortest (one minute) cron interval.
func (s *Scheduler) observe(monitor observer) func() {
	s.dispatch = make(chan dispatch, len(s.entries)*int(retryWindow/time.Minute+1))
	instance := "scheduler-" + rand.Text()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer s.report(context.Background(), "leave", func(ctx context.Context) error {
			return monitor.Leave(ctx, instance)
		})
		heartbeat := func(ctx context.Context) error {
			return monitor.Heartbeat(ctx, instance, time.Now())
		}
		ticker := time.NewTicker(task.HeartbeatInterval)
		defer ticker.Stop()
		s.report(ctx, "heartbeat", heartbeat)
		for ctx.Err() == nil {
			select {
			case <-ticker.C:
				s.report(ctx, "heartbeat", heartbeat)
			case event, ok := <-s.dispatch:
				if !ok {
					return
				}
				s.report(ctx, "dispatch", func(ctx context.Context) error {
					return monitor.Dispatched(ctx, event.name, event.at)
				})
			}
		}
	}()
	return func() {
		// Drain successful submissions before leaving, with a single total
		// budget even if the monitor has become unreachable.
		close(s.dispatch)
		timer := time.AfterFunc(observationTimeout, cancel)
		<-done
		timer.Stop()
		cancel()
	}
}

func (s *Scheduler) report(parent context.Context, operation string, write func(context.Context) error) {
	defer func() {
		if recover() != nil {
			s.log.Warnw("scheduler observer panicked", "operation", operation)
		}
	}()
	ctx, cancel := context.WithTimeout(parent, observationTimeout)
	defer cancel()
	if err := write(ctx); err != nil {
		s.log.Warnw("scheduler observation failed", "operation", operation)
	}
}
