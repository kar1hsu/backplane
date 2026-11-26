package router

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/internal/app"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/kar1hsu/backplane/services/api/internal/response"
	"github.com/kar1hsu/backplane/services/api/internal/storage"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func TestAPIRoutes(t *testing.T) {
	configureRouterTest(t)
	router := New(nil, 1<<20)

	tests := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{"GET", "/api/health", 200, `"status":"ok"`},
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

func TestUploadRouteBoundsMultipartBody(t *testing.T) {
	configureRouterTest(t)
	previousStore := cache.GetStore()
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() {
		cache.InitStore(previousStore)
		_ = client.Close()
	})
	cache.InitStore(cache.NewRedisStore(client, ""))
	if err := cache.SetConfigCache(setting.ResourceDomainKey, "https://cdn.example.com/"); err != nil {
		t.Fatal(err)
	}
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
	router := New(uploader, maxFileBytes)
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

func configureRouterTest(t *testing.T) {
	t.Helper()
	previousCfg, previousLog := app.Cfg, app.Log
	t.Cleanup(func() { app.Cfg, app.Log = previousCfg, previousLog })
	app.Cfg.Server.Mode = gin.TestMode
	app.Log = zap.NewNop().Sugar()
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
