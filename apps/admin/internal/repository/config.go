package repository

import (
	"context"
	"errors"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ConfigRepo struct {
	sharedrepo.BaseRepo[model.SysConfig]
}

func NewConfigRepo(db *gorm.DB) *ConfigRepo {
	return &ConfigRepo{BaseRepo: sharedrepo.NewBase[model.SysConfig](db)}
}

// GetByKey fetches a config by its unique key (returns gorm.ErrRecordNotFound
// when absent, so callers can errors.Is it).
func (d *ConfigRepo) GetByKey(ctx context.Context, key string) (*model.SysConfig, error) {
	return d.GetOne(ctx, &sharedrepo.QueryOptions{Where: map[string]interface{}{"key": key}})
}

var ErrConfigChanged = errors.New("配置已被其他操作修改，请重新加载")

func (d *ConfigRepo) CreateConfig(ctx context.Context, cfg *model.SysConfig) error {
	if cfg.Enabled {
		return d.Create(ctx, cfg)
	}
	// The legacy-compatible database default is true. GORM uses that default
	// when inserting a false bool, so publish a disabled record atomically.
	return d.Transaction(ctx, func(ctx context.Context) error {
		if err := d.Create(ctx, cfg); err != nil {
			return err
		}
		return d.DB(ctx).Model(cfg).UpdateColumn("enabled", false).Error
	})
}

func (d *ConfigRepo) UpdateAtRevision(ctx context.Context, cfg *model.SysConfig, fields map[string]any) error {
	fields["revision"] = gorm.Expr("revision + 1")
	res := d.DB(ctx).Model(cfg).Where("revision = ?", cfg.Revision).Updates(fields)
	return configWriteResult(res)
}

func (d *ConfigRepo) DeleteAtRevision(ctx context.Context, cfg *model.SysConfig) error {
	// A hard delete releases the unique key for reuse.
	res := d.DB(ctx).Unscoped().Where("revision = ? AND enabled = ?", cfg.Revision, false).Delete(cfg)
	return configWriteResult(res)
}

func configWriteResult(res *gorm.DB) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConfigChanged
	}
	return nil
}

// ListByKeys returns the configs with the given keys.
func (d *ConfigRepo) ListByKeys(ctx context.Context, keys []string) ([]model.SysConfig, error) {
	return d.List(ctx, &sharedrepo.QueryOptions{Where: map[string]interface{}{"key": keys}})
}

type ConfigDictionary struct {
	ID    uint           `json:"id"`
	Code  string         `json:"code"`
	Name  string         `json:"name"`
	Items []ConfigOption `json:"items" gorm:"foreignKey:DictionaryID"`
}

type ConfigOption struct {
	DictionaryID uint   `json:"-"`
	Value        string `json:"value"`
	Label        string `json:"label"`
}

func (ConfigOption) TableName() string { return "sys_dictionary_item" }

func (d *ConfigRepo) Dictionaries(ctx context.Context) ([]ConfigDictionary, error) {
	rows := []ConfigDictionary{}
	err := d.DB(ctx).Table("sys_dictionary").Select("id", "code", "name").Where("enabled = ?", true).
		Order("name, id").Preload("Items", func(q *gorm.DB) *gorm.DB {
		return q.Select("dictionary_id", "value", "label").Where("enabled = ?", true).Order("sort, value")
	}).Find(&rows).Error
	return rows, err
}

// Hold the dictionary and item locks through the config write so disabling or
// replacing the choices cannot race a successful validation.
func (d *ConfigRepo) HasEnabledChoice(ctx context.Context, id uint, value string) (bool, error) {
	var item struct{ ID uint }
	result := d.DB(ctx).Table("sys_dictionary AS d").Select("d.id").
		Joins("JOIN sys_dictionary_item AS i ON i.dictionary_id = d.id").
		Where("d.id = ? AND d.enabled = ? AND i.enabled = ? AND i.value = ?", id, true, true, value).
		Clauses(clause.Locking{Strength: "SHARE"}).Limit(1).Find(&item)
	return result.RowsAffected == 1, result.Error
}
