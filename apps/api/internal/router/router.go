package router

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/api/internal/handler"
	"github.com/kar1hsu/backplane/apps/api/internal/middleware"
	"github.com/kar1hsu/backplane/apps/api/internal/response"
	"github.com/kar1hsu/backplane/apps/api/internal/storage"
	"github.com/kar1hsu/backplane/internal/config"
	sharedmiddleware "github.com/kar1hsu/backplane/internal/middleware"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
)

type Dependencies struct {
	Readiness     *server.Readiness
	Log           *zap.SugaredLogger
	Settings      *setting.Reader
	UploadEnabled bool
	Uploader      *storage.Local
	MaxFileBytes  int64
}

type module struct {
	deps Dependencies
}

func New(cfg config.ServerConfig, corsOrigins []string, deps Dependencies, modules ...server.Module) (*gin.Engine, error) {
	cors, err := middleware.CORS(corsOrigins)
	if err != nil {
		return nil, err
	}
	apiModule := &module{deps: deps}
	r, err := server.NewRouter(cfg, deps.Log, append([]server.Module{apiModule}, modules...),
		sharedmiddleware.RequestLogger(deps.Log), sharedmiddleware.Recovery(deps.Log), cors)
	if err != nil {
		return nil, err
	}
	r.NoRoute(response.NotFound)
	return r, nil
}

func (m *module) Name() string {
	return "api"
}

func (m *module) RegisterRoutes(rg *gin.RouterGroup) {
	healthHandler := handler.NewHealthHandler(m.deps.Readiness)
	rg.GET("/health", healthHandler.Health)
	rg.GET("/ready", healthHandler.Ready)
	if !m.deps.UploadEnabled {
		return
	}

	resourceDomain := func(ctx context.Context) string {
		return m.deps.Settings.Get(ctx, setting.ResourceDomainKey)
	}
	uploadHandler := handler.NewUploadHandler(m.deps.Uploader, resourceDomain, m.deps.Log)
	// Demo endpoint, intentionally unauthenticated (see README). Apply the
	// business API's authentication before exposing it in a real deployment.
	rg.POST("/upload", middleware.UploadBodyLimit(m.deps.MaxFileBytes), uploadHandler.Upload)
}
