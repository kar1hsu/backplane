package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/task"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		fmt.Fprintf(os.Stderr, "scheduler failed: %v\n", err)
		os.Exit(1)
	}
}

func run(cfgFile string) error {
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
	log, closeLog := logging.New(cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)
	// Probe before starting cron. Asynq owns the scheduler's runtime connection.
	redisClient, err := cache.Open(context.Background(), cfg.Redis)
	if err != nil {
		return err
	}
	_ = redisClient.Close()

	scheduler := NewScheduler(cfg.Redis.Addr(), cfg.Redis.Password, cfg.Redis.DB)
	// The scheduler is a singleton. Unique also protects the daily run if two
	// instances briefly overlap during deployment.
	if _, err := scheduler.Register(CronTask{
		Cron:     DailyAt(2, 0),
		TypeName: task.TypeCleanup,
		Queue:    "low",
		Unique:   23 * time.Hour,
	}); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := scheduler.Start(); err != nil {
		return err
	}
	log.Info("scheduler started")
	<-ctx.Done()
	scheduler.Stop()
	log.Info("scheduler stopped")
	return nil
}
