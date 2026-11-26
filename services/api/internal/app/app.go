package app

import (
	"context"
	"fmt"

	"github.com/kar1hsu/backplane/internal/cache"
	commonconfig "github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/services/api/internal/config"
	"github.com/kar1hsu/backplane/services/api/internal/repository"
	"github.com/kar1hsu/backplane/services/api/internal/router"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
)

func Run(ctx context.Context, cfgFile string, modules ...server.Module) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}
	if err := commonconfig.SetTimezone(cfg.Timezone); err != nil {
		return err
	}

	log, closeLog := logging.New("api", cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)

	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = database.Close(db) }()
	log.Info("database connected")

	redis, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() { _ = redis.Close() }()
	log.Info("redis connected")

	uploadConfig := cfg.Storage.LocalConfig()
	uploader, err := storage.NewLocal(uploadConfig)
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}
	log.Infof("storage initialized at %s", uploadConfig.Directory)

	settings := setting.NewReader(db, setting.NewCache(cache.NewRedisStore(redis, cfg.Redis.KeyPrefix)))
	engine, err := router.New(cfg.Server, cfg.CORSOrigins, router.Dependencies{
		Log:          log,
		Configs:      repository.NewConfigRepo(db),
		Settings:     settings,
		Uploader:     uploader,
		MaxFileBytes: uploadConfig.MaxBytes,
	}, modules...)
	if err != nil {
		return fmt.Errorf("init API router: %w", err)
	}
	return server.Serve(ctx, cfg.Port, engine, log)
}
