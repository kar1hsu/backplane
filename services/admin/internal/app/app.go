package app

import (
	"fmt"

	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/task"
)

var (
	JWT        JWTConfig
	TaskClient *task.Client
)

func Init(cfg Config) error {
	if err := app.Init(cfg.Config); err != nil {
		return err
	}
	if err := initCasbin(cfg.Casbin.ModelPath); err != nil {
		app.Close()
		return fmt.Errorf("init casbin: %w", err)
	}
	app.Log.Info("casbin initialized")
	JWT = cfg.JWT
	redis := cfg.Redis
	TaskClient = task.NewClient(redis.Addr(), redis.Password, redis.DB)
	return nil
}

func Close() {
	if TaskClient != nil {
		_ = TaskClient.Close()
	}
	app.Close()
}
