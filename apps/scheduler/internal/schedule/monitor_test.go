package schedule

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/task"
	"go.uber.org/zap"
)

type submitFunc func() error

func (f submitFunc) EnqueueContext(context.Context, *asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error) {
	return nil, f()
}

type testObserver struct {
	beats      []task.SchedulerInstance
	dispatches []dispatch
	left       string
	slow       bool
}

func (o *testObserver) Heartbeat(ctx context.Context, id string, at time.Time) error {
	o.beats = append(o.beats, task.SchedulerInstance{ID: id, HeartbeatAt: at})
	if o.slow {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func (o *testObserver) Dispatched(_ context.Context, name string, at time.Time) error {
	o.dispatches = append(o.dispatches, dispatch{name, at})
	return errors.New("monitor unavailable")
}

func (o *testObserver) Leave(ctx context.Context, id string) error {
	if _, bounded := ctx.Deadline(); bounded && ctx.Err() == nil {
		o.left = id
	}
	return nil
}

func TestSchedulerInstanceLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		observers := []*testObserver{{}, {}}
		done := make(chan error, len(observers))
		for _, monitor := range observers {
			s, err := New(submitFunc(func() error { return nil }), time.UTC, zap.NewNop().Sugar(), "")
			if err != nil {
				t.Fatal(err)
			}
			go func() { done <- s.Run(ctx, monitor) }()
		}
		synctest.Wait()
		time.Sleep(task.HeartbeatInterval)
		synctest.Wait()
		cancel()
		for range observers {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		for _, o := range observers {
			if len(o.beats) != 2 || o.beats[0].ID == "" || !o.beats[0].HeartbeatAt.Equal(start) {
				t.Fatalf("startup heartbeat = %+v", o.beats)
			}
			if o.beats[1].ID != o.beats[0].ID || !o.beats[1].HeartbeatAt.Equal(start.Add(task.HeartbeatInterval)) || o.left != o.beats[0].ID {
				t.Fatalf("heartbeat or shutdown = %+v", o)
			}
		}
		if observers[0].beats[0].ID == observers[1].beats[0].ID {
			t.Fatal("scheduler replicas share an ID")
		}
	})
}

func TestSchedulerObservesOnlyConfirmedEnqueues(t *testing.T) {
	slot := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	now := slot
	outcome := context.DeadlineExceeded
	s := replica(t, submitFunc(func() error {
		now = now.Add(70 * time.Millisecond)
		return outcome
	}), slot, dailyJob("low"))
	s.now = func() time.Time { return now }
	monitor := &testObserver{}
	flush := s.observe(monitor)
	s.tick(t.Context())
	if !s.entries[0].next.Equal(slot) {
		t.Fatal("failed submission advanced the cursor")
	}
	outcome = nil
	now = slot.Add(2 * time.Minute)
	s.tick(t.Context())
	confirmed := now
	outcome = asynq.ErrTaskIDConflict
	now = slot.AddDate(0, 0, 1)
	s.tick(t.Context())
	flush()
	if len(monitor.dispatches) != 1 || monitor.dispatches[0] != (dispatch{"cleanup", confirmed}) {
		t.Fatalf("dispatch history = %+v", monitor.dispatches)
	}
	if !s.entries[0].next.Equal(slot.AddDate(0, 0, 2)) {
		t.Fatal("a reporting error or conflict changed the next occurrence")
	}
}

func TestSlowHeartbeatDoesNotDelaySubmissionOrShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queued := false
		monitor := &testObserver{slow: true}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s, err := New(submitFunc(func() error { queued = true; return nil }), time.UTC, zap.NewNop().Sugar(), "", dailyJob("low"))
		if err != nil {
			t.Fatal(err)
		}
		s.now = func() time.Time { return time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC) }
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx, monitor) }()
		synctest.Wait()
		if !queued || len(monitor.beats) != 1 {
			t.Fatal("a slow heartbeat blocked the startup occurrence")
		}
		start := time.Now()
		cancel()
		if err := <-done; err != nil || time.Since(start) > 2*observationTimeout || monitor.left == "" {
			t.Fatalf("shutdown took %s, leave = %q, err = %v", time.Since(start), monitor.left, err)
		}
	})
}
