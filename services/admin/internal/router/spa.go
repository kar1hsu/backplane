package router

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/services/admin/internal/response"
	"github.com/kar1hsu/backplane/services/admin/web"
)

// New serves the admin routes and the embedded frontend.
func New() *gin.Engine {
	return newRouter(web.Dist())
}

func newRouter(dist fs.FS, extraModules ...server.Module) *gin.Engine {
	modules := append([]server.Module{module{}}, extraModules...)
	router := server.NewRouter(modules...)
	staticHandler := http.FileServer(http.FS(dist))
	// Keep API namespaces on the admin host reserved for JSON responses.
	apiPrefixes := []string{"/api"}
	for _, m := range modules {
		apiPrefixes = append(apiPrefixes, "/"+m.Name())
	}

	router.NoRoute(func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			response.NotFound(c, "接口不存在")
			return
		}
		for _, prefix := range apiPrefixes {
			if reqPath == prefix || strings.HasPrefix(reqPath, prefix+"/") {
				response.NotFound(c, "接口不存在")
				return
			}
		}

		// Sanitize the path before looking up a static asset.
		name := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
		if name != "" && fs.ValidPath(name) {
			if _, err := fs.Stat(dist, name); err == nil {
				staticHandler.ServeHTTP(c.Writer, c.Request)
				return
			}
		}

		// Serve index.html for SPA client-side routes.
		c.Request.URL.Path = "/"
		staticHandler.ServeHTTP(c.Writer, c.Request)
	})

	app.Log.Info("admin panel static files registered")
	return router
}
