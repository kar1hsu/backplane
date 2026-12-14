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

	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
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

var (
	configKeyPattern       = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	errConfigRevision      = errors.New("配置版本须为正整数")
	ErrConfigSyncPending   = errors.New("配置已保存，缓存待同步")
	ErrConfigBatchTooLarge = errors.New("配置项过多，无法完整记录变更，请分批保存")
)

func validateConfigKey(key string) error {
	if len(key) > 128 || !configKeyPattern.MatchString(key) {
		return errors.New("配置键应为小写标识，可用点分段，最长 128 个字符")
	}
	return nil
}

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
func (s *ConfigService) validateConfigValue(ctx context.Context, key, typ, value string, dictionaryID *uint) error {
	if len(value) > 4096 {
		return errors.New("配置值不能超过 4096 字节")
	}
	if typ != "select" && dictionaryID != nil {
		return errors.New("只有字典单选配置可以绑定字典")
	}
	if key == setting.OperationLogRetainDaysKey {
		_, err := setting.ParseOperationLogRetainDays(typ, value)
		return err
	}
	if key == setting.PasswordMinLengthKey {
		minimum, err := strconv.Atoi(value)
		if typ != "int" || err != nil || minimum < minPasswordFloor || minimum > maxPasswordBytes {
			return fmt.Errorf("密码最小长度须使用整数类型，值为 %d–%d", minPasswordFloor, maxPasswordBytes)
		}
	}
	switch typ {
	case "string", "text":
		return nil
	case "int":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return errors.New("值必须是整数")
		}
	case "float":
		if n, err := strconv.ParseFloat(value, 64); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return errors.New("值必须是数字")
		}
	case "bool":
		if value != "true" && value != "false" {
			return errors.New("值必须是 true 或 false")
		}
	case "json":
		if value != "" && !json.Valid([]byte(value)) {
			return errors.New("值必须是合法的 JSON")
		}
	case "select":
		if dictionaryID == nil || *dictionaryID == 0 {
			return errors.New("请选择数据字典")
		}
		ok, err := s.repo.HasEnabledChoice(ctx, *dictionaryID, value)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("请选择该字典中已启用的选项")
		}
	default:
		return fmt.Errorf("不支持的配置类型: %s", typ)
	}
	return nil
}

func (s *ConfigService) Dictionaries(ctx context.Context) ([]repository.ConfigDictionary, error) {
	return s.repo.Dictionaries(ctx)
}

func (s *ConfigService) List(ctx context.Context, group string) ([]model.SysConfig, error) {
	q := &sharedrepo.QueryOptions{Order: []string{"sort ASC", "id ASC"}}
	if group != "" {
		q.Where = map[string]interface{}{"group": group}
	}
	return s.repo.List(ctx, q)
}

type ConfigItem struct {
	ID       uint    `json:"id" binding:"gte=1"`
	Key      string  `json:"key" binding:"required"`
	Value    *string `json:"value" binding:"required"`
	Revision int64   `json:"revision" binding:"gte=1"`
}

// BatchUpdate writes many values in one transaction, then re-syncs the cache.
// Every key must exist, be editable and hold a value valid for its type.
func (s *ConfigService) BatchUpdate(ctx context.Context, items []ConfigItem) error {
	if len(items) == 0 {
		return nil
	}
	keys := make([]string, 0, len(items))
	for _, it := range items {
		if it.ID == 0 {
			return errors.New("配置 ID 须为正整数")
		}
		if it.Value == nil {
			return errors.New("请提交配置值，清空时传入空字符串")
		}
		if it.Revision < 1 {
			return errConfigRevision
		}
		if err := validateConfigKey(it.Key); err != nil {
			return err
		}
		keys = append(keys, it.Key)
	}
	if !audit.ConfigBatchFits(keys) {
		return ErrConfigBatchTooLarge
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
			// A deleted key can be reused by a different record at revision 1.
			if !ok || it.ID != c.ID || it.Revision != c.Revision {
				return repository.ErrConfigChanged
			}
			delete(byKey, it.Key)
			if err := s.checkConfigEdit(ctx, &c, *it.Value, c.DictionaryID, false); err != nil {
				return err
			}
			audit.Config(ctx, c.Key, c.Type, &c.Value, it.Value)
			if err := s.repo.UpdateAtRevision(ctx, &c, map[string]any{"value": *it.Value}); err != nil {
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
	Group        string `json:"group"`
	Key          string `json:"key" binding:"required"`
	Name         string `json:"name" binding:"required"`
	Value        string `json:"value"`
	Type         string `json:"type"`
	DictionaryID *uint  `json:"dictionary_id"`
	Enabled      *bool  `json:"enabled"`
	Remark       string `json:"remark"`
	Sort         int    `json:"sort"`
}

func (s *ConfigService) Create(ctx context.Context, req *CreateConfigRequest) error {
	if err := validateConfigKey(req.Key); err != nil {
		return err
	}
	if err := validateConfigMetadata(req.Name, req.Group, req.Remark); err != nil {
		return err
	}
	typ := req.Type
	if typ == "" {
		typ = "string"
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
		Type: typ, DictionaryID: req.DictionaryID, Enabled: req.Enabled == nil || *req.Enabled,
		Remark: req.Remark, Sort: req.Sort, Editable: true, Builtin: false,
	}
	if err := s.repo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.validateConfigValue(ctx, req.Key, typ, req.Value, req.DictionaryID); err != nil {
			return err
		}
		return s.repo.Create(ctx, c)
	}); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return errors.New("配置键已存在")
		}
		return err
	}
	audit.Config(ctx, c.Key, c.Type, nil, &c.Value)
	audit.Add(ctx, c.Key+" · 启用状态", nil, c.Enabled)
	return s.refreshAfterWrite(ctx, req.Key)
}

type UpdateConfigRequest struct {
	Group        string  `json:"group"`
	Name         string  `json:"name" binding:"required"`
	Value        string  `json:"value"`
	Type         string  `json:"type"`
	DictionaryID *uint   `json:"dictionary_id"`
	Enabled      *bool   `json:"enabled"`
	Key          *string `json:"key"`
	Revision     int64   `json:"revision" binding:"gte=1"`
	Remark       string  `json:"remark"`
	Sort         int     `json:"sort"`
}

// Update edits a config's metadata and value (the key is immutable), then
// refreshes the cache for that key.
func (s *ConfigService) Update(ctx context.Context, id uint, req *UpdateConfigRequest) error {
	if req.Revision < 1 {
		return errConfigRevision
	}
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "配置不存在")
	}
	if req.Revision != c.Revision {
		return repository.ErrConfigChanged
	}
	if err := validateConfigKey(c.Key); err != nil {
		return err
	}
	if err := validateConfigMetadata(req.Name, req.Group, req.Remark); err != nil {
		return err
	}
	if (req.Type != "" && req.Type != c.Type) || (req.Key != nil && *req.Key != c.Key) {
		return errors.New("配置键和值类型创建后不可修改")
	}
	dictionaryID := c.DictionaryID
	if req.DictionaryID != nil {
		dictionaryID = req.DictionaryID
	}
	disabling := req.Enabled != nil && !*req.Enabled
	if c.Builtin && ((c.Enabled && disabling) || !sameDictionary(dictionaryID, c.DictionaryID)) {
		return errors.New("内置配置不可停用或更换字典")
	}
	fields := map[string]any{"group": req.Group, "name": req.Name, "value": req.Value,
		"dictionary_id": dictionaryID, "remark": req.Remark, "sort": req.Sort}
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}
	if err := s.repo.Transaction(ctx, func(ctx context.Context) error {
		if err := s.checkConfigEdit(ctx, c, req.Value, dictionaryID, disabling); err != nil {
			return err
		}
		audit.Config(ctx, c.Key, c.Type, &c.Value, &req.Value)
		audit.Changed(ctx, c.Key+" · 启用状态", c.Enabled, req.Enabled)
		audit.Add(ctx, c.Key+" · 关联字典 ID", c.DictionaryID, dictionaryID)
		audit.Add(ctx, c.Key+" · 名称", c.Name, req.Name)
		audit.Add(ctx, c.Key+" · 分组", c.Group, req.Group)
		audit.Add(ctx, c.Key+" · 排序", c.Sort, req.Sort)
		audit.Add(ctx, c.Key+" · 备注", c.Remark, req.Remark)
		return s.repo.UpdateAtRevision(ctx, c, fields)
	}); err != nil {
		return err
	}
	return s.refreshAfterWrite(ctx, c.Key)
}

func sameDictionary(a, b *uint) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func (s *ConfigService) checkConfigEdit(ctx context.Context, c *model.SysConfig, value string, dictionaryID *uint, disabling bool) error {
	unchanged := value == c.Value && sameDictionary(c.DictionaryID, dictionaryID)
	if !c.Editable && !unchanged {
		return fmt.Errorf("配置不允许修改: %s", c.Key)
	}
	// Allow retiring an invalid retention rule or obsolete selection without
	// changing its immutable type or choosing a new value.
	if unchanged && disabling && (c.Key == setting.OperationLogRetainDaysKey ||
		(c.Type == "select" && dictionaryID != nil && *dictionaryID > 0)) {
		return nil
	}
	if err := s.validateConfigValue(ctx, c.Key, c.Type, value, dictionaryID); err != nil {
		return fmt.Errorf("%s: %w", c.Key, err)
	}
	return nil
}

func (s *ConfigService) Delete(ctx context.Context, id uint, revision int64) error {
	if revision < 1 {
		return errConfigRevision
	}
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return notFoundOr(err, "配置不存在")
	}
	if c.Builtin {
		return errors.New("内置配置不可删除")
	}
	if revision != c.Revision {
		return repository.ErrConfigChanged
	}
	if c.Enabled {
		return errors.New("请先停用配置再删除")
	}
	if err := s.repo.DeleteAtRevision(ctx, c); err != nil {
		return err
	}
	audit.Config(ctx, c.Key, c.Type, &c.Value, nil)
	return s.refreshAfterWrite(ctx, c.Key)
}

func (s *ConfigService) refreshAfterWrite(ctx context.Context, key string) error {
	if err := s.Refresh(context.WithoutCancel(ctx), key); err != nil {
		return fmt.Errorf("%w: %w", ErrConfigSyncPending, err)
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
