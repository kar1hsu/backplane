package server

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/config"
	"go.uber.org/zap"
)

type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}

func NewRouter(cfg config.ServerConfig, log *zap.SugaredLogger, modules ...Module) (*gin.Engine, error) {
	gin.SetMode(cfg.Mode)

	r := gin.New()
	// gin trusts X-Forwarded-For from every source by default, which lets any
	// client spoof c.ClientIP() (used by the login limiter and audit logs).
	// Only honor forwarding headers from the configured proxies.
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("set trusted proxies: %w", err)
	}
	r.Use(gin.Recovery())
	r.Use(corsMiddleware(cfg.AllowOrigins))
	r.Use(requestLogger(log))

	for _, m := range modules {
		group := r.Group("/" + m.Name())
		m.RegisterRoutes(group)
		log.Infof("module [%s] registered at /%s", m.Name(), m.Name())
	}
	return r, nil
}
