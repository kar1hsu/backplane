// Package app initializes the configuration, logging and connections used by
// Backplane processes. Each service configures its own runtime dependencies.
package app

import "fmt"

// InitBase starts logging in the configured time zone.
func InitBase(cfg Config) error {
	Cfg = cfg
	if err := InitTimezone(); err != nil {
		return err
	}
	InitLogger()
	Log.Infof("timezone set to %s", Cfg.Timezone)
	return nil
}

// Init connects to the database and Redis. A failed startup releases any
// connections opened before the error.
func Init(cfg Config) error {
	if err := cfg.Database.Validate(); err != nil {
		return err
	}
	if err := InitBase(cfg); err != nil {
		return err
	}
	if err := InitDatabase(); err != nil {
		Close()
		return fmt.Errorf("init database: %w", err)
	}
	Log.Info("database connected")
	if err := InitRedis(); err != nil {
		Close()
		return fmt.Errorf("init redis: %w", err)
	}
	Log.Info("redis connected")
	return nil
}

func Close() {
	if Redis != nil {
		_ = Redis.Close()
	}
	if DB != nil {
		if sqlDB, err := DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	if Log != nil {
		_ = Log.Sync()
	}
}
