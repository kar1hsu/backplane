package migration

import (
	"context"
	"fmt"
	"os"

	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

// Run migrates the database and initializes built-in data.
func Run(cfgFile string) error {
	v, err := config.Read(cfgFile, func(v *viper.Viper) {
		v.SetDefault("seed.admin_password", "")
	})
	if err != nil {
		return err
	}
	var cfg config.Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("decode migration config: %w", err)
	}
	adminPassword := v.GetString("seed.admin_password")
	if adminPassword != "" && len(adminPassword) < 8 {
		return fmt.Errorf("seed.admin_password must be at least 8 characters")
	}
	if err := cfg.Database.Validate(); err != nil {
		return err
	}
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		return err
	}
	log, closeLog := logging.New("migrate", cfg.Log)
	defer closeLog()
	log.Infof("timezone set to %s", cfg.Timezone)
	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		return fmt.Errorf("init database: %w", err)
	}
	defer func() { _ = database.Close(db) }()
	log.Info("database connected")
	ctx := context.Background()
	redisClient, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() { _ = redisClient.Close() }()
	log.Info("redis connected")
	settingsCache := setting.NewCache(cache.NewRedisStore(redisClient, cfg.Redis.KeyPrefix))

	if err := withMigrationLock(db, func(db *gorm.DB) error {
		if err := applySQLMigrations(db, "schema"); err != nil {
			return fmt.Errorf("migrate database schema: %w", err)
		}
		if err := seedData(db, log, os.Stdout, adminPassword); err != nil {
			return fmt.Errorf("seed admin and RBAC data: %w", err)
		}
		if err := applySQLMigrations(db, "data"); err != nil {
			return fmt.Errorf("migrate built-in data: %w", err)
		}
		return settingsCache.RefreshAll(ctx, db)
	}); err != nil {
		return err
	}
	log.Info("migration completed")
	return nil
}
