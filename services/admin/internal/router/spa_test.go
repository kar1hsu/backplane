package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
	"go.uber.org/zap"
)

type testModule struct{}

func (testModule) Name() string { return "probe" }

func (testModule) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/live", func(c *gin.Context) { c.String(http.StatusOK, "module route") })
}

func TestAdminRoutesAndStaticFallback(t *testing.T) {
	setupRouterTestDB(t)
	previousCfg, previousLog := app.Cfg, app.Log
	t.Cleanup(func() {
		app.Cfg = previousCfg
		app.Log = previousLog
	})
	app.Cfg.Server.Mode = gin.TestMode
	app.Cfg.Server.TrustedProxies = nil
	app.Log = zap.NewNop().Sugar()

	const index = "<html>Admin</html>"
	const asset = "function app() {}"
	const notFound = `"code":404`
	router := newRouter(fstest.MapFS{
		"index.html":    {Data: []byte(index)},
		"assets/app.js": {Data: []byte(asset)},
	}, testModule{})

	tests := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/", http.StatusOK, index},
		{http.MethodGet, "/assets/app.js", http.StatusOK, asset},
		{http.MethodGet, "/dashboard/overview", http.StatusOK, index},
		{http.MethodGet, "/administrator", http.StatusOK, index},
		{http.MethodHead, "/dashboard/overview", http.StatusOK, ""},
		{http.MethodHead, "/assets/app.js", http.StatusOK, ""},
		{http.MethodGet, "/api/health", http.StatusNotFound, notFound},
		{http.MethodGet, "/api", http.StatusNotFound, notFound},
		{http.MethodGet, "/admin/missing", http.StatusNotFound, notFound},
		{http.MethodGet, "/admin/profile", http.StatusUnauthorized, `"code":401`},
		{http.MethodGet, "/admin", http.StatusNotFound, notFound},
		{http.MethodGet, "/probe/missing", http.StatusNotFound, notFound},
		{http.MethodGet, "/probe/live", http.StatusOK, "module route"},
		{http.MethodPost, "/missing", http.StatusNotFound, notFound},
	}
	for _, tt := range tests {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(tt.method, tt.path, nil))
		body := recorder.Body.String()
		if recorder.Code != tt.status || !strings.Contains(body, tt.body) || (tt.body == "" && body != "") {
			t.Errorf("%s %s: got %d %q, want %d with body %q", tt.method, tt.path, recorder.Code, body, tt.status, tt.body)
		}
	}
}
