package server

import (
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
)

type Module interface {
	Name() string
	RegisterRoutes(rg *gin.RouterGroup)
}

func NewRouter(modules ...Module) *gin.Engine {
	gin.SetMode(app.Cfg.Server.Mode)

	r := gin.New()
	// gin trusts X-Forwarded-For from every source by default, which lets any
	// client spoof c.ClientIP() (used by the login limiter and audit logs).
	// Only honor forwarding headers from the configured proxies.
	if err := r.SetTrustedProxies(app.Cfg.Server.TrustedProxies); err != nil {
		app.Log.Fatalf("set trusted proxies: %v", err)
	}
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())
	r.Use(requestLogger())

	for _, m := range modules {
		group := r.Group("/" + m.Name())
		m.RegisterRoutes(group)
		app.Log.Infof("module [%s] registered at /%s", m.Name(), m.Name())
	}
	return r
}
