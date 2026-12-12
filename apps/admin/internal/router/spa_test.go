package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/config"
	"go.uber.org/zap"
)

type testModule struct{}

func (testModule) Name() string { return "probe" }

func (testModule) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/live", func(c *gin.Context) { c.String(http.StatusOK, "module route") })
}

func TestAdminRoutesAndStaticFallback(t *testing.T) {

	const index = "<html>Admin</html>"
	const asset = "function app() {}"
	const notFound = `"code":404`
	router, err := newRouter(fstest.MapFS{
		"index.html":    {Data: []byte(index)},
		"assets/app.js": {Data: []byte(asset)},
	}, config.ServerConfig{Mode: gin.TestMode}, nil, zap.NewNop().Sugar(), nil, testAdminRoutes(), testModule{})
	if err != nil {
		t.Fatal(err)
	}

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
		{http.MethodGet, "/admin/dashboard", http.StatusUnauthorized, `"code":401`},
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

func TestAdminIndexUsesCurrentSiteName(t *testing.T) {
	index := "<html><title>Backplane Admin</title></html>"
	name := ""
	router, err := newRouter(fstest.MapFS{"index.html": {Data: []byte(index)}},
		config.ServerConfig{Mode: gin.TestMode}, nil, zap.NewNop().Sugar(),
		func(context.Context) string { return name }, testAdminRoutes())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, name, title string }{
		{"/", "", "Backplane Admin"},
		{"/index.html", "A & B <Panel>", "A &amp; B &lt;Panel&gt;"},
		{"/dashboard", "第二个名称", "第二个名称"},
		{"/", "  ", "Backplane Admin"},
	} {
		name = tc.name
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(w.Body.String(), "<title>"+tc.title+"</title>") {
			t.Fatalf("GET %s returned %d %q", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestAdminCORS(t *testing.T) {
	const adminOrigin = "https://admin.example.com"
	const apiOrigin = "https://api.example.com"
	dist := fstest.MapFS{"index.html": {Data: []byte("<html>Admin</html>")}}
	cfg := config.ServerConfig{Mode: gin.TestMode}
	log := zap.NewNop().Sugar()
	router, err := newRouter(dist, cfg, []string{adminOrigin}, log, nil, testAdminRoutes())
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		method string
		path   string
		origin string
		status int
		allow  string
	}{
		{http.MethodOptions, "/admin/login", adminOrigin, http.StatusNoContent, adminOrigin},
		{http.MethodOptions, "/admin/profile", adminOrigin, http.StatusNoContent, adminOrigin},
		{http.MethodOptions, "/admin/profile", apiOrigin, http.StatusForbidden, ""},
		{http.MethodGet, "/admin/profile", adminOrigin, http.StatusUnauthorized, adminOrigin},
		{http.MethodGet, "/admin/missing", adminOrigin, http.StatusNotFound, adminOrigin},
		{http.MethodGet, "/dashboard/overview", adminOrigin, http.StatusOK, adminOrigin},
		{http.MethodGet, "/dashboard/overview", apiOrigin, http.StatusForbidden, ""},
		{http.MethodGet, "/dashboard/overview", "", http.StatusOK, ""},
	} {
		request := httptest.NewRequest(tt.method, tt.path, nil)
		request.Header.Set("Origin", tt.origin)
		request.Header.Set("Access-Control-Request-Method", http.MethodGet)
		request.Header.Set("Access-Control-Request-Headers", "Authorization")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if got := recorder.Header().Get("Access-Control-Allow-Origin"); recorder.Code != tt.status || got != tt.allow {
			t.Errorf("%s %s with Origin %q = %d, allow %q, want %d, allow %q", tt.method, tt.path, tt.origin, recorder.Code, got, tt.status, tt.allow)
		}
		if tt.method == http.MethodOptions && tt.allow != "" && !strings.Contains(recorder.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
			t.Errorf("preflight did not allow Authorization: %v", recorder.Header())
		}
	}

	openRouter, err := newRouter(dist, cfg, []string{}, log, nil, testAdminRoutes())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/dashboard/overview", nil)
	request.Header.Set("Origin", apiOrigin)
	recorder := httptest.NewRecorder()
	openRouter.ServeHTTP(recorder, request)
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); recorder.Code != http.StatusOK || got != "*" {
		t.Errorf("empty allow list returned %d, allow %q, want 200, allow *", recorder.Code, got)
	}
}

func TestAdminRouterRejectsInvalidCORSOrigin(t *testing.T) {
	_, err := newRouter(fstest.MapFS{}, config.ServerConfig{Mode: gin.TestMode}, []string{"example.com"}, zap.NewNop().Sugar(), nil, testAdminRoutes())
	if err == nil || !strings.Contains(err.Error(), "admin.cors.allow_origins") {
		t.Fatalf("newRouter() error = %v, want Admin CORS origin error", err)
	}
}
