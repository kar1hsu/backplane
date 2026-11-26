package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kar1hsu/backplane/internal/app"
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
	v, err := app.ReadConfig(cfgFile, nil)
	if err != nil {
		return err
	}
	var cfg app.Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode scheduler config: %w", err)
	}
	if err := app.InitBase(cfg); err != nil {
		return err
	}
	defer app.Close()
	if err := app.InitRedis(); err != nil {
		return err
	}

	redis := cfg.Redis
	scheduler := NewScheduler(redis.Addr(), redis.Password, redis.DB)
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
	app.Log.Info("scheduler started")
	<-ctx.Done()
	scheduler.Stop()
	app.Log.Info("scheduler stopped")
	return nil
}
