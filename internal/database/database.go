package database

import (
	"fmt"
	"time"

	"github.com/kar1hsu/backplane/internal/config"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open creates a pool owned by the calling service.
func Open(cfg config.DatabaseConfig, timezone, mode string, log *zap.SugaredLogger) (*gorm.DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	gormLogLevel := logger.Info
	switch cfg.LogLevel {
	case "silent":
		gormLogLevel = logger.Silent
	case "error":
		gormLogLevel = logger.Error
	case "warn":
		gormLogLevel = logger.Warn
	}

	gormConfig := &gorm.Config{
		// Bound values are only logged in debug mode (local development).
		Logger: newGormLogger(log, gormLogLevel, mode != "debug"),
		// 把驱动层错误翻译成 gorm 哨兵错误，便于 errors.Is(err, gorm.ErrDuplicatedKey) 等判断
		TranslateError: true,
	}

	var dialector gorm.Dialector
	switch cfg.Driver {
	case "postgres":
		dialector = postgres.Open(cfg.DSN(timezone))
	case "mysql":
		dialector = mysql.Open(cfg.DSN(timezone))
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}

	db, err := gorm.Open(dialector, gormConfig)
	if err != nil {
		if db != nil && db.ConnPool != nil {
			_ = Close(db)
		}
		return nil, fmt.Errorf("connect database failed: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB failed: %w", err)
	}

	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Hour)

	return db, nil
}

func Close(db *gorm.DB) error {
	pool, err := db.DB()
	if err != nil {
		return err
	}
	return pool.Close()
}
