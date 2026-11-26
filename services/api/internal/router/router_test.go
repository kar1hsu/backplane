package router

import (
	"bytes"
	"encoding/json"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/server"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/services/api/internal/repository"
	"github.com/kar1hsu/backplane/services/api/internal/response"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

func TestAPIRoutes(t *testing.T) {
	router := newTestRouter(t, Dependencies{MaxFileBytes: 1 << 20}, extraModule{})

	tests := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{"GET", "/api/health", 200, `"status":"ok"`},
		{"GET", "/extra/ping", 204, ""},
		{"POST", "/admin/login", 404, `"code":404`},
		{"GET", "/", 404, `"code":404`},
		{"GET", "/assets/app.js", 404, `"code":404`},
	}
	for _, tt := range tests {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(tt.method, tt.path, nil))
		if recorder.Code != tt.status || !strings.Contains(recorder.Body.String(), tt.body) {
			t.Errorf("%s %s: got %d %q, want %d containing %q", tt.method, tt.path, recorder.Code, recorder.Body, tt.status, tt.body)
		}
	}
}

func TestAPICORS(t *testing.T) {
	const apiOrigin = "https://api.example.com"
	const adminOrigin = "https://admin.example.com"
	origins := []string{apiOrigin, "https://*.legacy.example.com", "https://legacy.example.com/", `/^https://[a-z]+\.client\.example\.com$/`}
	core, entries := observer.New(zap.InfoLevel)
	router, err := New(config.ServerConfig{Mode: gin.TestMode}, origins, Dependencies{Log: zap.New(core).Sugar()}, extraModule{})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		method string
		path   string
		origin string
		status int
		allow  string
	}{
		{http.MethodOptions, "/api/upload", apiOrigin, http.StatusNoContent, apiOrigin},
		{http.MethodOptions, "/api/upload", adminOrigin, http.StatusForbidden, ""},
		{http.MethodGet, "/api/health", apiOrigin, http.StatusOK, apiOrigin},
		{http.MethodGet, "/api/health", adminOrigin, http.StatusForbidden, ""},
		{http.MethodGet, "/api/health", "https://a.legacy.example.com", http.StatusForbidden, ""},
		{http.MethodGet, "/api/health", "https://legacy.example.com", http.StatusForbidden, ""},
		{http.MethodGet, "/api/health", "https://a.client.example.com", http.StatusOK, "https://a.client.example.com"},
		{http.MethodGet, "/api/health", "", http.StatusOK, ""},
		{http.MethodGet, "/api/missing", apiOrigin, http.StatusNotFound, apiOrigin},
		{http.MethodGet, "/extra/ping", apiOrigin, http.StatusNoContent, apiOrigin},
	}
	for _, tt := range tests {
		request := httptest.NewRequest(tt.method, tt.path, nil)
		request.Header.Set("Origin", tt.origin)
		request.Header.Set("Access-Control-Request-Method", http.MethodPost)
		request.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if got := recorder.Header().Get("Access-Control-Allow-Origin"); recorder.Code != tt.status || got != tt.allow {
			t.Errorf("%s %s with Origin %q = %d, allow %q, want %d, allow %q", tt.method, tt.path, tt.origin, recorder.Code, got, tt.status, tt.allow)
		}
		if tt.method == http.MethodOptions && tt.allow != "" {
			headers := recorder.Header()
			if !strings.Contains(headers.Get("Access-Control-Allow-Headers"), "Authorization") ||
				!strings.Contains(headers.Get("Access-Control-Allow-Methods"), http.MethodPost) ||
				headers.Get("Access-Control-Max-Age") != "43200" || len(headers.Values("Vary")) != 3 {
				t.Errorf("unexpected preflight headers: %v", headers)
			}
		}
	}
	if got := entries.FilterMessage("request").Len(); got != len(tests) {
		t.Errorf("request logger recorded %d entries for %d requests", got, len(tests))
	}
}

func TestAPIRouterRejectsInvalidCORSOriginPattern(t *testing.T) {
	_, err := New(config.ServerConfig{Mode: gin.TestMode}, []string{`/^https://[invalid/`}, Dependencies{Log: zap.NewNop().Sugar()})
	if err == nil || !strings.Contains(err.Error(), "invalid origin pattern") {
		t.Fatalf("New() error = %v, want invalid origin pattern error", err)
	}
}

func TestPublicConfigsExcludePrivateAndDeleted(t *testing.T) {
	db := newSettingsDB(t)
	configs := []model.SysConfig{
		{Key: "site.name", Value: "Public test site", IsPublic: true},
		{Key: "site.logo", Value: "", IsPublic: true},
		{Key: "test.private", Value: "Private test value"},
		{Key: "test.deleted", Value: "Deleted test value", IsPublic: true},
	}
	if err := db.Create(&configs).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&configs[3]).Error; err != nil {
		t.Fatal(err)
	}
	router := newTestRouter(t, Dependencies{Configs: repository.NewConfigRepo(db)})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/configs/public", nil))
	var result struct {
		Code    int               `json:"code"`
		Message string            `json:"message"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"site.name": "Public test site", "site.logo": ""}
	if recorder.Code != http.StatusOK || result.Code != 0 || result.Message != "success" || !maps.Equal(result.Data, want) {
		t.Fatalf("public configs returned %d %s, want only %v", recorder.Code, recorder.Body.String(), want)
	}
}

func TestUploadRouteBoundsMultipartBody(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	settingsCache := setting.NewCache(cache.NewRedisStore(client, "api-test:"))
	if err := settingsCache.Set(setting.ResourceDomainKey, "https://cdn.example.com/"); err != nil {
		t.Fatal(err)
	}
	settings := setting.NewReader(newSettingsDB(t), settingsCache)
	const maxFileBytes = 16
	const maxBodyBytes = maxFileBytes + 1<<20
	root := t.TempDir()
	uploader, err := storage.NewLocal(storage.LocalConfig{
		Directory:    root,
		PublicURL:    "/uploads",
		MaxBytes:     maxFileBytes,
		AllowedTypes: map[string]string{"png": "image/png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	router := newTestRouter(t, Dependencies{Uploader: uploader, MaxFileBytes: maxFileBytes, Settings: settings})
	image := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	baseSize := int(newUploadRequest(t, image, 0).ContentLength)
	for _, tt := range []struct {
		name     string
		size     int
		wantCode int
		wantMsg  string
	}{
		{name: "at limit", size: maxBodyBytes, wantMsg: "success"},
		{name: "over limit", size: maxBodyBytes + 1, wantCode: response.ErrParam, wantMsg: "文件大小超过限制"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := newUploadRequest(t, image, tt.size-baseSize)
			request.ContentLength = -1
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			var result struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
				Data    *struct {
					Path           string `json:"path"`
					ResourceDomain string `json:"resource_domain"`
				} `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != http.StatusOK || result.Code != tt.wantCode || result.Message != tt.wantMsg {
				t.Fatalf("upload returned %d %s, want 200 with code %d and message %q", recorder.Code, recorder.Body.String(), tt.wantCode, tt.wantMsg)
			}
			if tt.wantCode != 0 {
				if result.Data != nil {
					t.Fatalf("error response includes upload data: %+v", result.Data)
				}
				return
			}
			if result.Data == nil || !strings.HasPrefix(result.Data.Path, "avatars/") || result.Data.ResourceDomain != "https://cdn.example.com" {
				t.Fatalf("unexpected upload data: %+v", result.Data)
			}
			contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result.Data.Path)))
			if err != nil || !bytes.Equal(contents, image) {
				t.Fatalf("uploaded file = %x, error = %v", contents, err)
			}
		})
	}
}

type extraModule struct{}

func (extraModule) Name() string { return "extra" }

func (extraModule) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/ping", func(c *gin.Context) { c.Status(http.StatusNoContent) })
}

func newTestRouter(t *testing.T, deps Dependencies, modules ...server.Module) *gin.Engine {
	t.Helper()
	deps.Log = zap.NewNop().Sugar()
	router, err := New(config.ServerConfig{Mode: gin.TestMode}, nil, deps, modules...)
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func newSettingsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.sqlite")))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func newUploadRequest(t *testing.T, image []byte, padding int) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.SetBoundary("backplane-upload-test"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(image); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("folder", "avatars"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("padding", strings.Repeat("a", padding)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}
