package app

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/apps/scheduler/internal/handler"
	"github.com/kar1hsu/backplane/apps/scheduler/internal/schedule"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/task"
)

func Run(ctx context.Context, cfgFile string) error {
	v, err := config.Read(cfgFile, nil)
	if err != nil {
		return err
	}
	var cfg config.Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode scheduler config: %w", err)
	}
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		return err
	}
	log, closeLog := logging.New("scheduler", cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)

	redisClient, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer func() { _ = redisClient.Close() }()
	scheduler, err := schedule.New(asynq.NewClientFromRedisClient(redisClient), time.Local, log, cfg.Redis.KeyPrefix, handler.OperationLogCleanup())
	if err != nil {
		return err
	}
	log.Info("scheduler started")
	err = scheduler.Run(ctx, task.NewMonitor(redisClient, cfg.Redis.KeyPrefix))
	log.Info("scheduler stopped")
	return err
}
