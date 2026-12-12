package setting

import (
	"context"

	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

// Redis stores all runtime settings under this hash in the configured namespace.
const configHashKey = "config"

type Cache struct {
	store cache.Store
}

func NewCache(store cache.Store) *Cache {
	return &Cache{store: store}
}

func (c *Cache) Get(key string) (string, bool) {
	value, err := c.store.HGet(configHashKey, key)
	return value, err == nil
}

// Snapshot reads all fields in one command, including obsolete keys and empty values.
func (c *Cache) Snapshot(ctx context.Context) (map[string]string, error) {
	return c.store.HGetAll(ctx, configHashKey)
}

func (c *Cache) Set(key, value string) error {
	return c.store.HSet(configHashKey, key, value)
}

func (c *Cache) Delete(key string) error {
	return c.store.HDel(configHashKey, key)
}

// RefreshAll warms the cache at Admin startup and on an explicit Admin refresh.
func (c *Cache) RefreshAll(ctx context.Context, db *gorm.DB) error {
	var rows []struct{ Key, Value string }
	if err := db.WithContext(ctx).Model(&model.SysConfig{}).Select("key", "value").Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return c.store.ReplaceHash(ctx, configHashKey, values)
}
