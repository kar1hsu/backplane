package repository

import (
	"context"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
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

// UpdateValue updates just the value column for key. "key" is a reserved word,
// so the condition is a map that GORM quotes per dialect. Returns
// gorm.ErrRecordNotFound when no row has that key.
func (d *ConfigRepo) UpdateValue(ctx context.Context, key, value string) error {
	res := d.DB(ctx).Model(&model.SysConfig{}).
		Where(map[string]interface{}{"key": key}).Update("value", value)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ListByKeys returns the configs with the given keys.
func (d *ConfigRepo) ListByKeys(ctx context.Context, keys []string) ([]model.SysConfig, error) {
	return d.List(ctx, &sharedrepo.QueryOptions{Where: map[string]interface{}{"key": keys}})
}
