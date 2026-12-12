package cache

import (
	"context"
	"time"
)

// Store defines a generic cache interface.
// Business code depends on this interface, not on go-redis directly.
type Store interface {
	// ── String ──
	Get(key string) (string, error)
	Set(key string, value string, expiration time.Duration) error
	Del(key string) error
	Exists(key string) (bool, error)
	Incr(key string) (int64, error)
	Decr(key string) (int64, error)
	Expire(key string, expiration time.Duration) error
	TTL(key string) (time.Duration, error)
	Scan(pattern string) ([]string, error)

	// ── Hash ──
	HGet(key, field string) (string, error)
	HGetAll(ctx context.Context, key string) (map[string]string, error)
	HSet(key string, values ...interface{}) error
	ReplaceHash(ctx context.Context, key string, fields map[string]string) error
	HDel(key string, fields ...string) error
}
