package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/casbin/casbin/v2"
	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

var (
	ErrDictionaryInput             = errors.New("字典参数错误")
	ErrDictionaryCodeUsed          = errors.New("字典编码已存在")
	ErrDictionaryRevision          = errors.New("字典已被其他人修改，请刷新后重试")
	ErrDictionaryReferencesChanged = errors.New("配置引用已变化，请重新核对后保存")
	ErrDictionaryInUse             = errors.New("字典仍被系统配置使用，请先更换配置绑定的字典或删除配置")
	ErrDictionaryEnabled           = errors.New("请先停用字典再删除")
	dictionaryCodePattern          = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
)

type DictionaryService struct {
	repo     *repository.DictionaryRepo
	enforcer *casbin.SyncedEnforcer
}

func NewDictionaryService(repo *repository.DictionaryRepo, enforcer *casbin.SyncedEnforcer) *DictionaryService {
	return &DictionaryService{repo: repo, enforcer: enforcer}
}

type DictionaryFields struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Enabled     bool                      `json:"enabled"`
	Items       []model.SysDictionaryItem `json:"items"`
}

type CreateDictionaryRequest struct {
	Code string `json:"code"`
	DictionaryFields
}

type UpdateDictionaryRequest struct {
	Code             *string `json:"code"`
	Revision         int64   `json:"revision"`
	ReferenceVersion *string `json:"reference_version"`
	DictionaryFields
}

type DictionaryDetail struct {
	Record     *model.SysDictionary      `json:"record"`
	Items      []model.SysDictionaryItem `json:"items"`
	References *DictionaryReferences     `json:"references,omitempty"`
}

type DictionaryReferences struct {
	Version    string                      `json:"version"`
	Total      int                         `json:"total"`
	ItemCounts map[string]int              `json:"item_counts"`
	Configs    []DictionaryConfigReference `json:"configs"`
}

// ConfigReferences is ordered by ID. Only IDs and revisions contribute to
// the version, so it never contains a setting's key, name or value.
func referenceVersion(configs []model.SysConfig) string {
	if len(configs) == 0 {
		return ""
	}
	hash := sha256.New()
	for _, cfg := range configs {
		_, _ = fmt.Fprintf(hash, "%d:%d\n", cfg.ID, cfg.Revision) // hash.Hash writes never fail.
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

type DictionaryConfigReference struct {
	Name    string `json:"name"`
	Key     string `json:"key"`
	Enabled bool   `json:"enabled"`
	Item    string `json:"item,omitempty"`
}

func validDictionaryText(text string, max int, allowEmpty bool) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= max &&
		(allowEmpty || strings.TrimSpace(text) != "") && !strings.ContainsFunc(text, unicode.IsControl)
}

func validateDictionaryCode(code string) error {
	if len(code) > 64 || !dictionaryCodePattern.MatchString(code) {
		return fmt.Errorf("%w：编码最多 64 个字符，每段以小写字母开头，可含小写字母、数字和下划线，多段用点分隔", ErrDictionaryInput)
	}
	return nil
}

func (in *DictionaryFields) validate() error {
	switch {
	case !validDictionaryText(in.Name, 64, false):
		return fmt.Errorf("%w：名称须为 1–64 字，不能包含控制字符", ErrDictionaryInput)
	case !validDictionaryDescription(in.Description):
		return fmt.Errorf("%w：说明最多 256 字，仅允许换行控制字符", ErrDictionaryInput)
	case in.Items == nil:
		return fmt.Errorf("%w：请提交完整的 items 数组，清空时使用 []", ErrDictionaryInput)
	case len(in.Items) > 200:
		return fmt.Errorf("%w：每个字典最多 200 项", ErrDictionaryInput)
	}
	seen := make(map[string]bool, len(in.Items))
	for i, item := range in.Items {
		v := item.Value
		switch {
		case !validDictionaryText(v, 64, false) || strings.TrimSpace(v) != v:
			return fmt.Errorf("%w：第 %d 项的值须为 1–64 字，不能包含控制字符或首尾空白", ErrDictionaryInput, i+1)
		case !validDictionaryText(item.Label, 64, false):
			return fmt.Errorf("%w：第 %d 项的标签须为 1–64 字，不能包含控制字符", ErrDictionaryInput, i+1)
		case item.Sort < 0 || item.Sort > 9999:
			return fmt.Errorf("%w：第 %d 项的排序须在 0–9999 范围内", ErrDictionaryInput, i+1)
		case seen[item.Value]:
			return fmt.Errorf("%w：第 %d 项的值 %q 重复", ErrDictionaryInput, i+1, v)
		}
		seen[item.Value] = true
	}
	return nil
}

func validDictionaryDescription(text string) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= 256 &&
		!strings.ContainsFunc(text, func(r rune) bool { return r != '\r' && r != '\n' && unicode.IsControl(r) })
}

func (s *DictionaryService) List(ctx context.Context, page, size int, keyword string, enabled *bool) ([]model.SysDictionary, int64, error) {
	if page < 1 || page > 100000 || size < 1 || size > 100 || !validDictionaryText(keyword, 64, true) {
		return nil, 0, fmt.Errorf("%w：分页参数无效或搜索关键词超过 64 字", ErrDictionaryInput)
	}
	return s.repo.Page(ctx, page, size, strings.TrimSpace(keyword), enabled)
}

func (s *DictionaryService) detail(ctx context.Context, id uint) (*DictionaryDetail, error) {
	record, err := s.repo.ReadWithItems(ctx, id)
	if err != nil {
		return nil, err
	}
	return &DictionaryDetail{Record: record, Items: record.Items}, nil
}

func (s *DictionaryService) GetByID(ctx context.Context, op Operator, id uint) (*DictionaryDetail, error) {
	canRead, err := op.allowsEndpoint(s.enforcer.Enforce, http.MethodGet, "/admin/configs")
	if err != nil {
		return nil, err
	}
	var result *DictionaryDetail
	err = s.repo.Transaction(ctx, func(ctx context.Context) error {
		var err error
		result, err = s.detail(ctx, id)
		if err != nil {
			return err
		}
		configs, err := s.repo.ConfigReferences(ctx, id)
		if err != nil || len(configs) == 0 {
			return err
		}
		// Never return a raw config value. An old selection can be absent
		// from the dictionary. Only current dictionary items can be named.
		refs := &DictionaryReferences{Version: referenceVersion(configs), Total: len(configs), ItemCounts: make(map[string]int)}
		for _, item := range result.Items {
			refs.ItemCounts[item.Value] = 0
		}
		for _, config := range configs {
			item := ""
			if _, known := refs.ItemCounts[config.Value]; known {
				item = config.Value
				refs.ItemCounts[item]++
			}
			if canRead {
				refs.Configs = append(refs.Configs, DictionaryConfigReference{
					Name: config.Name, Key: config.Key, Enabled: config.Enabled, Item: item,
				})
			}
		}
		result.References = refs
		return nil
	})
	return result, err
}

func (s *DictionaryService) Create(ctx context.Context, req *CreateDictionaryRequest) (*DictionaryDetail, error) {
	if err := validateDictionaryCode(req.Code); err != nil {
		return nil, err
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	record := &model.SysDictionary{
		Code: req.Code, Name: strings.TrimSpace(req.Name), Description: strings.TrimSpace(req.Description),
		Enabled: req.Enabled, Revision: 1,
	}
	var result *DictionaryDetail
	err := s.repo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, record); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrDictionaryCodeUsed
			}
			return err
		}
		if err := s.repo.InsertItems(ctx, record.ID, req.Items); err != nil {
			return err
		}
		var err error
		result, err = s.detail(ctx, record.ID)
		return err
	})
	return result, err
}

func (s *DictionaryService) Update(ctx context.Context, id uint, req *UpdateDictionaryRequest) (*DictionaryDetail, error) {
	if id == 0 || req.Revision < 1 {
		return nil, fmt.Errorf("%w：id 和 revision 须为正整数", ErrDictionaryInput)
	}
	if req.Code != nil {
		if err := validateDictionaryCode(*req.Code); err != nil {
			return nil, err
		}
	}
	if err := req.validate(); err != nil {
		return nil, err
	}

	// Read the audit snapshot before the write transaction. The conditional
	// update below still rejects a concurrent change without upgrading a read lock.
	before, err := s.repo.ReadWithItems(ctx, id)
	if err != nil {
		return nil, err
	}
	if before.Revision != req.Revision {
		return nil, ErrDictionaryRevision
	}
	var result *DictionaryDetail
	err = s.repo.Transaction(ctx, func(ctx context.Context) error {
		updated, err := s.repo.UpdateRevision(ctx, id, req.Revision, req.Code, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.Enabled)
		if err != nil {
			return err
		}
		if !updated {
			current, err := s.repo.GetByID(ctx, id)
			if err != nil {
				return err
			}
			if req.Code != nil && *req.Code != current.Code {
				return fmt.Errorf("%w：字典编码创建后无法修改", ErrDictionaryInput)
			}
			return ErrDictionaryRevision
		}
		// Updating the parent has acquired the lock shared by config validation.
		// An explicit empty version means the preview had no bindings.
		if req.ReferenceVersion != nil {
			configs, err := s.repo.ConfigReferences(ctx, id)
			if err != nil {
				return err
			}
			if referenceVersion(configs) != *req.ReferenceVersion {
				return ErrDictionaryReferencesChanged
			}
		}
		audit.Add(ctx, before.Code+" · 名称", before.Name, strings.TrimSpace(req.Name))
		audit.Add(ctx, before.Code+" · 说明", before.Description, strings.TrimSpace(req.Description))
		audit.Add(ctx, before.Code+" · 启用状态", before.Enabled, req.Enabled)
		audit.DictionaryItems(ctx, before.Code, before.Items, req.Items)
		if err := s.repo.ClearItems(ctx, id); err != nil {
			return err
		}
		if err := s.repo.InsertItems(ctx, id, req.Items); err != nil {
			return err
		}
		result, err = s.detail(ctx, id)
		return err
	})
	return result, err
}

func (s *DictionaryService) Delete(ctx context.Context, id uint, revision int64) error {
	if id == 0 || revision < 1 {
		return fmt.Errorf("%w：id 和 revision 须为正整数", ErrDictionaryInput)
	}
	return s.repo.Transaction(ctx, func(ctx context.Context) error {
		deleted, err := s.repo.DeleteDisabled(ctx, id, revision)
		if errors.Is(err, gorm.ErrForeignKeyViolated) {
			return ErrDictionaryInUse
		}
		if err != nil {
			return err
		}
		if !deleted {
			current, err := s.repo.GetByID(ctx, id)
			if err != nil {
				return err
			}
			if current.Revision != revision {
				return ErrDictionaryRevision
			}
			if current.Enabled {
				return ErrDictionaryEnabled
			}
			return ErrDictionaryInUse
		}
		// Also clear children on SQLite connections with FK enforcement disabled.
		return s.repo.ClearItems(ctx, id)
	})
}
