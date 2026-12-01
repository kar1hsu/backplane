package app

import (
	"context"
	"fmt"

	admincache "github.com/kar1hsu/backplane/apps/admin/internal/cache"
	"github.com/kar1hsu/backplane/apps/admin/internal/handler"
	"github.com/kar1hsu/backplane/apps/admin/internal/jwt"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/router"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/logging"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/internal/task"
)

func Run(ctx context.Context, configFile string) error {
	cfg, err := LoadConfig(configFile)
	if err != nil {
		return err
	}
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		return err
	}
	log, closeLog := logging.New("admin", cfg.Log)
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

	enforcer, err := newEnforcer(db, cfg.Casbin.ModelPath)
	if err != nil {
		return fmt.Errorf("init casbin: %w", err)
	}
	log.Info("casbin initialized")

	tasks := task.NewClient(redis)

	store := cache.NewRedisStore(redis, cfg.Redis.KeyPrefix)
	settingCache := setting.NewCache(store)
	settings := setting.NewReader(db, settingCache)
	sessions := admincache.New(store)
	tokens := jwt.New(cfg.JWT)

	users := repository.NewUserRepo(db)
	roles := repository.NewRoleRepo(db)
	menus := repository.NewMenuRepo(db)
	apis := repository.NewApiRepo(db)
	operationLogs := sharedrepo.NewOperationLogRepo(db)
	configs := service.NewConfigService(repository.NewConfigRepo(db), settingCache)
	if err := configs.Refresh(ctx, ""); err != nil {
		return fmt.Errorf("initialize settings cache: %w", err)
	}

	audit := middleware.NewAuditLog(operationLogs, log)
	policies := service.NewPolicyService(roles, menus, enforcer, sessions)
	userService := service.NewUserService(users, roles, settings, sessions)
	menuService := service.NewMenuService(menus, roles, apis, users, policies)
	authService := service.NewAuthService(users, settings, sessions, tokens, log)

	r, err := router.New(cfg.Server, cfg.CORSOrigins, log, func(ctx context.Context) string {
		return settings.Get(ctx, setting.SiteNameKey)
	}, router.Routes{
		Auth:          handler.NewAuthHandler(authService, userService, menuService, sessions, audit),
		Users:         handler.NewUserHandler(userService, log, tasks),
		Roles:         handler.NewRoleHandler(service.NewRoleService(roles, menus, policies), log),
		Menus:         handler.NewMenuHandler(menuService, log),
		APIs:          handler.NewAPIHandler(service.NewAPIService(apis, menus, policies), log),
		OperationLogs: handler.NewOperationLogHandler(service.NewOperationLogService(operationLogs), log),
		Configs:       handler.NewConfigHandler(configs),
		Dictionaries:  handler.NewDictionaryHandler(service.NewDictionaryService(repository.NewDictionaryRepo(db))),
		Authenticate:  middleware.AdminAuth(users, tokens, sessions),
		Audit:         audit.OperationLog(apis),
		Authorize:     middleware.CasbinRBAC(enforcer, log),
	})
	if err != nil {
		return err
	}
	return server.Serve(ctx, cfg.Port, r, log)
}
