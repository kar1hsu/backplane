package task

import (
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func testMonitor(t *testing.T) (*Monitor, *miniredis.Miniredis) {
	t.Helper()
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	return NewMonitor(client, "dev:"), srv
}

func TestMonitorSchedulerExpiryAndHistory(t *testing.T) {
	m, srv := testMonitor(t)
	ctx := t.Context()
	start := time.Unix(1740700000, 0)
	check := func(want int, now time.Time) []SchedulerInstance {
		t.Helper()
		got, err := m.Schedulers(ctx, now)
		if err != nil || got == nil || len(got) != want {
			t.Fatalf("at %v got %+v, %v, want %d", now, got, err, want)
		}
		return got
	}
	check(0, start)
	for _, id := range []string{"a", "b", "b"} {
		if err := m.Heartbeat(ctx, id, start); err != nil {
			t.Fatal(err)
		}
	}
	check(2, start)
	latest := start.Add(HeartbeatInterval)
	if err := m.Heartbeat(ctx, "b", latest); err != nil {
		t.Fatal(err)
	}
	online := check(1, start.Add(heartbeatTTL))
	if online[0].ID != "b" || !online[0].HeartbeatAt.Equal(latest) {
		t.Fatalf("online: %+v", online)
	}
	if err := m.Leave(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	check(0, start.Add(heartbeatTTL))
	name := OperationLogCleanupSchedule().Name
	if err := m.Dispatched(ctx, name, start); err != nil {
		t.Fatal(err)
	}
	srv.FastForward(heartbeatTTL)
	h, err := m.History(ctx)
	if err != nil || h.LastHeartbeat == nil || !h.LastHeartbeat.Equal(latest) || !h.Dispatched[name].Equal(start) || h.Executions == nil {
		t.Fatalf("history: %+v, %v", h, err)
	}
	srv.FastForward(historyTTL)
	h, err = m.History(ctx)
	if err != nil || h.LastHeartbeat != nil || len(h.Dispatched) != 0 {
		t.Fatalf("expired: %+v %v", h, err)
	}
}

func TestMonitorOutOfOrderHeartbeats(t *testing.T) {
	m, _ := testMonitor(t)
	ctx := t.Context()
	latest := time.UnixMilli(1740700000123)
	for _, beat := range []SchedulerInstance{
		{ID: "b", HeartbeatAt: latest},
		{ID: "a", HeartbeatAt: latest.Add(-time.Second)},
		{ID: "b", HeartbeatAt: latest.Add(-2 * time.Second)},
	} {
		if err := m.Heartbeat(ctx, beat.ID, beat.HeartbeatAt); err != nil {
			t.Fatal(err)
		}
	}
	online, err := m.Schedulers(ctx, latest)
	if err != nil || len(online) != 2 || online[0].ID != "b" || !online[0].HeartbeatAt.Equal(latest) {
		t.Fatalf("scheduler heartbeats = %+v, %v", online, err)
	}
	for _, instance := range online {
		if err := m.Leave(ctx, instance.ID); err != nil {
			t.Fatal(err)
		}
	}
	history, err := m.History(ctx)
	if err != nil || history.LastHeartbeat == nil || !history.LastHeartbeat.Equal(latest) {
		t.Fatalf("last heartbeat after shutdown = %v, %v", history.LastHeartbeat, err)
	}
}

func TestMonitorExecutionBoundAndPrefix(t *testing.T) {
	m, srv := testMonitor(t)
	ctx := t.Context()
	var zero int64
	for i := 0; i <= historyLimit; i++ {
		if err := m.Record(ctx, Execution{ID: strconv.Itoa(i), Queue: "dev:low", Status: "success", Deleted: &zero}); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Record(ctx, Execution{ID: "foreign", Queue: "dev:other:low"}); err == nil {
		t.Fatal("accepted an execution from a different project")
	}
	h, err := m.History(ctx)
	if err != nil || len(h.Executions) != historyLimit || h.Executions[0].ID != strconv.Itoa(historyLimit) || h.Executions[historyLimit-1].ID != "1" || h.Executions[0].Deleted == nil || *h.Executions[0].Deleted != 0 {
		t.Fatalf("recent execution list: %+v, %v", h, err)
	}
	if h.Executions[0].Queue != "low" {
		t.Fatalf("execution queue = %q, want low", h.Executions[0].Queue)
	}
	other, err := NewMonitor(m.client, "test:").History(ctx)
	if err != nil || len(other.Executions) > 0 {
		t.Fatalf("unexpected executions: %+v, %v", other, err)
	}
	srv.FastForward(historyTTL)
	h, err = m.History(ctx)
	if err != nil || len(h.Executions) > 0 {
		t.Fatalf("expected expired history, got %+v, %v", h, err)
	}
	srv.SetError("test unavailable")
	if _, err := m.Schedulers(ctx, time.Now()); err == nil {
		t.Fatal("outage returned as zero schedulers")
	}
	if _, err := m.History(ctx); err == nil {
		t.Fatal("outage returned as empty history")
	}
}
