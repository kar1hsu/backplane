package router

import (
	"context"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/response"
	"github.com/kar1hsu/backplane/internal/config"
	sharedmiddleware "github.com/kar1hsu/backplane/internal/middleware"
	"github.com/kar1hsu/backplane/internal/server"
	adminweb "github.com/kar1hsu/backplane/web/admin"
	"go.uber.org/zap"
)

// New serves the admin routes and the embedded frontend.
func New(cfg config.ServerConfig, corsOrigins []string, log *zap.SugaredLogger, siteName func(context.Context) string, routes Routes) (*gin.Engine, error) {
	return newRouter(adminweb.Dist(), cfg, corsOrigins, log, siteName, routes)
}

func newRouter(dist fs.FS, cfg config.ServerConfig, corsOrigins []string, log *zap.SugaredLogger, siteName func(context.Context) string, modules ...server.Module) (*gin.Engine, error) {
	cors, err := middleware.CORS(corsOrigins)
	if err != nil {
		return nil, err
	}
	router, err := server.NewRouter(cfg, log, modules,
		sharedmiddleware.RequestLogger(log), sharedmiddleware.Recovery(log), cors)
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read admin index: %w", err)
	}
	page := string(index)
	beforeTitle, rest, hasTitle := strings.Cut(page, "<title>")
	_, afterTitle, hasEnd := strings.Cut(rest, "</title>")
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
		if name != "" && name != "index.html" && fs.ValidPath(name) {
			if _, err := fs.Stat(dist, name); err == nil {
				staticHandler.ServeHTTP(c.Writer, c.Request)
				return
			}
		}

		// Serve index.html for SPA client-side routes.
		body := page
		if hasTitle && hasEnd && siteName != nil {
			if name := strings.TrimSpace(siteName(c.Request.Context())); name != "" {
				body = beforeTitle + "<title>" + html.EscapeString(name) + "</title>" + afterTitle
			}
		}
		c.Header("Cache-Control", "no-store")
		http.ServeContent(c.Writer, c.Request, "index.html", time.Time{}, strings.NewReader(body))
	})

	log.Info("admin panel static files registered")
	return router, nil
}
