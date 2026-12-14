package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/errcode"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/apps/admin/internal/service"
	"github.com/kar1hsu/backplane/internal/config"
	"github.com/kar1hsu/backplane/internal/database"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/password"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	integrationPassword = "admin-sql-http-test"
	dictionaryChoices   = "/admin/configs/dictionaries"
	refreshConfigs      = "/admin/configs/refresh"
	configList          = "/admin/configs"
)

func TestAdminSQLMigrationsAndHTTP(t *testing.T) {
	configFile := os.Getenv("BACKPLANE_ADMIN_INTEGRATION_CONFIG")
	migrator := os.Getenv("BACKPLANE_ADMIN_INTEGRATION_MIGRATOR")
	if configFile == "" && migrator == "" {
		t.Skip("set BACKPLANE_ADMIN_INTEGRATION_CONFIG and BACKPLANE_ADMIN_INTEGRATION_MIGRATOR to test a dedicated empty database")
	}
	if !filepath.IsAbs(configFile) || !filepath.IsAbs(migrator) {
		t.Fatal("integration config and migrator paths must be absolute")
	}

	t.Setenv("JWT_SECRET", "admin-sql-http-test-only-jwt-secret")
	t.Setenv("CASBIN_MODEL_PATH", "")
	t.Setenv("SERVER_MODE", gin.TestMode)
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	t.Setenv("SEED_ADMIN_PASSWORD", integrationPassword)
	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("load integration config: %v", err)
	}
	previousLocation := time.Local
	t.Cleanup(func() { time.Local = previousLocation })
	if err := config.SetTimezone(cfg.Timezone); err != nil {
		t.Fatal(err)
	}
	log := zap.NewNop().Sugar()
	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		t.Fatalf("open integration database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })
	requireEmptyAdminDatabase(t, db)

	for range 2 {
		runAdminMigrator(t, migrator, configFile)
	}
	if cfg.Database.Driver == "postgres" {
		var zone string
		checkAdminSQL(t, "check database timezone", db.Raw("SHOW TimeZone").Scan(&zone))
		if zone != cfg.Timezone {
			t.Fatalf("database timezone = %q, want %q", zone, cfg.Timezone)
		}
		var timestamp time.Time
		checkAdminSQL(t, "check timestamp timezone", db.Raw("SELECT TIMESTAMP '2026-01-02 03:04:05'").Scan(&timestamp))
		if timestamp.Location().String() != cfg.Timezone || timestamp.Hour() != 3 {
			t.Fatalf("timestamp decoded in wrong timezone: %s (%s)", timestamp, timestamp.Location())
		}
	}

	for _, table := range []string{"sys_dictionary", "sys_dictionary_item"} {
		var count int64
		checkAdminSQL(t, "count "+table, db.Table(table).Count(&count))
		if count != 0 {
			t.Fatalf("fresh %s has %d rows, want 0", table, count)
		}
	}
	viewer, editor, ungranted := createAdminFixtures(t, db)
	seedAdminDictionary(t, db)

	mini := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mini.Addr(), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = redisClient.Close() })
	r, err := newRouter(t.Context(), cfg, db, redisClient, log)
	if err != nil {
		t.Fatalf("start admin router: %v", err)
	}
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)

	adminToken := loginAdminIntegration(t, server, "admin")
	viewerMenus := []uint{adminMenuID(t, db, "system:config:list")}
	editorMenus := append(slices.Clone(viewerMenus), adminMenuID(t, db, "system:config:edit"))
	grantAdminMenus(t, server, adminToken, viewer.role.ID, viewerMenus)
	grantAdminMenus(t, server, adminToken, editor.role.ID, editorMenus)
	t.Run("stale role assignment", func(t *testing.T) {
		path := fmt.Sprintf("/admin/roles/%d", editor.role.ID)
		rec := adminIntegrationRequest(t, server, http.MethodGet, path, adminToken, "")
		var original service.RoleDetail
		if err := json.Unmarshal(requireAdminResponse(t, rec, http.StatusOK, 0), &original); err != nil {
			t.Fatal(err)
		}
		grantAdminMenus(t, server, adminToken, editor.role.ID, viewerMenus)
		update := func(body string, code int) {
			t.Helper()
			rec := adminIntegrationRequest(t, server, http.MethodPut, path+"/menus", adminToken, body)
			requireAdminResponse(t, rec, http.StatusOK, code)
		}
		update(`{"menu_ids":[]}`, errcode.ErrParam)
		update(fmt.Sprintf(`{"menu_ids":[],"menu_version":%q}`, original.MenuVersion), http.StatusConflict)
		grantAdminMenus(t, server, adminToken, editor.role.ID, editorMenus)
	})

	ungrantedToken := loginAdminIntegration(t, server, ungranted.user.Username)
	t.Run("configuration dictionary authorization", func(t *testing.T) {
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, "", ""), http.StatusUnauthorized, http.StatusUnauthorized)
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, ungrantedToken, ""), http.StatusForbidden, http.StatusForbidden)
		viewerToken := loginAdminIntegration(t, server, viewer.user.Username)
		data := requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, configList+"?view=overview", viewerToken, ""), http.StatusOK, 0)
		var overview service.ConfigOverview
		if err := json.Unmarshal(data, &overview); err != nil || len(overview.List) != 6 || !overview.CacheAvailable || overview.OrphanCount != 0 {
			t.Fatalf("unexpected initial settings: %s, %v", data, err)
		}
		for _, row := range overview.List {
			if !row.Enabled || !row.Builtin || !row.Editable || row.Revision != 1 || row.CacheStatus != "synced" {
				t.Fatalf("unexpected initial configuration: %+v", row)
			}
		}
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/dictionaries", viewerToken, ""), http.StatusForbidden, http.StatusForbidden)
		checkAdminDictionaryChoices(t, server, viewerToken)
	})
	t.Run("operation audit", func(t *testing.T) {
		checkAdminLoginAudit(t, db, ungranted)
		editorToken := loginAdminIntegration(t, server, editor.user.Username)
		for _, call := range []struct {
			fixture adminFixture
			token   string
			status  int
			code    int
		}{
			{editor, editorToken, http.StatusOK, 0},
			{ungranted, ungrantedToken, http.StatusForbidden, http.StatusForbidden},
		} {
			rec := adminIntegrationRequest(t, server, http.MethodPost, refreshConfigs+"?key=integration.audit", call.token, "")
			requireAdminResponse(t, rec, call.status, call.code)
			checkAdminAudit(t, db, call.fixture, call.status, call.code)
		}
	})
	t.Run("read-only task permissions", func(t *testing.T) {
		checkTaskPermissions(t, db, server, ungrantedToken)
	})
	t.Run("protected route catalog", func(t *testing.T) {
		checkAdminRouteCatalog(t, db, server, r.Routes(), ungrantedToken)
	})
	t.Run("maximum length API authorization", func(t *testing.T) {
		checkLongAPIGrant(t, db, server, adminToken)
	})
	t.Run("profile and concurrent user edits", func(t *testing.T) {
		checkProfileEdits(t, db, server, adminToken, viewer)
	})
	t.Run("configuration history and separate audit permissions", func(t *testing.T) {
		checkAuditHistory(t, db, server, adminToken, createAdminFixture(t, db, "log_reader", editor.user.Password))
	})
	t.Run("dictionary references change after preview", func(t *testing.T) {
		var dict model.SysDictionary
		checkAdminSQL(t, "find active dictionary", db.Where("code = ?", "integration-active").First(&dict))
		path := fmt.Sprintf("/admin/dictionaries/%d", dict.ID)
		call := func(method, path, body string, code int) json.RawMessage {
			t.Helper()
			return requireAdminResponse(t, adminIntegrationRequest(t, server, method, path, adminToken, body), http.StatusOK, code)
		}
		var detail service.DictionaryDetail
		if err := json.Unmarshal(call(http.MethodGet, path, "", 0), &detail); err != nil || detail.References != nil {
			t.Fatalf("expected an unreferenced dictionary: %+v, %v", detail, err)
		}
		setting := fmt.Sprintf(`{"key":"integration.choice","name":"Choice","type":"select","value":"allow","dictionary_id":%d}`, dict.ID)
		call(http.MethodPost, configList, setting, 0)
		update := func(version string, code int) {
			t.Helper()
			body := fmt.Sprintf(`{"name":"Disabled","enabled":false,"items":[],"revision":%d,"reference_version":%q}`, dict.Revision, version)
			call(http.MethodPut, path, body, code)
		}
		update("", http.StatusConflict)
		if err := json.Unmarshal(call(http.MethodGet, path, "", 0), &detail); err != nil ||
			detail.Record.Revision != dict.Revision || len(detail.Items) != 2 || detail.References == nil || detail.References.Version == "" {
			t.Fatalf("expected unchanged dictionary with new references: %+v, %v", detail, err)
		}
		update(detail.References.Version, 0)
	})
	t.Run("role and menu revisions", func(t *testing.T) {
		role := model.SysRole{Name: "Original", Code: "revision_test", Status: 1}
		menu := model.SysMenu{Name: "Original", Type: 1, Visible: 1, Status: 1}
		checkAdminSQL(t, "create role", db.Create(&role))
		checkAdminSQL(t, "create menu", db.Create(&menu))
		for _, path := range []string{fmt.Sprintf("/admin/roles/%d", role.ID), fmt.Sprintf("/admin/menus/%d", menu.ID)} {
			put := func(body string, code int) {
				t.Helper()
				requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPut, path, adminToken, body), http.StatusOK, code)
			}
			put(`{"status":0}`, errcode.ErrParam)
			put(`{"revision":0,"status":0}`, errcode.ErrParam)
			put(`{"revision":1,"status":0}`, 0)
			put(`{"revision":1,"status":1,"name":"Stale"}`, http.StatusConflict)
			var saved struct {
				Revision int64
				Status   int
				Name     string
			}
			data := requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, path, adminToken, ""), http.StatusOK, 0)
			if err := json.Unmarshal(data, &saved); err != nil || saved.Revision != 2 || saved.Status != 0 || saved.Name != "Original" {
				t.Fatalf("%s overwritten by a stale form: %s (%v)", path, data, err)
			}
			put(`{"revision":2,"name":"Reloaded"}`, 0)
		}
	})
	t.Run("batch config requires an explicit value", func(t *testing.T) {
		cfg := model.SysConfig{Key: "review.title", Name: "Title", Type: "string", Value: "original", Enabled: true, Editable: true}
		checkAdminSQL(t, "create test setting", db.Create(&cfg))
		put := func(field string, code int) {
			t.Helper()
			body := fmt.Sprintf(`{"items":[{"id":%d,"key":%q,"revision":1%s}]}`, cfg.ID, cfg.Key, field)
			requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPut, configList, adminToken, body), http.StatusOK, code)
		}
		put("", errcode.ErrParam)
		put(`,"value":null`, errcode.ErrParam)
		var saved model.SysConfig
		checkAdminSQL(t, "read unchanged config", db.First(&saved, cfg.ID))
		if saved.Value != cfg.Value || saved.Revision != 1 {
			t.Fatal("missing value cleared the setting")
		}
		put(`,"value":""`, 0)
		checkAdminSQL(t, "read cleared config", db.First(&saved, cfg.ID))
		if saved.Value != "" || saved.Revision != 2 {
			t.Fatal("explicit empty string did not clear the setting")
		}
	})
	t.Run("readiness and dependency recovery", func(t *testing.T) {
		check := func(status int, databaseState, redisState string) {
			t.Helper()
			code := 0
			if status == http.StatusServiceUnavailable {
				code = http.StatusServiceUnavailable
			}
			data := requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/ready", "", ""), status, code)
			var response struct {
				Checks struct{ Database, Redis string }
			}
			if err := json.Unmarshal(data, &response); err != nil || response.Checks.Database != databaseState || response.Checks.Redis != redisState {
				t.Fatalf("readiness data = %s, error %v", data, err)
			}
		}
		check(http.StatusOK, "up", "up")
		mini.Close()
		check(http.StatusServiceUnavailable, "up", "down")
		if err := mini.Restart(); err != nil {
			t.Fatal(err)
		}
		check(http.StatusOK, "up", "up")
		if err := database.Close(db); err != nil {
			t.Fatal(err)
		}
		check(http.StatusServiceUnavailable, "down", "up")
	})
}

func checkProfileEdits(t *testing.T, db *gorm.DB, server *httptest.Server, adminToken string, viewer adminFixture) {
	t.Helper()
	token := loginAdminIntegration(t, server, viewer.user.Username)
	call := func(method, path, token, body string, code int) json.RawMessage {
		t.Helper()
		return requireAdminResponse(t, adminIntegrationRequest(t, server, method, path, token, body), http.StatusOK, code)
	}
	list := fmt.Sprintf("/admin/users?username=viewer&role_id=%d&status=1", viewer.role.ID)
	var page struct {
		Total int
		List  []model.SysUser
	}
	if err := json.Unmarshal(call(http.MethodGet, list, adminToken, "", 0), &page); err != nil ||
		page.Total != 1 || len(page.List) != 1 || page.List[0].LastLoginAt == nil || page.List[0].LastLoginIP == "" {
		t.Fatalf("unexpected filtered users or missing login history: %v", err)
	}
	rev := page.List[0].Revision
	profile := fmt.Sprintf(`{"revision":%d,"nickname":"Alice","avatar":"https://example.org/a.png"}`, rev)
	call(http.MethodPut, "/admin/profile", token, profile, 0)
	stale := fmt.Sprintf(`{"revision":%d,"nickname":"stale"}`, rev)
	call(http.MethodPut, fmt.Sprintf("/admin/users/%d", viewer.user.ID), adminToken, stale, http.StatusConflict)
	var user struct {
		model.SysUser
		Timezone string
	}
	if err := json.Unmarshal(call(http.MethodGet, "/admin/profile", token, "", 0), &user); err != nil || user.Timezone != time.Local.String() ||
		user.ID != viewer.user.ID || user.Revision != rev+1 || user.Nickname != "Alice" || user.Avatar != "https://example.org/a.png" {
		t.Fatalf("profile changed unexpectedly: %v", err)
	}
	const newPassword = "updated-profile-test-password"
	form := fmt.Sprintf(`{"revision":%d,"old_password":%q,"new_password":%q}`, user.Revision, integrationPassword, newPassword)
	call(http.MethodPut, "/admin/profile/password", token, form, 0)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/profile", token, ""), http.StatusUnauthorized, http.StatusUnauthorized)
	var log model.SysOperationLog
	checkAdminSQL(t, "profile audit", db.Where("user_id = ? AND route = ?", user.ID, "/admin/profile/password").First(&log))
	if !log.Success || log.Action != "修改密码" || strings.Contains(log.ReqParams, integrationPassword) || strings.Contains(log.ReqParams, newPassword) {
		t.Fatal("password change audit is invalid")
	}
}

func checkLongAPIGrant(t *testing.T, db *gorm.DB, server *httptest.Server, token string) {
	t.Helper()
	code := strings.Repeat("r", 64)
	body := fmt.Sprintf(`{"name":"Long API role","code":%q}`, code)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPost, "/admin/roles", token, body), http.StatusOK, 0)
	var role model.SysRole
	checkAdminSQL(t, "load maximum-length role", db.Where("code = ?", code).First(&role))
	path := "/" + strings.Repeat("a", 254)
	body = fmt.Sprintf(`{"path":%q,"method":"GET"}`, path)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPost, "/admin/apis", token, body), http.StatusOK, 0)
	body = fmt.Sprintf(`{"apis":[{"path":%q,"method":"GET"}]}`, path)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPut, fmt.Sprintf("/admin/roles/%d/apis", role.ID), token, body), http.StatusOK, 0)
	enforcer, err := newEnforcer(db, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, requested := range []struct {
		path    string
		allowed bool
	}{{path, true}, {path[:254] + "b", false}} {
		if allowed, err := enforcer.Enforce(code, requested.path, "GET"); err != nil || allowed != requested.allowed {
			t.Fatalf("long API enforcement = %v, want %v; error %v", allowed, requested.allowed, err)
		}
	}
}

func requireEmptyAdminDatabase(t *testing.T, db *gorm.DB) {
	t.Helper()
	var count int
	query := "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = CURRENT_SCHEMA()"
	if db.Name() == "mysql" {
		query = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()"
	}
	checkAdminSQL(t, "inspect integration database", db.Raw(query).Scan(&count))
	if count != 0 {
		t.Fatalf("integration database contains %d tables or views, use a dedicated empty database", count)
	}
}

func runAdminMigrator(t *testing.T, binary, configFile string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-config", configFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run %s: %v\n%s", binary, err, out)
	}
}

type adminFixture struct {
	role model.SysRole
	user model.SysUser
}

func createAdminFixtures(t *testing.T, db *gorm.DB) (viewer, editor, ungranted adminFixture) {
	t.Helper()
	hash, err := password.Hash(integrationPassword)
	if err != nil {
		t.Fatalf("hash fixture password: %v", err)
	}
	return createAdminFixture(t, db, "config_viewer", hash),
		createAdminFixture(t, db, "config_editor", hash),
		createAdminFixture(t, db, "ungranted", hash)
}

func createAdminFixture(t *testing.T, db *gorm.DB, code, hash string) adminFixture {
	t.Helper()
	role := model.SysRole{Code: code, Name: code, Status: 1}
	checkAdminSQL(t, "create role "+code, db.Create(&role))
	user := model.SysUser{Username: code, Password: hash, Status: 1}
	checkAdminSQL(t, "create user "+code, db.Create(&user))
	checkAdminSQL(t, "assign role "+code, db.Exec("INSERT INTO sys_user_role (sys_user_id, sys_role_id) VALUES (?, ?)", user.ID, role.ID))
	return adminFixture{role: role, user: user}
}

func adminMenuID(t *testing.T, db *gorm.DB, permission string) uint {
	t.Helper()
	var menu model.SysMenu
	checkAdminSQL(t, "load menu "+permission, db.Where("permission = ?", permission).First(&menu))
	return menu.ID
}

func seedAdminDictionary(t *testing.T, db *gorm.DB) {
	t.Helper()
	active := model.SysDictionary{Code: "integration-active", Name: "Integration active", Enabled: true}
	inactive := model.SysDictionary{Code: "integration-inactive", Name: "Integration inactive"}
	checkAdminSQL(t, "create active dictionary", db.Create(&active))
	checkAdminSQL(t, "create inactive dictionary", db.Create(&inactive))
	checkAdminSQL(t, "create dictionary values", db.Create(&[]model.SysDictionaryItem{
		{DictionaryID: active.ID, Label: "Allowed", Value: "allow", Enabled: true},
		{DictionaryID: active.ID, Label: "Hidden", Value: "hidden"},
		{DictionaryID: inactive.ID, Label: "Hidden", Value: "hidden", Enabled: true},
	}))
}

func checkAdminDictionaryChoices(t *testing.T, server *httptest.Server, token string) {
	t.Helper()
	rec := adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, token, "")
	data := requireAdminResponse(t, rec, http.StatusOK, 0)
	var dictionaries []repository.ConfigDictionary
	if err := json.Unmarshal(data, &dictionaries); err != nil {
		t.Fatalf("decode configuration dictionaries: %v", err)
	}
	found := false
	for _, dictionary := range dictionaries {
		switch dictionary.Code {
		case "integration-active":
			found = true
			want := []repository.ConfigOption{{Label: "Allowed", Value: "allow"}}
			if dictionary.ID == 0 || !slices.Equal(dictionary.Items, want) {
				t.Errorf("active dictionary = %+v, want options %v", dictionary, want)
			}
		case "integration-inactive":
			t.Error("inactive dictionary returned as a configuration choice")
		}
	}
	if !found {
		t.Error("active dictionary missing from configuration choices")
	}
}

func grantAdminMenus(t *testing.T, server *httptest.Server, token string, roleID uint, menuIDs []uint) {
	t.Helper()
	base := fmt.Sprintf("/admin/roles/%d", roleID)
	read := adminIntegrationRequest(t, server, http.MethodGet, base+"?preview=1", token, "")
	var snapshot service.RolePreview
	if err := json.Unmarshal(requireAdminResponse(t, read, http.StatusOK, 0), &snapshot); err != nil || snapshot.MenuVersion == "" {
		t.Fatalf("load role menu version: %v", err)
	}
	body, err := json.Marshal(service.SetRoleMenusRequest{MenuIDs: menuIDs, MenuVersion: snapshot.MenuVersion})
	if err != nil {
		t.Fatal(err)
	}
	path := base + "/menus"
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodPut, path, token, string(body)), http.StatusOK, 0)
}

func loginAdminIntegration(t *testing.T, server *httptest.Server, username string) string {
	t.Helper()
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, username, integrationPassword)
	rec := adminIntegrationRequest(t, server, http.MethodPost, "/admin/login", "", body)
	data := requireAdminResponse(t, rec, http.StatusOK, 0)
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &session); err != nil || session.Token == "" {
		t.Fatalf("login for %s did not issue a JWT: %v", username, err)
	}
	return session.Token
}

type adminHTTPResponse struct {
	status int
	body   []byte
}

func adminIntegrationRequest(t *testing.T, server *httptest.Server, method, path, token, body string) adminHTTPResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build %s %s request: %v", method, path, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("send %s %s request: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, path, err)
	}
	return adminHTTPResponse{status: resp.StatusCode, body: data}
}

func requireAdminResponse(t *testing.T, rec adminHTTPResponse, status, code int) json.RawMessage {
	t.Helper()
	var envelope struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.body, &envelope); err != nil {
		t.Fatalf("decode HTTP %d response: %v\n%s", rec.status, err, rec.body)
	}
	if rec.status != status || envelope.Code != code {
		t.Fatalf("HTTP %d code %d, want HTTP %d code %d\n%s", rec.status, envelope.Code, status, code, rec.body)
	}
	return envelope.Data
}

func checkAdminRouteCatalog(t *testing.T, db *gorm.DB, server *httptest.Server, routes gin.RoutesInfo, token string) {
	t.Helper()
	var apis []model.SysAPI
	checkAdminSQL(t, "load SQL API catalog", db.Find(&apis))
	var catalog, protected []string
	for _, api := range apis {
		catalog = append(catalog, api.Method+" "+api.Path)
	}
	for i, route := range routes {
		// Probe logout last because it revokes the token.
		if route.Method == http.MethodPost && route.Path == "/admin/logout" {
			routes[i], routes[len(routes)-1] = routes[len(routes)-1], route
			break
		}
	}
	for _, route := range routes {
		path := strings.ReplaceAll(route.Path, ":id", "1840000000")
		rec := adminIntegrationRequest(t, server, route.Method, path, token, "")
		if rec.status == http.StatusUnauthorized || rec.status >= http.StatusInternalServerError {
			t.Fatalf("cannot check permissions for %s %s: HTTP %d\n%s", route.Method, route.Path, rec.status, rec.body)
		}
		if rec.status == http.StatusForbidden {
			protected = append(protected, route.Method+" "+route.Path)
		}
	}
	slices.Sort(catalog)
	slices.Sort(protected)
	if !slices.Equal(catalog, protected) {
		t.Errorf("sys_api and protected routes differ\nsys_api: %v\nprotected: %v", catalog, protected)
	}
}

func checkAdminLoginAudit(t *testing.T, db *gorm.DB, fixture adminFixture) {
	t.Helper()
	var entry model.SysOperationLog
	checkAdminSQL(t, "load login audit entry", db.Where("user_id = ? AND route = ?", fixture.user.ID, "/admin/login").First(&entry))
	if entry.Kind != model.LogLogin || entry.Username != fixture.user.Username || entry.Method != http.MethodPost ||
		entry.Status != http.StatusOK || !entry.Success {
		t.Errorf("unexpected login audit entry: %+v", entry)
	}
}

func checkAdminAudit(t *testing.T, db *gorm.DB, fixture adminFixture, status, code int) {
	t.Helper()
	var api model.SysAPI
	checkAdminSQL(t, "load refresh API audit metadata", db.Where("path = ? AND method = ?", refreshConfigs, http.MethodPost).First(&api))
	var entries []model.SysOperationLog
	checkAdminSQL(t, "load configuration audit entry", db.Where("user_id = ? AND route = ? AND req_params LIKE ?", fixture.user.ID, refreshConfigs, "%integration.audit%").Find(&entries))
	if len(entries) != 1 {
		t.Fatalf("found %d configuration refresh audit entries for %s, want 1", len(entries), fixture.user.Username)
	}
	entry := entries[0]
	if entry.Username != fixture.user.Username || entry.RoleCodes != fixture.role.Code ||
		entry.Method != http.MethodPost || entry.Path != refreshConfigs || entry.Status != status ||
		entry.BizCode != code || entry.Success != (status == http.StatusOK) ||
		entry.Module != api.Group || entry.Action != api.Description ||
		(entry.ErrorMsg == "") != entry.Success {
		t.Errorf("unexpected audit entry: %+v", entry)
	}
}

func checkAuditHistory(t *testing.T, db *gorm.DB, server *httptest.Server, adminToken string, reader adminFixture) {
	t.Helper()
	const operations, logins = "/admin/operation-logs", "/admin/login-logs"
	call := func(method, path, token, body string, code int) json.RawMessage {
		t.Helper()
		status := http.StatusOK
		if code == http.StatusForbidden {
			status = http.StatusForbidden
		}
		return requireAdminResponse(t, adminIntegrationRequest(t, server, method, path, token, body), status, code)
	}
	menus := []uint{adminMenuID(t, db, "system:operlog:list")}
	grantAdminMenus(t, server, adminToken, reader.role.ID, menus)
	token := loginAdminIntegration(t, server, reader.user.Username)
	for _, path := range []string{logins, logins + "/export/csv", operations + "/export/csv"} {
		call(http.MethodGet, path, token, "", http.StatusForbidden)
	}
	call(http.MethodGet, operations+"/retention/preview", token, "", 0)
	for _, body := range []string{
		`{"key":"site.name_extra","name":"别名","value":"site.name"}`,
		`{"key":"billing.secret","name":"自定义配置","value":"hidden-test-value"}`,
	} {
		call(http.MethodPost, configList, adminToken, body, 0)
	}
	var cfg model.SysConfig
	checkAdminSQL(t, "read built-in config", db.Where(map[string]any{"key": "site.name"}).First(&cfg))
	body := fmt.Sprintf(`{"items":[{"id":%d,"key":"site.name","revision":1,"value":"new-name"}]}`, cfg.ID)
	call(http.MethodPut, configList, adminToken, body, 0)
	call(http.MethodPut, configList, adminToken, body, http.StatusConflict)
	getLogs := func(path string, want int) []model.SysOperationLog {
		t.Helper()
		data := call(http.MethodGet, path, token, "", 0)
		var page struct {
			List     []model.SysOperationLog
			Total    int
			Timezone string
		}
		if err := json.Unmarshal(data, &page); err != nil || page.Total != want || len(page.List) != want || page.Timezone != time.Local.String() {
			t.Fatalf("unexpected audit page %s: %s (%v)", path, data, err)
		}
		return page.List
	}
	entries := getLogs(operations+"?config_key=site.name", 1)
	want := model.AuditChange{Field: "site.name", Before: "Backplane Admin", After: "new-name"}
	if entries[0].Kind != model.LogOperation || !slices.Equal(entries[0].Changes, []model.AuditChange{want}) {
		t.Fatalf("incorrect change history: %+v", entries)
	}
	secret := getLogs(operations+"?config_key=billing.secret", 1)[0]
	if raw, err := json.Marshal(secret); err != nil || strings.Contains(string(raw), "hidden-test-value") {
		t.Fatalf("sensitive configuration in audit record: %v", err)
	}
	var batch []service.ConfigItem
	newValue := strings.Repeat("b", 4096)
	for i := 0; i < 7; i++ {
		key := fmt.Sprintf("site.help%d", i)
		row := model.SysConfig{Key: key, Type: "text", Value: strings.Repeat("a", 4096), Editable: true, Enabled: true}
		checkAdminSQL(t, "create long configuration", db.Create(&row))
		batch = append(batch, service.ConfigItem{ID: row.ID, Key: key, Revision: row.Revision, Value: &newValue})
	}
	raw, err := json.Marshal(map[string][]service.ConfigItem{"items": batch})
	if err != nil {
		t.Fatal(err)
	}
	call(http.MethodPut, configList, adminToken, string(raw), 0)
	for _, item := range batch {
		entry := getLogs(operations+"?config_key="+item.Key, 1)[0]
		if len(entry.Changes) != len(batch) {
			t.Fatalf("%s: only %d changes logged", item.Key, len(entry.Changes))
		}
	}
	menus = append(menus, adminMenuID(t, db, "system:loginlog:list"), adminMenuID(t, db, "system:loginlog:export"))
	grantAdminMenus(t, server, adminToken, reader.role.ID, menus)
	login := getLogs(logins+"?username=log_reader", 1)[0]
	if login.Kind != model.LogLogin || !login.Success {
		t.Fatalf("unexpected login entry: %+v", login)
	}
	call(http.MethodGet, fmt.Sprintf("%s/%d", operations, login.ID), token, "", errcode.ErrNotFound)
	call(http.MethodGet, fmt.Sprintf("%s/%d", logins, entries[0].ID), token, "", errcode.ErrNotFound)
	call(http.MethodGet, operations+"/export/csv", token, "", http.StatusForbidden)
	for _, path := range []string{operations, logins, logins + "/export/csv"} {
		call(http.MethodGet, path+"?start_time=2026-02-30", token, "", errcode.ErrParam)
	}
	csv := adminIntegrationRequest(t, server, http.MethodGet, logins+"/export/csv?username=log_reader", token, "")
	timestamp := login.CreatedAt.Local().Format("2006-01-02 15:04:05 -07:00")
	if csv.status != http.StatusOK || !strings.HasPrefix(string(csv.body), "\uFEFF时间,账号,") ||
		strings.Count(string(csv.body), "\n") != 2 || !strings.Contains(string(csv.body), timestamp+",log_reader,") {
		t.Fatalf("unexpected login export %d: %s", csv.status, csv.body)
	}
}

func checkAdminSQL(t *testing.T, operation string, result *gorm.DB) {
	t.Helper()
	if result.Error != nil {
		t.Fatalf("%s: %v", operation, result.Error)
	}
}
