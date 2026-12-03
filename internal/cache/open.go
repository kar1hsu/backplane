package cache

import (
	"context"
	"fmt"

	"github.com/kar1hsu/backplane/internal/config"
	"github.com/redis/go-redis/v9"
)

// Open returns a connected client owned by the calling service.
func Open(ctx context.Context, cfg config.RedisConfig) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:                  cfg.Addr(),
		Password:              cfg.Password,
		DB:                    cfg.DB,
		ContextTimeoutEnabled: true,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect redis failed: %w", err)
	}

	return client, nil
}
