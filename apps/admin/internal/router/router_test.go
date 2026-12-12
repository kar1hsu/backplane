package router

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/handler"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
)

// Every admin route, including the unauthenticated login, must reject bodies
// over the limit instead of buffering them. A probe route on the same group
// inherits the group middleware, so it observes exactly what handlers get.
func TestAdminRoutesLimitRequestBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/admin")
	testAdminRoutes().RegisterRoutes(group)
	group.POST("/probe", func(c *gin.Context) {
		_, err := io.ReadAll(c.Request.Body)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	tests := []struct {
		name string
		size int64
		want int
	}{
		{name: "within limit", size: maxRequestBodyBytes, want: http.StatusOK},
		{name: "over limit", size: maxRequestBodyBytes + 1, want: http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(strings.Repeat("a", int(tt.size)))
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/admin/probe", body))
			if recorder.Code != tt.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.want)
			}
		})
	}
}

func testAdminRoutes() Routes {
	return Routes{
		Health:       handler.NewHealthHandler(nil),
		Dashboard:    handler.Dashboard(nil),
		Authenticate: middleware.AdminAuth(nil, nil, nil),
		Audit:        func(c *gin.Context) { c.Next() },
		Authorize:    func(c *gin.Context) { c.Next() },
	}
}

func TestAdminReadinessIsPublicAndFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	testAdminRoutes().RegisterRoutes(router.Group("/admin"))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/ready", nil))
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), `"database":"down"`) ||
		!strings.Contains(recorder.Body.String(), `"redis":"down"`) || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("readiness response = %d %s, cache control %q", recorder.Code, recorder.Body.String(), recorder.Header().Get("Cache-Control"))
	}
}
