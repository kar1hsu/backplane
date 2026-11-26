package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/kar1hsu/backplane/internal/app"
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
	v, err := app.ReadConfig(cfgFile, func(v *viper.Viper) {
		v.SetDefault("task.concurrency", 10)
		v.SetDefault("task.queues", []string{"default"})
	})
	if err != nil {
		return err
	}
	var cfg struct {
		app.Config `mapstructure:",squash"`
		Task       struct {
			Concurrency int      `mapstructure:"concurrency"`
			Queues      []string `mapstructure:"queues"`
		} `mapstructure:"task"`
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode worker config: %w", err)
	}
	if err := app.Init(cfg.Config); err != nil {
		return err
	}
	defer app.Close()

	queues := make(map[string]int, len(cfg.Task.Queues))
	for i, name := range cfg.Task.Queues {
		queues[name] = len(cfg.Task.Queues) - i
	}
	redis := cfg.Redis
	worker := NewWorker(redis.Addr(), redis.Password, redis.DB, cfg.Task.Concurrency, queues, func(taskType string, err error) {
		app.Log.Errorw("task failed", "type", taskType, "err", err)
	})
	worker.Handle(task.TypeEmailSend, HandleEmailSend)
	worker.Handle(task.TypeCleanup, HandleCleanup)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := worker.Start(); err != nil {
		return err
	}
	app.Log.Info("worker started, waiting for tasks...")
	<-ctx.Done()
	worker.Stop()
	app.Log.Info("worker stopped")
	return nil
}
