package service

import (
	"context"
	"strings"
	"time"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
)

type OperationLogService struct {
	repo     *sharedrepo.OperationLogRepo
	settings *setting.Reader
}

func NewOperationLogService(repo *sharedrepo.OperationLogRepo, settings *setting.Reader) *OperationLogService {
	return &OperationLogService{repo: repo, settings: settings}
}

type ListOperationLogRequest struct {
	Kind      model.LogKind
	Username  string
	Module    string
	ClientIP  string
	Success   *bool
	Keyword   string
	ConfigKey string
	StartTime string
	EndTime   string
}

// The route selects the log kind. Listing and exporting share exactly the same filters.
func (req *ListOperationLogRequest) query() *sharedrepo.QueryOptions {
	kind := req.Kind
	if kind == "" {
		kind = model.LogOperation
	}
	q := &sharedrepo.QueryOptions{
		Where: map[string]interface{}{"kind": kind},
		Order: []string{"id DESC"},
	}
	if req.Username != "" {
		q.Where["username"] = req.Username
	}
	if req.Module != "" {
		q.Where["module"] = req.Module
	}
	if req.ClientIP != "" {
		q.Where["client_ip"] = req.ClientIP
	}
	if req.Success != nil {
		q.Where["success"] = *req.Success
	}
	if start := parseTimeRange(req.StartTime); !start.IsZero() {
		q.Conds = append(q.Conds, sharedrepo.Cond{Query: "created_at >= ?", Args: []interface{}{start}})
	}
	if end := parseTimeRange(req.EndTime); !end.IsZero() {
		// Include the entire second (or local calendar day) selected in the UI.
		query := "created_at < ?"
		switch len(req.EndTime) {
		case len(time.DateOnly):
			end = end.AddDate(0, 0, 1)
		case len(time.DateTime):
			end = end.Add(time.Second)
		default:
			// ParseInLocation also accepts explicit fractional seconds. Preserve
			// that exact cutoff for clients providing a finer timestamp.
			query = "created_at <= ?"
		}
		q.Conds = append(q.Conds, sharedrepo.Cond{Query: query, Args: []interface{}{end}})
	}
	if req.ConfigKey != "" {
		// Match only the field name or a metadata suffix in the encoded change.
		// A value containing the key, or a longer key, must not appear in its history.
		field := `%"field":"` + escapeLogText(req.ConfigKey)
		q.Conds = append(q.Conds, sharedrepo.Cond{
			Query: "route IN ? AND (changes LIKE ? ESCAPE '!' OR changes LIKE ? ESCAPE '!')",
			Args:  []any{[]string{"/admin/configs", "/admin/configs/:id"}, field + `"%`, field + " · %"},
		})
	}
	if req.Keyword != "" {
		kw := "%" + escapeLogText(req.Keyword) + "%"
		match := "(action LIKE ? ESCAPE '!' OR path LIKE ? ESCAPE '!' OR changes LIKE ? ESCAPE '!')"
		if kind == model.LogLogin {
			match = "(action LIKE ? ESCAPE '!' OR error_msg LIKE ? ESCAPE '!' OR user_agent LIKE ? ESCAPE '!')"
		}
		q.Conds = append(q.Conds, sharedrepo.Cond{Query: match, Args: []any{kw, kw, kw}})
	}
	return q
}

func escapeLogText(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func (s *OperationLogService) List(ctx context.Context, page, pageSize int, req *ListOperationLogRequest) ([]model.SysOperationLog, int64, error) {
	return s.repo.PageList(ctx, page, pageSize, req.query())
}

func (s *OperationLogService) Export(ctx context.Context, req *ListOperationLogRequest, write func(*model.SysOperationLog) error) error {
	return s.repo.Export(ctx, req.query(), write)
}

func (s *OperationLogService) GetByID(ctx context.Context, kind model.LogKind, id uint) (*model.SysOperationLog, error) {
	return s.repo.GetOne(ctx, &sharedrepo.QueryOptions{Where: map[string]any{"kind": kind, "id": id}})
}

func (s *OperationLogService) Delete(ctx context.Context, id uint) error {
	return s.repo.DeleteOperation(ctx, id)
}

func (s *OperationLogService) Clear(ctx context.Context) error {
	return s.repo.Clear(ctx)
}

type RetentionPreview struct {
	Enabled bool       `json:"enabled"`
	Days    int        `json:"days"`
	Cutoff  *time.Time `json:"cutoff"`
	Count   int64      `json:"count"`
}

func (s *OperationLogService) Preview(ctx context.Context, days *int) (RetentionPreview, error) {
	var result RetentionPreview
	if days == nil {
		rule, err := s.settings.OperationLogRetention(ctx)
		if err != nil {
			return result, err
		}
		days = &rule.Days
	}
	if *days == 0 {
		return result, nil
	}
	cutoff := time.Now().AddDate(0, 0, -*days)
	count, err := s.repo.CountBefore(ctx, cutoff)
	return RetentionPreview{Enabled: true, Days: *days, Cutoff: &cutoff, Count: count}, err
}

// parseTimeRange accepts "2006-01-02 15:04:05" or "2006-01-02" in local time and
// returns the zero time on empty/invalid input (the filter then skips it).
func parseTimeRange(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.DateTime, time.DateOnly} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}
