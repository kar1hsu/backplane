package migration

import (
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

func readConfig(cfgFile string) (config.Config, string, error) {
	var cfg config.Config
	v, err := config.Read(cfgFile, func(v *viper.Viper) {
		v.SetDefault("seed.admin_password", "")
	})
	if err != nil {
		return cfg, "", err
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, "", fmt.Errorf("decode migration config: %w", err)
	}
	return cfg, v.GetString("seed.admin_password"), nil
}

// Run migrates the database and initializes built-in data.
func Run(cfgFile string) error {
	cfg, adminPassword, err := readConfig(cfgFile)
	if err != nil {
		return err
	}
	if adminPassword != "" && (utf8.RuneCountInString(adminPassword) < 8 || len(adminPassword) > 72) {
		return fmt.Errorf("seed.admin_password must be at least 8 characters and at most 72 bytes")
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
	if err := withMigrationLock(db, func(db *gorm.DB) error {
		if err := applySQLMigrations(db); err != nil {
			return fmt.Errorf("migrate database schema: %w", err)
		}
		if err := seedData(db, log, os.Stdout, adminPassword); err != nil {
			return fmt.Errorf("seed initial data: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	log.Info("migration completed")
	return nil
}
