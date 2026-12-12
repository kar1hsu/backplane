package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func TestConfigSyncRetriesNeverResubmitWrites(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	cfgCache := setting.NewCache(cache.NewRedisStore(client, "test:"))
	h := NewConfigHandler(service.NewConfigService(repository.NewConfigRepo(db), cfgCache))
	engine := gin.New()
	api := engine.Group("/admin/configs")
	api.GET("", h.List)
	api.POST("", h.Create)
	api.PUT("", h.BatchUpdate)
	api.PUT("/:id", h.Update)
	api.DELETE("/:id", h.Delete)
	api.POST("/refresh", h.Refresh)

	call := func(method, path, body string, wantCode int) json.RawMessage {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/admin/configs"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(w, req)
		var response struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != http.StatusOK ||
			response.Code != wantCode || strings.Contains(w.Body.String(), "injected failure") {
			t.Fatalf("%s %s: %d %s, error %v", method, path, w.Code, w.Body.String(), err)
		}
		return response.Data
	}
	check := func(available bool, revision int64, state, value string, orphans int) {
		t.Helper()
		var result service.ConfigOverview
		body := call("GET", "?view=overview", "", 0)
		if err := json.Unmarshal(body, &result); err != nil || result.CacheAvailable != available ||
			result.OrphanCount != orphans || len(result.Templates) != 6 {
			t.Fatalf("overview %s, error %v", body, err)
		}
		if revision == 0 {
			if result.List == nil || len(result.List) != 0 {
				t.Fatalf("expected no records: %+v", result.List)
			}
		} else if len(result.List) != 1 || result.List[0].Revision != revision ||
			result.List[0].CacheStatus != state || result.List[0].Value != value {
			t.Fatalf("unexpected saved record: %+v", result.List)
		}
		for _, template := range result.Templates {
			if template.Key == setting.SiteNameKey && template.CacheStatus != state {
				t.Fatalf("template status = %q, want %q", template.CacheStatus, state)
			}
		}
	}
	pending := func(method, path, body string) {
		t.Helper()
		server.SetError("ERR injected failure")
		if data := call(method, path, body, 0); string(data) != `{"cache_status":"pending"}` {
			t.Fatalf("committed write response = %s", data)
		}
	}

	if data := call("GET", "", "", 0); string(data) != "[]" {
		t.Fatalf("default list must remain an array: %s", data)
	}
	server.SetError("ERR injected failure")
	check(false, 0, "unknown", "", 0)
	pending("POST", "", `{"key":"site.name","name":"Name","value":"A"}`)
	check(false, 1, "unknown", "A", 0)
	call("POST", "/refresh?key=site.name", "", errcode.ErrServer)
	server.SetError("")
	check(true, 1, "pending", "A", 0)
	call("POST", "/refresh?key=site.name", "", 0)
	check(true, 1, "synced", "A", 0)

	pending("PUT", "/1", `{"name":"Name","value":"B","revision":1}`)
	server.SetError("")
	check(true, 2, "pending", "B", 0)
	call("POST", "/refresh?key=site.name", "", 0)
	check(true, 2, "synced", "B", 0)

	pending("PUT", "", `{"items":[{"id":1,"key":"site.name","value":"C","revision":2}]}`)
	server.SetError("")
	check(true, 3, "pending", "C", 0)
	call("POST", "/refresh", "", 0)
	check(true, 3, "synced", "C", 0)

	pending("PUT", "/1", `{"name":"Name","value":"C","enabled":false,"revision":3}`)
	server.SetError("")
	check(true, 4, "pending", "C", 0)
	pending("DELETE", "/1?revision=4", "")
	server.SetError("")
	check(true, 0, "pending", "", 1)
	call("POST", "/refresh", "", 0)
	check(true, 0, "synced", "", 0)
}
