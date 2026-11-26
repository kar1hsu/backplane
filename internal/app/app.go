package app

import "fmt"

type Service string

const (
	ServiceAPI       Service = "api"
	ServiceAdmin     Service = "admin"
	ServiceWorker    Service = "worker"
	ServiceScheduler Service = "scheduler"
	ServiceMigrate   Service = "migrate"
)

func Init(cfgFile string, service Service) (err error) {
	if err := InitConfig(cfgFile, service); err != nil {
		return fmt.Errorf("init config: %w", err)
	}

	if err := InitTimezone(); err != nil {
		return fmt.Errorf("init timezone: %w", err)
	}

	InitLogger()
	defer func() {
		if err != nil {
			Close()
		}
	}()
	Log.Info("config loaded successfully")
	Log.Infof("timezone set to %s", Cfg.Timezone)

	if service != ServiceScheduler {
		if err := InitDatabase(); err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		Log.Info("database connected")
	}

	if err := InitRedis(); err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	Log.Info("redis connected")

	switch service {
	case ServiceAPI:
		if err := InitStorage(); err != nil {
			return fmt.Errorf("init storage: %w", err)
		}
		Log.Infof("storage initialized at %s", Cfg.Storage.Directory)
	case ServiceAdmin:
		if err := InitCasbin(); err != nil {
			return fmt.Errorf("init casbin: %w", err)
		}
		Log.Info("casbin initialized")
	}

	if service != ServiceMigrate {
		InitTask(service)
	}

	return nil
}

// Close releases all global resources in reverse order of initialization.
// Safe to call on partially-initialized state (each handle is nil-checked).
func Close() {
	if TaskMgr != nil {
		TaskMgr.Close()
	}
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
