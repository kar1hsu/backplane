package service

import (
	"context"
	"net/http"
	"time"

	"github.com/casbin/casbin/v2"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/server"
	"go.uber.org/zap"
)

// Dashboard is available to every signed-in user. Each section is gated by
// the same live Casbin policy as its source endpoint. A missing section means
// no permission unless it is explicitly listed in Unavailable.
type Dashboard struct {
	AsOf         time.Time                   `json:"as_of"`
	Timezone     string                      `json:"timezone"`
	Dependencies *server.DependencyStatus    `json:"dependencies,omitempty"`
	Tasks        *TaskSummary                `json:"tasks,omitempty"`
	Operations   *sharedrepo.OperationCounts `json:"operations,omitempty"`
	Logins       *[]sharedrepo.LoginSummary  `json:"logins,omitempty"`
	Unavailable  []string                    `json:"unavailable"`
}

type TaskSummary struct {
	Workers    int `json:"workers"`
	Schedulers int `json:"schedulers"`
	Pending    int `json:"pending"`
	Active     int `json:"active"`
	Retry      int `json:"retry"`
	Archived   int `json:"archived"`
	Unserved   int `json:"unserved"`
}

func (view *TaskOverview) summary() *TaskSummary {
	result := &TaskSummary{Schedulers: len(view.Schedulers)}
	for _, worker := range view.Workers {
		if worker.Status == "active" {
			result.Workers++
		}
	}
	for _, q := range view.Queues {
		result.Pending += q.Pending
		result.Active += q.Active
		result.Retry += q.Retry
		result.Archived += q.Archived
		if q.Status == "unserved" {
			result.Unserved++
		}
	}
	return result
}

type DashboardService struct {
	enforcer  *casbin.SyncedEnforcer
	logs      *sharedrepo.OperationLogRepo
	tasks     *TaskService
	readiness *server.Readiness
	log       *zap.SugaredLogger
}

func NewDashboardService(enforcer *casbin.SyncedEnforcer, logs *sharedrepo.OperationLogRepo, tasks *TaskService, readiness *server.Readiness, log *zap.SugaredLogger) *DashboardService {
	return &DashboardService{enforcer: enforcer, logs: logs, tasks: tasks, readiness: readiness, log: log}
}

func (s *DashboardService) Overview(ctx context.Context, op Operator) Dashboard {
	now := time.Now().In(s.tasks.location)
	result := Dashboard{AsOf: now, Timezone: now.Location().String(), Unavailable: []string{}}
	allowed := func(path string) bool {
		ok, err := op.allowsEndpoint(s.enforcer.Enforce, http.MethodGet, path)
		if err != nil {
			s.log.Errorw("check dashboard access", "path", path, "err", err)
			return false
		}
		return ok
	}
	unavailable := func(section string, err error) {
		result.Unavailable = append(result.Unavailable, section)
		if err != nil {
			s.log.Warnw("load dashboard data", "section", section, "err", err)
		}
	}
	if allowed("/admin/operation-logs") {
		// Use the configured calendar day, including daylight-saving transitions.
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		counts, err := s.logs.OperationCounts(ctx, start, start.AddDate(0, 0, 1))
		if err != nil {
			unavailable("operations", err)
		} else {
			result.Operations = &counts
		}
	}
	if allowed("/admin/login-logs") {
		logins, err := s.logs.RecentLogins(ctx, 5)
		if err != nil {
			unavailable("logins", err)
		} else {
			result.Logins = &logins
		}
	}
	if allowed("/admin/tasks") {
		status := s.readiness.Check(ctx)
		result.Dependencies = &status
		if status.Redis != "up" {
			unavailable("tasks", nil)
		} else if live, err := s.tasks.live(ctx, now); err != nil {
			unavailable("tasks", err)
		} else {
			result.Tasks = live.summary()
		}
	}
	return result
}
