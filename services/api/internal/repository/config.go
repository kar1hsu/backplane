package repository

import (
	"context"

	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

type ConfigRepo struct {
	db *gorm.DB
}

func NewConfigRepo(db *gorm.DB) *ConfigRepo {
	return &ConfigRepo{db: db}
}

// ListPublic returns the settings available to unauthenticated API callers.
func (r *ConfigRepo) ListPublic(ctx context.Context) (map[string]string, error) {
	var configs []model.SysConfig
	if err := r.db.WithContext(ctx).
		Select("key", "value").
		Where("is_public = ?", true).
		Order("sort ASC, id ASC").
		Find(&configs).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(configs))
	for _, cfg := range configs {
		values[cfg.Key] = cfg.Value
	}
	return values, nil
}
