package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/module/api"
	"go.uber.org/zap"
)

type clientIPModule string

func (m clientIPModule) Name() string { return string(m) }

func (clientIPModule) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
}

func TestNewRouterClientIPTrustedProxies(t *testing.T) {
	tests := []struct {
		name    string
		proxies []string
		want    string
	}{
		{name: "forwarded headers ignored by default", proxies: nil, want: "203.0.113.7"},
		{name: "forwarded headers honored from trusted proxy", proxies: []string{"203.0.113.0/24"}, want: "198.51.100.9"},
		{name: "forwarded headers ignored from other proxies", proxies: []string{"10.0.0.0/8"}, want: "203.0.113.7"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRouterTestConfig(t, tt.proxies)
			router := NewRouter(clientIPModule("probe"))

			request := httptest.NewRequest(http.MethodGet, "/probe/ip", nil)
			request.RemoteAddr = "203.0.113.7:51234"
			request.Header.Set("X-Forwarded-For", "198.51.100.9")
			request.Header.Set("X-Real-IP", "198.51.100.9")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if got := recorder.Body.String(); got != tt.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestServiceRoutesAndStaticFallback(t *testing.T) {
	setRouterTestConfig(t, nil)
	dist := fstest.MapFS{
		"web/admin/dist/index.html":    {Data: []byte("<html>Admin</html>")},
		"web/admin/dist/assets/app.js": {Data: []byte("function app() {}")},
	}
	apiRouter := NewRouter(api.New())
	adminRouter := NewAdminRouter(dist, clientIPModule("admin"))

	tests := []struct {
		router *gin.Engine
		method string
		path   string
		status int
		body   string
	}{
		{apiRouter, "GET", "/api/health", 200, `"status":"ok"`},
		{apiRouter, "POST", "/admin/login", 404, `"code":404`},
		{apiRouter, "GET", "/", 404, `"code":404`},
		{apiRouter, "GET", "/assets/app.js", 404, `"code":404`},
		{adminRouter, "GET", "/", 200, "<html>Admin</html>"},
		{adminRouter, "GET", "/assets/app.js", 200, "function app() {}"},
		{adminRouter, "GET", "/dashboard", 200, "<html>Admin</html>"},
		{adminRouter, "GET", "/api/health", 404, `"code":404`},
		{adminRouter, "GET", "/api", 404, `"code":404`},
		{adminRouter, "GET", "/admin/missing", 404, `"code":404`},
		{adminRouter, "POST", "/missing", 404, `"code":404`},
	}
	for _, tt := range tests {
		recorder := httptest.NewRecorder()
		tt.router.ServeHTTP(recorder, httptest.NewRequest(tt.method, tt.path, nil))
		if recorder.Code != tt.status || !strings.Contains(recorder.Body.String(), tt.body) {
			t.Errorf("%s %s: got %d %q, want %d containing %q", tt.method, tt.path, recorder.Code, recorder.Body, tt.status, tt.body)
		}
	}
}

func setRouterTestConfig(t *testing.T, proxies []string) {
	t.Helper()

	previousCfg, previousLog := app.Cfg, app.Log
	t.Cleanup(func() {
		app.Cfg = previousCfg
		app.Log = previousLog
	})
	app.Cfg.Server.Mode = gin.TestMode
	app.Cfg.Server.TrustedProxies = proxies
	app.Log = zap.NewNop().Sugar()
}
