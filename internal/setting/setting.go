// Package setting reads runtime settings shared by Backplane services.
package setting

import (
	"context"
	"strconv"

	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

type Reader struct {
	db    *gorm.DB
	cache *Cache
}

func NewReader(db *gorm.DB, cache *Cache) *Reader {
	return &Reader{db: db, cache: cache}
}

// Get reads from Redis, then from active settings in the database. It returns
// an empty string when neither source can supply the setting.
func (r *Reader) Get(ctx context.Context, key string) string {
	if value, ok := r.cache.Get(key); ok {
		return value
	}
	var row model.SysConfig
	if err := r.db.WithContext(ctx).Select("value").Where(map[string]any{"key": key, "enabled": true}).Take(&row).Error; err != nil {
		return ""
	}
	// Only the migration and Admin publish cache entries. A slow reader must
	// not put a stale value back after Admin has changed or disabled it.
	return row.Value
}

func (r *Reader) GetInt(ctx context.Context, key string) int {
	n, _ := strconv.Atoi(r.Get(ctx, key))
	return n
}

func (r *Reader) GetInt64(ctx context.Context, key string) int64 {
	n, _ := strconv.ParseInt(r.Get(ctx, key), 10, 64)
	return n
}

func (r *Reader) GetBool(ctx context.Context, key string) bool {
	v := r.Get(ctx, key)
	return v == "true" || v == "1"
}

func (r *Reader) GetFloat(ctx context.Context, key string) float64 {
	f, _ := strconv.ParseFloat(r.Get(ctx, key), 64)
	return f
}
