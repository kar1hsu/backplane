package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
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
	var postgresPool *sql.DB
	switch cfg.Driver {
	case "postgres":
		connection, err := pgx.ParseConfig(cfg.DSN(timezone))
		if err != nil {
			return nil, fmt.Errorf("parse postgres connection: %w", err)
		}
		location, err := time.LoadLocation(timezone)
		if err != nil {
			return nil, fmt.Errorf("load database timezone: %w", err)
		}
		// Supply the parsed connection directly: GORM's DSN parser overwrites
		// URL-encoded TimeZone values with their raw text. Preserve its timestamp
		// decoding behavior while letting pgx decode all connection fields.
		postgresPool = stdlib.OpenDB(*connection, stdlib.OptionAfterConnect(func(_ context.Context, conn *pgx.Conn) error {
			conn.TypeMap().RegisterType(&pgtype.Type{
				Name: "timestamp", OID: pgtype.TimestampOID,
				Codec: &pgtype.TimestampCodec{ScanLocation: location},
			})
			return nil
		}))
		dialector = postgres.New(postgres.Config{Conn: postgresPool})
	case "mysql":
		dialector = mysql.Open(cfg.DSN(timezone))
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}

	db, err := gorm.Open(dialector, gormConfig)
	if err != nil {
		if postgresPool != nil {
			_ = postgresPool.Close()
		} else if db != nil && db.ConnPool != nil {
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
