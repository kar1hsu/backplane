package app

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/services/scheduler/internal/handler"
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

	// Probe before starting cron. Asynq owns the scheduler's runtime connection.
	redisClient, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	_ = redisClient.Close()

	// Run a single scheduler instance because Asynq does not elect a leader.
	scheduler := asynq.NewScheduler(asynq.RedisClientOpt{
		Addr:     cfg.Redis.Addr(),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	}, &asynq.SchedulerOpts{
		Location: time.Local,
		Logger:   log.Named("asynq"),
		LogLevel: asynq.DebugLevel,
	})
	if err := handler.RegisterOperationLogCleanup(scheduler); err != nil {
		return err
	}
	if err := scheduler.Start(); err != nil {
		return err
	}
	log.Info("scheduler started")
	<-ctx.Done()
	scheduler.Shutdown()
	log.Info("scheduler stopped")
	return nil
}
