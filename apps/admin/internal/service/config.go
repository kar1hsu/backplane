package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"gorm.io/gorm"
)

type ConfigService struct {
	repo    *repository.ConfigRepo
	cache   *setting.Cache
	cacheMu sync.Mutex
}

func NewConfigService(repo *repository.ConfigRepo, cache *setting.Cache) *ConfigService {
	return &ConfigService{repo: repo, cache: cache}
}

var configKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

func validateConfigMetadata(name, group, remark string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 128 {
		return errors.New("配置名称须为 1–128 个字符")
	}
	if utf8.RuneCountInString(group) > 64 || utf8.RuneCountInString(remark) > 255 {
		return errors.New("分组最多 64 个字符，备注最多 255 个字符")
	}
	return nil
}

// validateConfigValue checks value against the config's type, so a typo like
// "30天" in an int setting is rejected instead of silently read back as 0.
func validateConfigValue(typ, options, value, previousOptions string) error {
	if len(value) > 4096 {
		return errors.New("配置值不能超过 4096 字节")
	}
	switch typ {
	case "string", "text":
		return nil
	case "int":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return fmt.Errorf("值必须是整数: %q", value)
		}
	case "float":
		if n, err := strconv.ParseFloat(value, 64); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return fmt.Errorf("值必须是数字: %q", value)
		}
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("值必须是 true 或 false: %q", value)
		}
	case "json":
		if value != "" && !json.Valid([]byte(value)) {
			return errors.New("值必须是合法的 JSON")
		}
	case "select":
		match, err := matchConfigSelection(options, value)
		if err != nil || match.exact {
			return err
		}
		if match.legacyNumber != "" && previousOptions != "" {
			previous, err := matchConfigSelection(previousOptions, value)
			if err == nil && !previous.exact && previous.legacyNumber == match.legacyNumber {
				return nil
			}
		}
		return fmt.Errorf("值不在可选项中: %q", value)
	default:
		return fmt.Errorf("不支持的配置类型: %s", typ)
	}
	return nil
}

type configSelectionMatch struct {
	exact        bool
	legacyNumber string
}

// Older option arrays used strings or objects with numeric or boolean values.
func matchConfigSelection(options, value string) (configSelectionMatch, error) {
	var items []any
	decoder := json.NewDecoder(strings.NewReader(options))
	decoder.UseNumber()
	if !json.Valid([]byte(options)) || decoder.Decode(&items) != nil || len(items) == 0 {
		return configSelectionMatch{}, errors.New("select 选项必须是非空 JSON 数组")
	}
	seen := make(map[string]bool, len(items))
	legacyMatches := 0
	var legacyNumber string
	for _, item := range items {
		if obj, ok := item.(map[string]any); ok {
			item = obj["value"]
		} else if _, ok := item.(string); !ok {
			return configSelectionMatch{}, errors.New("select 选项应为字符串或包含 value 的对象")
		}
		var option string
		switch v := item.(type) {
		case string:
			option = v
		case json.Number:
			option = v.String()
			if option != value {
				// The old backend compared numeric options as float64 strings.
				if n, err := v.Float64(); err == nil && strconv.FormatFloat(n, 'g', -1, 64) == value {
					legacyMatches++
					legacyNumber = option
				}
			}
		case bool:
			option = strconv.FormatBool(v)
		default:
			return configSelectionMatch{}, errors.New("select 选项缺少有效的存储值")
		}
		if option == "" || seen[option] {
			return configSelectionMatch{}, errors.New("select 选项的存储值必填且不能重复")
		}
		seen[option] = true
	}
	if legacyMatches != 1 {
		legacyNumber = ""
	}
	return configSelectionMatch{exact: seen[value], legacyNumber: legacyNumber}, nil
}

func (s *ConfigService) List(ctx context.Context, group string) ([]model.SysConfig, error) {
	q := &sharedrepo.QueryOptions{Order: []string{"sort ASC", "id ASC"}}
	if group != "" {
		q.Where = map[string]interface{}{"group": group}
	}
	return s.repo.List(ctx, q)
}

type ConfigItem struct {
	Key      string  `json:"key" binding:"required"`
	Value    string  `json:"value"`
	Revision *uint64 `json:"revision"`
}

// BatchUpdate writes many values in one transaction, then re-syncs the cache.
// Every key must exist, be editable and hold a value valid for its type.
func (s *ConfigService) BatchUpdate(ctx context.Context, items []ConfigItem) error {
	if len(items) == 0 {
		return nil
	}
	keys := make([]string, 0, len(items))
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	existing, err := s.repo.ListByKeys(ctx, keys)
	if err != nil {
		return err
	}
	byKey := make(map[string]model.SysConfig, len(existing))
	for _, c := range existing {
		byKey[c.Key] = c
	}
	if err := s.repo.Transaction(ctx, func(ctx context.Context) error {
		for _, it := range items {
			c, ok := byKey[it.Key]
			if !ok {
				return fmt.Errorf("配置不存在或重复: %s", it.Key)
			}
			delete(byKey, it.Key)
			if it.Revision != nil && *it.Revision != c.Revision {
				return repository.ErrConfigChanged
			}
			if err := checkConfigEdit(&c, it.Value, c.Options); err != nil {
				return err
			}
			if err := s.repo.UpdateAtRevision(ctx, &c, map[string]any{"value": it.Value}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return s.refreshAfterWrite(ctx, "")
}

type CreateConfigRequest struct {
	Group   string `json:"group"`
	Key     string `json:"key" binding:"required"`
	Name    string `json:"name" binding:"required"`
	Value   string `json:"value"`
	Type    string `json:"type"`
	Options string `json:"options"`
	Enabled *bool  `json:"enabled"`
	Remark  string `json:"remark"`
	Sort    int    `json:"sort"`
}

func (s *ConfigService) Create(ctx context.Context, req *CreateConfigRequest) error {
	if len(req.Key) > 128 || !configKeyPattern.MatchString(req.Key) {
		return errors.New("配置键应为小写标识，可用点分段，最长 128 个字符")
	}
	if err := validateConfigMetadata(req.Name, req.Group, req.Remark); err != nil {
		return err
	}
	typ := req.Type
	if typ == "" {
		typ = "string"
	}
	if err := validateConfigValue(typ, req.Options, req.Value, ""); err != nil {
		return err
	}
	exists, err := s.repo.Exists(ctx, &sharedrepo.QueryOptions{
		Where: map[string]interface{}{"key": req.Key},
	})
	if err != nil {
		return err
	}
	if exists {
		return errors.New("配置键已存在")
	}
	c := &model.SysConfig{
		Group: req.Group, Key: req.Key, Name: req.Name, Value: req.Value,
		Type: typ, Options: req.Options, Enabled: req.Enabled == nil || *req.Enabled,
		Remark: req.Remark, Sort: req.Sort, Editable: true, Builtin: false,
	}
	if err := s.repo.CreateConfig(ctx, c); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return errors.New("配置键已存在")
		}
		return err
	}
	return s.refreshAfterWrite(ctx, req.Key)
}

type UpdateConfigRequest struct {
	Group    string  `json:"group"`
	Name     string  `json:"name" binding:"required"`
	Value    string  `json:"value"`
	Type     string  `json:"type"`
	Options  *string `json:"options"`
	Enabled  *bool   `json:"enabled"`
	Key      *string `json:"key"`
	Revision *uint64 `json:"revision"`
	Remark   string  `json:"remark"`
	Sort     int     `json:"sort"`
}

// Update edits a config's metadata and value (the key is immutable), then
// refreshes the cache for that key.
func (s *ConfigService) Update(ctx context.Context, id uint, req *UpdateConfigRequest) error {
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "配置不存在")
	}
	if req.Revision != nil && *req.Revision != c.Revision {
		return repository.ErrConfigChanged
	}
	if err := validateConfigMetadata(req.Name, req.Group, req.Remark); err != nil {
		return err
	}
	if (req.Type != "" && req.Type != c.Type) || (req.Key != nil && *req.Key != c.Key) {
		return errors.New("配置键和值类型创建后不可修改")
	}
	options := c.Options
	if req.Options != nil {
		options = *req.Options
	}
	if c.Builtin && (options != c.Options || (req.Enabled != nil && !*req.Enabled)) {
		return errors.New("内置配置不可停用或修改选项")
	}
	if err := checkConfigEdit(c, req.Value, options); err != nil {
		return err
	}
	fields := map[string]any{"group": req.Group, "name": req.Name, "value": req.Value,
		"options": options, "remark": req.Remark, "sort": req.Sort}
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}
	if err := s.repo.UpdateAtRevision(ctx, c, fields); err != nil {
		return err
	}
	return s.refreshAfterWrite(ctx, c.Key)
}

// Metadata edits preserve historical values unless the selection options change.
func checkConfigEdit(c *model.SysConfig, value, options string) error {
	if value == c.Value && (c.Type != "select" || c.Options == options) {
		return nil
	}
	if !c.Editable && value != c.Value {
		return fmt.Errorf("配置不允许修改: %s", c.Key)
	}
	var previousOptions string
	if value == c.Value {
		previousOptions = c.Options
	}
	if err := validateConfigValue(c.Type, options, value, previousOptions); err != nil {
		return fmt.Errorf("%s: %w", c.Key, err)
	}
	return nil
}

func (s *ConfigService) Delete(ctx context.Context, id uint, revision *uint64) error {
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "配置不存在")
	}
	if c.Builtin {
		return errors.New("内置配置不可删除")
	}
	if revision != nil && *revision != c.Revision {
		return repository.ErrConfigChanged
	}
	if c.Enabled {
		return errors.New("请先停用配置再删除")
	}
	if err := s.repo.DeleteAtRevision(ctx, c); err != nil {
		return err
	}
	return s.refreshAfterWrite(ctx, c.Key)
}

func (s *ConfigService) refreshAfterWrite(ctx context.Context, key string) error {
	if err := s.Refresh(context.WithoutCancel(ctx), key); err != nil {
		return fmt.Errorf("配置已保存，缓存刷新失败，请刷新缓存: %w", err)
	}
	return nil
}

// Refresh re-syncs the cache: a single key when given, otherwise everything.
func (s *ConfigService) Refresh(ctx context.Context, key string) error {
	// Serialize snapshots in the single Admin writer so an older refresh
	// cannot overwrite a newer edit or republish a disabled setting.
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if key != "" {
		cfg, err := s.repo.GetByKey(ctx, key)
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !cfg.Enabled) {
			return s.cache.Delete(key)
		}
		if err != nil {
			return err
		}
		return s.cache.Set(key, cfg.Value)
	}
	return s.cache.RefreshAll(ctx, s.repo.DB(ctx))
}
