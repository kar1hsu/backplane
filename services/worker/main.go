package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/spf13/viper"
)

func main() {
	cfgFile := flag.String("config", "", "config file path")
	flag.Parse()
	if err := run(*cfgFile); err != nil {
		fmt.Fprintf(os.Stderr, "worker failed: %v\n", err)
		os.Exit(1)
	}
}

func run(cfgFile string) error {
	v, err := config.Read(cfgFile, func(v *viper.Viper) {
		v.SetDefault("task.concurrency", 10)
		v.SetDefault("task.queues", []string{"default"})
	})
	if err != nil {
		return err
	}
	var cfg struct {
		config.Config `mapstructure:",squash"`
		Task          struct {
			Concurrency int      `mapstructure:"concurrency"`
			Queues      []string `mapstructure:"queues"`
		} `mapstructure:"task"`
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode worker config: %w", err)
	}
	if err := cfg.Database.Validate(); err != nil {
		return err
	}
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		return err
	}
	log, closeLog := logging.New(cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)
	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = database.Close(db) }()
	log.Info("database connected")
	redisClient, err := cache.Open(context.Background(), cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() { _ = redisClient.Close() }()
	log.Info("redis connected")

	queues := make(map[string]int, len(cfg.Task.Queues))
	for i, name := range cfg.Task.Queues {
		queues[name] = len(cfg.Task.Queues) - i
	}
	settings := setting.NewReader(db, setting.NewCache(cache.NewRedisStore(redisClient, cfg.Redis.KeyPrefix)))
	worker := NewWorker(redisClient, cfg.Task.Concurrency, queues, func(taskType string, err error) {
		log.Errorw("task failed", "type", taskType, "err", err)
	})
	worker.Handle(task.TypeEmailSend, emailHandler(log))
	worker.Handle(task.TypeCleanup, cleanupHandler(log, settings, repository.NewOperationLogRepo(db)))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := worker.Start(); err != nil {
		return err
	}
	log.Info("worker started, waiting for tasks...")
	<-ctx.Done()
	worker.Stop()
	log.Info("worker stopped")
	return nil
}
