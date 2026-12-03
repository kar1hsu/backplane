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
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/gin-gonic/gin"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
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
	baseline := os.Getenv("BACKPLANE_ADMIN_INTEGRATION_BASELINE_MIGRATOR")
	if configFile == "" && migrator == "" && baseline == "" {
		t.Skip("set BACKPLANE_ADMIN_INTEGRATION_CONFIG and BACKPLANE_ADMIN_INTEGRATION_MIGRATOR to test a dedicated empty database")
	}
	if !filepath.IsAbs(configFile) || !filepath.IsAbs(migrator) || (baseline != "" && !filepath.IsAbs(baseline)) {
		t.Fatal("integration config and migrator paths must be absolute")
	}

	t.Setenv("JWT_SECRET", "admin-sql-http-test-only-jwt-secret")
	t.Setenv("CASBIN_MODEL_PATH", filepath.Join("..", "..", "config", "rbac_model.conf"))
	t.Setenv("SERVER_MODE", gin.TestMode)
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	t.Setenv("SEED_ADMIN_PASSWORD", integrationPassword)
	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("load integration config: %v", err)
	}
	log := zap.NewNop().Sugar()
	db, err := database.Open(cfg.Database, cfg.Timezone, cfg.Server.Mode, log)
	if err != nil {
		t.Fatalf("open integration database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close(db) })
	requireEmptyAdminDatabase(t, db)

	var viewer, editor, ungranted, menuOnly adminFixture
	if baseline != "" {
		runAdminMigrator(t, baseline, configFile)
		viewer, editor, ungranted = createAdminFixtures(t, db)
		menuOnly = createAdminFixture(t, db, "config_menu_only", viewer.user.Password)
		grantBaselineConfigPermissions(t, db, viewer, editor, menuOnly)
		seedAdminDictionary(t, db)
		seedLegacyAdminConfigs(t, db)
	}

	for range 2 {
		runAdminMigrator(t, migrator, configFile)
	}

	if baseline == "" {
		for _, table := range []string{"sys_config", "sys_dictionary", "sys_dictionary_item"} {
			var count int64
			checkAdminSQL(t, "count "+table, db.Table(table).Count(&count))
			if count != 0 {
				t.Fatalf("fresh %s has %d rows, want 0", table, count)
			}
		}
		viewer, editor, ungranted = createAdminFixtures(t, db)
		seedAdminDictionary(t, db)
	}

	mini := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mini.Addr(), ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = redisClient.Close() })
	r, err := newRouter(t.Context(), cfg, db, redisClient, log)
	if err != nil {
		t.Fatalf("start admin router: %v", err)
	}
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)

	if baseline == "" {
		adminToken := loginAdminIntegration(t, server, "admin")
		viewerMenus := []uint{adminMenuID(t, db, "system:config:list")}
		editorMenus := append(slices.Clone(viewerMenus), adminMenuID(t, db, "system:config:edit"))
		grantAdminMenus(t, server, adminToken, viewer.role.ID, viewerMenus)
		grantAdminMenus(t, server, adminToken, editor.role.ID, editorMenus)
	}

	ungrantedToken := loginAdminIntegration(t, server, ungranted.user.Username)
	t.Run("configuration dictionary authorization", func(t *testing.T) {
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, "", ""), http.StatusUnauthorized, http.StatusUnauthorized)
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, ungrantedToken, ""), http.StatusForbidden, http.StatusForbidden)
		viewerToken := loginAdminIntegration(t, server, viewer.user.Username)
		requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/dictionaries", viewerToken, ""), http.StatusForbidden, http.StatusForbidden)
		checkAdminDictionaryChoices(t, server, viewerToken)
		if baseline != "" {
			menuOnlyToken := loginAdminIntegration(t, server, menuOnly.user.Username)
			requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, menuOnlyToken, ""), http.StatusForbidden, http.StatusForbidden)
			checkUpgradedAdminConfigPermissions(t, db, server, viewerToken)
			checkUpgradedAdminConfigs(t, db, server, viewerToken)
		}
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

func requireEmptyAdminDatabase(t *testing.T, db *gorm.DB) {
	t.Helper()
	var count int
	query := "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = CURRENT_SCHEMA()"
	if db.Dialector.Name() == "mysql" {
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

func grantBaselineConfigPermissions(t *testing.T, db *gorm.DB, viewer, editor, menuOnly adminFixture) {
	t.Helper()
	listID := adminMenuID(t, db, "system:config:list")
	editID := adminMenuID(t, db, "system:config:edit")
	for _, user := range []adminFixture{viewer, editor, menuOnly} {
		checkAdminSQL(t, "assign configuration list menu", db.Exec("INSERT INTO sys_role_menu (sys_role_id, sys_menu_id) VALUES (?, ?)", user.role.ID, listID))
	}
	for _, user := range []adminFixture{viewer, editor} {
		checkAdminSQL(t, "grant old configuration list API", db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: user.role.Code, V1: configList, V2: http.MethodGet}))
	}
	checkAdminSQL(t, "assign configuration edit menu", db.Exec("INSERT INTO sys_role_menu (sys_role_id, sys_menu_id) VALUES (?, ?)", editor.role.ID, editID))
	checkAdminSQL(t, "grant old configuration refresh API", db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: editor.role.Code, V1: refreshConfigs, V2: http.MethodPost}))
	seedCustomAdminPermissions(t, db, viewer)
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
	body, err := json.Marshal(map[string][]uint{"menu_ids": menuIDs})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/roles/%d/menus", roleID)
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
	if entry.Username != fixture.user.Username || entry.Method != http.MethodPost ||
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

func checkAdminSQL(t *testing.T, operation string, result *gorm.DB) {
	t.Helper()
	if result.Error != nil {
		t.Fatalf("%s: %v", operation, result.Error)
	}
}
