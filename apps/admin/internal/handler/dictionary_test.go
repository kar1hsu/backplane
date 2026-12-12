package handler

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	adminconfig "github.com/kar1hsu/backplane/apps/admin/config"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/middleware"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDictionaryHTTPContract(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "http.db")), &gorm.Config{
		TranslateError: true, Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysDictionary{}, &model.SysDictionaryItem{}, &model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	policy, err := casbinmodel.NewModelFromString(adminconfig.RBACModel)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(policy)
	if err != nil {
		t.Fatal(err)
	}
	h := NewDictionaryHandler(service.NewDictionaryService(repository.NewDictionaryRepo(db), enforcer))
	engine := gin.New()
	api := engine.Group("/admin/dictionaries")
	api.Use(func(c *gin.Context) { c.Set(middleware.CtxRoleCodesKey, []string{"dictionary-editor"}) })
	api.GET("", h.List)
	api.POST("", h.Create)
	api.GET("/:id", h.GetByID)
	api.PUT("/:id", h.Update)
	api.DELETE("/:id", h.Delete)
	call := func(method, path, body string, wantCode int) json.RawMessage {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/admin/dictionaries"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(w, req)
		var res struct {
			Code    int             `json:"code"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != 200 || res.Code != wantCode || res.Message == "" {
			t.Fatalf("%s %s: HTTP %d, %s, decode error %v", method, path, w.Code, w.Body.String(), err)
		}
		return res.Data
	}
	created := call("POST", "", `{"code":"order.status","name":"订单","enabled":true,"items":[{"value":"A","label":"已确认","sort":10,"enabled":false}]}`, 0)
	var detail struct {
		Record struct {
			ID        int    `json:"id"`
			Revision  int    `json:"revision"`
			ItemCount int    `json:"item_count"`
			Code      string `json:"code"`
		} `json:"record"`
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(created, &detail); err != nil || detail.Record.ID != 1 || detail.Record.Revision != 1 || detail.Record.Code != "order.status" || detail.Record.ItemCount != 1 || len(detail.Items) != 1 || len(detail.Items[0]) != 4 || detail.Items[0]["value"] != "A" || detail.Items[0]["enabled"] != false {
		t.Fatalf("create data: %s, %v", created, err)
	}
	list := call("GET", "?enabled=disabled&page_size=1", "", 0)
	var page struct {
		List  []model.SysDictionary `json:"list"`
		Total int                   `json:"total"`
	}
	if err := json.Unmarshal(list, &page); err != nil || page.List == nil || len(page.List) != 0 || page.Total != 0 {
		t.Fatalf("empty list: %s, %v", list, err)
	}
	call("GET", "?enabled=unexpected", "", errcode.ErrParam)
	call("GET", "/0", "", errcode.ErrParam)
	call("GET", "/18446744073709551615", "", errcode.ErrParam)
	call("DELETE", "/1?revision=1", "", 409)
	call("PUT", "/1", `{"name":"漏传 items","revision":1}`, errcode.ErrParam)
	call("PUT", "/1", `{"name":"停用","items":null,"revision":1}`, errcode.ErrParam)
	updated := call("PUT", "/1", `{"name":"停用","enabled":false,"items":[],"revision":1,"reference_version":""}`, 0)
	if err := json.Unmarshal(updated, &detail); err != nil || detail.Record.Revision != 2 || detail.Items == nil || len(detail.Items) != 0 {
		t.Fatalf("updated data: %s, %v", updated, err)
	}
	if got := call("GET", "/1", "", 0); string(got) != string(updated) {
		t.Fatalf("get data: %s, want %s", got, updated)
	}
	call("DELETE", "/1", "", errcode.ErrParam)
	call("DELETE", "/1?revision=1", "", 409)
	call("DELETE", "/1?revision=2", "", 0)
	call("GET", "/1", "", errcode.ErrNotFound)

	call("POST", "", `{"code":"site.lang","name":"语言","enabled":false,"items":[{"value":"zh","label":"中文","enabled":true}]}`, 0)
	id := uint(2)
	if err := db.Create(&[]model.SysConfig{
		{Key: "internal.locale", Name: "内部语言设置", Enabled: true, Type: "select", DictionaryID: &id, Value: "zh"},
		{Key: "internal.region", Name: "历史区域", Enabled: false, Type: "select", DictionaryID: &id, Value: "legacy-sensitive-value"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	restricted := call("GET", "/2", "", 0)
	var limited service.DictionaryDetail
	if err := json.Unmarshal(restricted, &limited); err != nil || limited.References == nil ||
		limited.References.Total != 2 || limited.References.ItemCounts["zh"] != 1 || limited.References.Configs != nil {
		t.Fatalf("restricted references = %s, %v", restricted, err)
	}
	for _, private := range []string{"内部语言设置", "历史区域", "internal.", "legacy-sensitive-value"} {
		if strings.Contains(string(restricted), private) {
			t.Fatalf("configuration data exposed to dictionary editor: %s", restricted)
		}
	}
	if _, err := enforcer.AddPolicy("dictionary-editor", "/admin/configs", "GET"); err != nil {
		t.Fatal(err)
	}
	allowed := call("GET", "/2", "", 0)
	var full service.DictionaryDetail
	if err := json.Unmarshal(allowed, &full); err != nil || full.References == nil ||
		len(full.References.Configs) != 2 || strings.Contains(string(allowed), "legacy-sensitive-value") {
		t.Fatalf("authorized references = %s, %v", allowed, err)
	}
	if visible := full.References.Configs; visible[0].Name != "内部语言设置" || visible[0].Key != "internal.locale" ||
		!visible[0].Enabled || visible[0].Item != "zh" || visible[1].Enabled || visible[1].Item != "" {
		t.Fatalf("visible configuration summaries = %+v", visible)
	}
	call("DELETE", "/2?revision=1", "", 409)
	// A new binding invalidates an empty preview, and changing a binding
	// invalidates a nonempty preview even when its count does not change.
	if limited.References.Version == "" || limited.References.Version != full.References.Version {
		t.Fatal("expected a stable reference version across permission levels")
	}
	update := func(version string, code int) {
		t.Helper()
		call("PUT", "/2", `{"name":"语言","enabled":false,"items":[],"revision":1,"reference_version":"`+version+`"}`, code)
	}
	update("", 409)
	if err := db.Model(&model.SysConfig{}).Where("name = ?", "内部语言设置").
		Updates(map[string]any{"enabled": false, "revision": 2}).Error; err != nil {
		t.Fatal(err)
	}
	update(full.References.Version, 409)
	var fresh service.DictionaryDetail
	if err := json.Unmarshal(call("GET", "/2", "", 0), &fresh); err != nil || fresh.References == nil ||
		fresh.Record.Revision != 1 || len(fresh.Items) != 1 || fresh.References.Version == full.References.Version {
		t.Fatalf("conflict must roll back the dictionary update: %+v, %v", fresh, err)
	}
	update(fresh.References.Version, 0)
}
