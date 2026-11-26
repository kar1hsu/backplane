package router

import (
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/services/api/internal/handler"
	"github.com/kar1hsu/backplane/services/api/internal/middleware"
	"github.com/kar1hsu/backplane/services/api/internal/response"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
)

type module struct {
	uploader     *storage.Local
	maxFileBytes int64
}

func New(uploader *storage.Local, maxFileBytes int64, modules ...server.Module) *gin.Engine {
	apiModule := &module{uploader: uploader, maxFileBytes: maxFileBytes}
	r := server.NewRouter(append([]server.Module{apiModule}, modules...)...)
	r.NoRoute(response.NotFound)
	return r
}

func (m *module) Name() string {
	return "api"
}

func (m *module) RegisterRoutes(rg *gin.RouterGroup) {
	healthHandler := handler.NewHealthHandler()
	configHandler := handler.NewConfigHandler()
	uploadHandler := handler.NewUploadHandler(m.uploader)

	rg.GET("/health", healthHandler.Health)
	rg.GET("/configs/public", configHandler.Public)
	// Demo endpoint, intentionally unauthenticated (see README). Apply the
	// business API's authentication before exposing it in a real deployment.
	rg.POST("/upload", middleware.UploadBodyLimit(m.maxFileBytes), uploadHandler.Upload)
}
