package app

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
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
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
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

	redisClient, err := cache.Open(ctx, cfg.Redis)
	if err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	defer func() { _ = redisClient.Close() }()
	log.Info("redis connected")

	r, err := newRouter(ctx, cfg, db, redisClient, log)
	if err != nil {
		return err
	}
	return server.Serve(ctx, cfg.Port, r, log)
}

func newRouter(ctx context.Context, cfg Config, db *gorm.DB, redisClient *redis.Client, log *zap.SugaredLogger) (*gin.Engine, error) {
	location, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load task monitor timezone: %w", err)
	}
	readiness, err := server.NewReadiness(db, redisClient)
	if err != nil {
		return nil, fmt.Errorf("init readiness checks: %w", err)
	}
	enforcer, err := newEnforcer(db, cfg.Casbin.ModelPath)
	if err != nil {
		return nil, fmt.Errorf("init casbin: %w", err)
	}
	log.Info("casbin initialized")

	store := cache.NewRedisStore(redisClient, cfg.Redis.KeyPrefix)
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
		return nil, fmt.Errorf("initialize settings cache: %w", err)
	}

	audit := middleware.NewAuditLog(operationLogs, log)
	policies := service.NewPolicyService(roles, menus, enforcer, sessions)
	userService := service.NewUserService(users, roles, settings, sessions)
	menuService := service.NewMenuService(menus, roles, apis, users, policies)
	authService := service.NewAuthService(users, settings, sessions, tokens, log)
	tasks := service.NewTaskService(asynq.NewInspectorFromRedisClient(redisClient), task.NewMonitor(redisClient, cfg.Redis.KeyPrefix), location)

	return router.New(cfg.Server, cfg.CORSOrigins, log, func(ctx context.Context) string {
		return settings.Get(ctx, setting.SiteNameKey)
	}, router.Routes{
		Health:        handler.NewHealthHandler(readiness),
		Auth:          handler.NewAuthHandler(authService, userService, menuService, sessions, audit),
		Users:         handler.NewUserHandler(userService, log),
		Roles:         handler.NewRoleHandler(service.NewRoleService(roles, menus, policies), log),
		Menus:         handler.NewMenuHandler(menuService, log),
		APIs:          handler.NewAPIHandler(service.NewAPIService(apis, menus, policies), log),
		OperationLogs: handler.NewOperationLogHandler(service.NewOperationLogService(operationLogs, settings), log),
		Configs:       handler.NewConfigHandler(configs),
		Dictionaries:  handler.NewDictionaryHandler(service.NewDictionaryService(repository.NewDictionaryRepo(db), enforcer)),
		Tasks:         handler.NewTaskHandler(tasks, log),
		Dashboard:     handler.Dashboard(service.NewDashboardService(enforcer, operationLogs, tasks, readiness, log)),
		Authenticate:  middleware.AdminAuth(users, tokens, sessions),
		Audit:         audit.OperationLog(apis),
		Authorize:     middleware.CasbinRBAC(enforcer, log),
	})
}
