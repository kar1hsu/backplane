package app

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/backplane/apps/worker/internal/handler"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/internal/task"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

const defaultConcurrency = 10

var defaultQueues = []string{"critical", "default", "low"}

type workerConfig struct {
	config.Config `mapstructure:",squash"`
	Task          struct {
		Concurrency int      `mapstructure:"concurrency"`
		Queues      []string `mapstructure:"queues"`
	} `mapstructure:"task"`
}

func readConfig(cfgFile string) (workerConfig, error) {
	var cfg workerConfig
	v, err := config.Read(cfgFile, func(v *viper.Viper) {
		v.SetDefault("task.concurrency", defaultConcurrency)
		v.SetDefault("task.queues", defaultQueues)
	})
	if err != nil {
		return cfg, err
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, fmt.Errorf("decode worker config: %w", err)
	}
	return cfg, nil
}

func Run(ctx context.Context, cfgFile string) error {
	cfg, err := readConfig(cfgFile)
	if err != nil {
		return err
	}
	if err := cfg.Database.Validate(); err != nil {
		return err
	}
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		return err
	}
	log, closeLog := logging.New("worker", cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)

	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = database.Close(db) }()
	log.Info("database connected")

	redisClient, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() { _ = redisClient.Close() }()
	log.Info("redis connected")

	settings := setting.NewReader(db, setting.NewCache(cache.NewRedisStore(redisClient, cfg.Redis.KeyPrefix)))
	mux := asynq.NewServeMux()
	observe, flush := handler.Observe(log, task.NewMonitor(redisClient, cfg.Redis.KeyPrefix))
	defer flush()
	mux.Use(observe)
	mux.HandleFunc(task.TypeCleanup, handler.Cleanup(log, settings, repository.NewOperationLogRepo(db)))

	server := asynq.NewServerFromRedisClient(redisClient, serverConfig(cfg.Task.Concurrency, cfg.Task.Queues, cfg.Redis.KeyPrefix, log))
	if err := server.Start(mux); err != nil {
		return err
	}
	log.Info("worker started, waiting for tasks...")
	<-ctx.Done()
	server.Stop()
	server.Shutdown()
	log.Info("worker stopped")
	return nil
}

func serverConfig(concurrency int, queueNames []string, keyPrefix string, log *zap.SugaredLogger) asynq.Config {
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	if len(queueNames) == 0 {
		queueNames = defaultQueues
	}
	names := task.NewQueueNames(keyPrefix)
	queues := make(map[string]int, len(queueNames))
	for i, name := range queueNames {
		queues[names.Physical(name)] = len(queueNames) - i
	}
	return asynq.Config{
		Concurrency: concurrency,
		Queues:      queues,
		Logger:      log.Named("asynq"),
		LogLevel:    asynq.DebugLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, task *asynq.Task, err error) {
			log.Errorw("task failed", "type", task.Type(), "err", err)
		}),
	}
}
