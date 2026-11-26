package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/middleware"
	"github.com/kar1hsu/backplane/internal/pkg/response"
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
	r.Use(middleware.Cors())
	r.Use(middleware.Logger())

	for _, m := range modules {
		group := r.Group("/" + m.Name())
		m.RegisterRoutes(group)
		app.Log.Infof("module [%s] registered at /%s", m.Name(), m.Name())
	}
	r.NoRoute(notFound)
	return r
}

func notFound(c *gin.Context) {
	response.NotFound(c, "接口不存在")
}

func NewAdminRouter(adminDist fs.FS, modules ...Module) *gin.Engine {
	r := NewRouter(modules...)
	subFS, err := fs.Sub(adminDist, "web/admin/dist")
	if err != nil {
		app.Log.Warnf("embed admin dist not found: %v", err)
		return r
	}
	staticHandler := http.FileServer(http.FS(subFS))
	// Reserve the public API namespace on the admin host as well, so an
	// incorrectly routed API request gets a JSON 404 instead of the SPA.
	apiPrefixes := []string{"/api"}
	for _, m := range modules {
		apiPrefixes = append(apiPrefixes, "/"+m.Name())
	}

	r.NoRoute(func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			notFound(c)
			return
		}
		for _, prefix := range apiPrefixes {
			if reqPath == prefix || strings.HasPrefix(reqPath, prefix+"/") {
				notFound(c)
				return
			}
		}

		// Sanitize the path before hitting the filesystem, then try to serve
		// the requested static asset directly.
		name := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
		if name != "" && fs.ValidPath(name) {
			if f, err := subFS.Open(name); err == nil {
				_ = f.Close()
				staticHandler.ServeHTTP(c.Writer, c.Request)
				return
			}
		}

		// Fallback to index.html for SPA client-side routing.
		c.Request.URL.Path = "/"
		staticHandler.ServeHTTP(c.Writer, c.Request)
	})

	app.Log.Info("admin panel static files registered")
	return r
}
