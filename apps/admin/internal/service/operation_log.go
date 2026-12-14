package service

import (
	"context"
	"errors"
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

var ErrLogTimeRange = errors.New("日志时间无效，请检查日期格式和起止顺序")

// The route selects the log kind. Listing and exporting share exactly the same filters.
func (req *ListOperationLogRequest) query() (*sharedrepo.QueryOptions, error) {
	times, err := req.timeConditions()
	if err != nil {
		return nil, err
	}
	kind := req.Kind
	if kind == "" {
		kind = model.LogOperation
	}
	q := &sharedrepo.QueryOptions{
		Where: map[string]interface{}{"kind": kind},
		Order: []string{"id DESC"},
		Conds: times,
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
	if req.ConfigKey != "" {
		// Match only the field name or a metadata suffix in the encoded change.
		// A value containing the key, or a longer key, must not appear in its history.
		field := `%"field":"` + escapeLikeText(req.ConfigKey)
		q.Conds = append(q.Conds, sharedrepo.Cond{
			Query: "route IN ? AND (changes LIKE ? ESCAPE '!' OR changes LIKE ? ESCAPE '!')",
			Args:  []any{[]string{"/admin/configs", "/admin/configs/:id"}, field + `"%`, field + " · %"},
		})
	}
	if req.Keyword != "" {
		kw := "%" + escapeLikeText(req.Keyword) + "%"
		match := "(action LIKE ? ESCAPE '!' OR path LIKE ? ESCAPE '!' OR changes LIKE ? ESCAPE '!')"
		if kind == model.LogLogin {
			match = "(action LIKE ? ESCAPE '!' OR error_msg LIKE ? ESCAPE '!' OR user_agent LIKE ? ESCAPE '!')"
		}
		q.Conds = append(q.Conds, sharedrepo.Cond{Query: match, Args: []any{kw, kw, kw}})
	}
	return q, nil
}

func escapeLikeText(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func (s *OperationLogService) List(ctx context.Context, page, pageSize int, req *ListOperationLogRequest) ([]model.SysOperationLog, int64, error) {
	q, err := req.query()
	if err != nil {
		return nil, 0, err
	}
	return s.repo.PageList(ctx, page, pageSize, q)
}

func (s *OperationLogService) Export(ctx context.Context, req *ListOperationLogRequest, write func(*model.SysOperationLog) error) error {
	q, err := req.query()
	if err != nil {
		return err
	}
	return s.repo.Export(ctx, q, write)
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

func (req *ListOperationLogRequest) timeConditions() ([]sharedrepo.Cond, error) {
	var conditions []sharedrepo.Cond
	var start time.Time
	if req.StartTime != "" {
		var err error
		start, err = parseLogTime(req.StartTime)
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, sharedrepo.Cond{Query: "created_at >= ?", Args: []any{start}})
	}
	if req.EndTime == "" {
		return conditions, nil
	}
	end, err := parseLogTime(req.EndTime)
	if err != nil {
		return nil, err
	}
	// Include the entire selected second or local calendar day. An explicit
	// fraction, even .000, requests an exact inclusive cutoff.
	query := "created_at < ?"
	exact := strings.ContainsAny(req.EndTime, ".,")
	switch {
	case len(req.EndTime) == len(time.DateOnly):
		end = end.AddDate(0, 0, 1)
	case exact:
		query = "created_at <= ?"
	default:
		end = end.Add(time.Second)
	}
	if req.StartTime != "" && (start.After(end) || (!exact && start.Equal(end))) {
		return nil, ErrLogTimeRange
	}
	return append(conditions, sharedrepo.Cond{Query: query, Args: []any{end}}), nil
}

// Offset-free inputs use the system timezone. Convert RFC3339 instants to
// the same location before comparing them with database timestamps.
func parseLogTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, time.DateTime, time.DateOnly} {
		t, err := time.ParseInLocation(layout, s, time.Local)
		if err != nil {
			continue
		}
		if layout == time.RFC3339 && !strings.HasSuffix(s, "Z") {
			// Go also accepts offsets with hour 24 or minute 60.
			offset := s[len(s)-len("-07:00"):]
			if offset[1:3] > "23" || offset[4:] > "59" {
				return time.Time{}, ErrLogTimeRange
			}
		}
		if layout != time.RFC3339 && !strings.HasPrefix(s, t.Format(layout)) {
			// A wall clock time in a daylight-saving gap is normalized by Go.
			return time.Time{}, ErrLogTimeRange
		}
		return t.Local(), nil
	}
	return time.Time{}, ErrLogTimeRange
}
