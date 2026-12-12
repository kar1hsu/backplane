package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisStore implements Store using go-redis.
// All keys are automatically prefixed with the configured prefix.
type RedisStore struct {
	client *redis.Client
	prefix string
}

func NewRedisStore(client *redis.Client, prefix string) *RedisStore {
	return &RedisStore{client: client, prefix: prefix}
}

func (s *RedisStore) ctx() context.Context {
	return context.Background()
}

func (s *RedisStore) key(k string) string {
	return s.prefix + k
}

// ── String ──

func (s *RedisStore) Get(key string) (string, error) {
	return s.client.Get(s.ctx(), s.key(key)).Result()
}

func (s *RedisStore) Set(key string, value string, expiration time.Duration) error {
	return s.client.Set(s.ctx(), s.key(key), value, expiration).Err()
}

func (s *RedisStore) Del(key string) error {
	return s.client.Del(s.ctx(), s.key(key)).Err()
}

func (s *RedisStore) Exists(key string) (bool, error) {
	n, err := s.client.Exists(s.ctx(), s.key(key)).Result()
	return n > 0, err
}

func (s *RedisStore) Incr(key string) (int64, error) {
	return s.client.Incr(s.ctx(), s.key(key)).Result()
}

func (s *RedisStore) Decr(key string) (int64, error) {
	return s.client.Decr(s.ctx(), s.key(key)).Result()
}

func (s *RedisStore) Expire(key string, expiration time.Duration) error {
	return s.client.Expire(s.ctx(), s.key(key), expiration).Err()
}

func (s *RedisStore) TTL(key string) (time.Duration, error) {
	return s.client.TTL(s.ctx(), s.key(key)).Result()
}

func (s *RedisStore) Scan(pattern string) ([]string, error) {
	ctx := s.ctx()
	var keys []string
	prefixLen := len(s.prefix)
	iter := s.client.Scan(ctx, 0, s.key(pattern), 100).Iterator()
	for iter.Next(ctx) {
		raw := iter.Val()
		if len(raw) > prefixLen {
			raw = raw[prefixLen:]
		}
		keys = append(keys, raw)
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}

// ── Hash ──

func (s *RedisStore) HGet(key, field string) (string, error) {
	return s.client.HGet(s.ctx(), s.key(key), field).Result()
}

func (s *RedisStore) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	return s.client.HGetAll(ctx, s.key(key)).Result()
}

func (s *RedisStore) HSet(key string, values ...interface{}) error {
	return s.client.HSet(s.ctx(), s.key(key), values...).Err()
}

// ReplaceHash installs a complete snapshot, including field removals, in a
// single Redis transaction so readers never see a partially rebuilt hash.
func (s *RedisStore) ReplaceHash(ctx context.Context, key string, fields map[string]string) error {
	key = s.key(key)
	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, key)
		if len(fields) > 0 {
			pipe.HSet(ctx, key, fields)
		}
		return nil
	})
	return err
}

func (s *RedisStore) HDel(key string, fields ...string) error {
	return s.client.HDel(s.ctx(), s.key(key), fields...).Err()
}
