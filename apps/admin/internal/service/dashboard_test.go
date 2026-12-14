package service

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func TestDashboardSectionsAreIndependent(t *testing.T) {
	f := setupServiceFixture(t)
	mini := miniredis.RunT(t)
	pool := redis.NewClient(&redis.Options{Addr: mini.Addr(), MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = pool.Close() })
	readiness, err := server.NewReadiness(f.db, pool)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	monitor := task.NewMonitor(pool, "test:")
	if err := monitor.Heartbeat(ctx, "one", time.Now()); err != nil {
		t.Fatal(err)
	}
	inspector := inspectorStub{servers: []*asynq.ServerInfo{
		{Status: "active", Queues: map[string]int{"other:default": 1}},
		{Status: "active", Queues: map[string]int{"test:low": 1}},
		{Status: "stopped", Queues: map[string]int{"test:default": 1}},
	}}
	tasks := NewTaskService(inspector, monitor, time.UTC)
	s := NewDashboardService(f.enforcer, sharedrepo.NewOperationLogRepo(f.db), tasks, readiness, zap.NewNop().Sugar())
	// The log table has not been created. A role without permissions cannot
	// infer whether a resource is unavailable.
	d := s.Overview(ctx, Operator{})
	if len(d.Unavailable) != 0 || d.Dependencies != nil || d.Operations != nil || d.Logins != nil || d.Tasks != nil {
		t.Fatalf("unexpected sections: %+v", d)
	}
	d = s.Overview(ctx, superAdmin)
	if !slices.Equal(d.Unavailable, []string{"operations", "logins"}) || d.Dependencies == nil || !d.Dependencies.Ready() || d.Tasks == nil || d.Tasks.Workers != 1 || d.Tasks.Schedulers != 1 || d.Tasks.Unserved != 1 || d.Tasks.Pending != 6 || d.Tasks.Retry != 2 || d.Tasks.Archived != 2 {
		t.Fatalf("unexpected partial dashboard: %+v, tasks: %+v", d, d.Tasks)
	}
	if err := f.db.AutoMigrate(&model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	tasks.inspector = inspectorStub{err: errors.New("cannot inspect")}
	d = s.Overview(ctx, superAdmin)
	if !slices.Equal(d.Unavailable, []string{"tasks"}) || d.Tasks != nil || d.Logins == nil || len(*d.Logins) != 0 || d.Operations == nil || d.Operations.Total != 0 {
		t.Fatalf("inspection failure must not report offline workers: %+v", d)
	}
	mini.SetError("offline")
	d = s.Overview(ctx, superAdmin)
	if d.Dependencies == nil || d.Dependencies.Redis != "down" || d.Dependencies.Database != "up" || d.Tasks != nil || !slices.Contains(d.Unavailable, "tasks") {
		t.Fatalf("Redis outage: %+v", d)
	}
}

func TestDashboardOperationDayAndLatestLogins(t *testing.T) {
	f := setupServiceFixture(t)
	if err := f.db.AutoMigrate(&model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/admin/operation-logs", "/admin/login-logs"} {
		if ok, err := f.enforcer.AddPolicy("reader", path, "GET"); err != nil || !ok {
			t.Fatalf("grant: %v, %v", ok, err)
		}
	}
	// Use a known time zone different from the process default.
	loc, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for i, at := range []time.Time{today.Add(-time.Second), today, today.Add(time.Second), today.AddDate(0, 0, 1), today} {
		op := model.SysOperationLog{Kind: model.LogOperation, Success: i == 1}
		op.CreatedAt = at
		f.mustCreate(t, &op)
		if i == 4 {
			if err := f.db.Delete(&op).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 7; i++ {
		entry := model.SysOperationLog{Kind: model.LogLogin, Route: "/admin/login", Username: fmt.Sprintf("user%d", i), Success: i%2 == 0}
		if i == 6 {
			entry.Route = "/admin/logout"
		}
		entry.CreatedAt = today.Add(time.Duration(i) * time.Second)
		f.mustCreate(t, &entry)
	}
	s := NewDashboardService(f.enforcer, sharedrepo.NewOperationLogRepo(f.db), NewTaskService(inspectorStub{}, nil, loc), nil, zap.NewNop().Sugar())
	d := s.Overview(t.Context(), Operator{RoleCodes: []string{"reader"}})
	if d.Timezone != loc.String() || d.Operations == nil || d.Operations.Total != 2 || d.Operations.Failed != 1 || d.Tasks != nil || d.Dependencies != nil {
		t.Fatalf("operation summary %+v: %+v", d, d.Operations)
	}
	if d.Logins == nil || len(*d.Logins) != 5 || (*d.Logins)[0].Username != "user5" || (*d.Logins)[0].Success || (*d.Logins)[4].Username != "user1" {
		t.Fatalf("recent logins %+v", d.Logins)
	}
}
