package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

const customMenuPermission = "integration:roles:list"

func seedCustomAdminPermissions(t *testing.T, db *gorm.DB, viewer adminFixture) {
	t.Helper()
	customMenu := model.SysMenu{Name: "Integration custom menu", Permission: customMenuPermission, Status: 1}
	checkAdminSQL(t, "create custom menu", db.Create(&customMenu))
	var api model.SysAPI
	checkAdminSQL(t, "load roles API", db.Where("path = ? AND method = ?", "/admin/roles", http.MethodGet).First(&api))
	checkAdminSQL(t, "bind custom menu API", db.Exec("INSERT INTO sys_menu_api (sys_menu_id, sys_api_id) VALUES (?, ?)", customMenu.ID, api.ID))
	checkAdminSQL(t, "assign custom menu", db.Exec("INSERT INTO sys_role_menu (sys_role_id, sys_menu_id) VALUES (?, ?)", viewer.role.ID, customMenu.ID))
	// Deliberately grant a different API directly so a role-wide rebuild would
	// lose the custom policy and inadvertently grant access to the roles API.
	checkAdminSQL(t, "grant custom API policy", db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: viewer.role.Code, V1: "/admin/users", V2: http.MethodGet}))
}

func checkUpgradedAdminConfigPermissions(t *testing.T, db *gorm.DB, server *httptest.Server, token string) {
	t.Helper()
	var menu model.SysMenu
	checkAdminSQL(t, "load custom menu API bindings", db.Preload("APIs").Where("permission = ?", customMenuPermission).First(&menu))
	if len(menu.APIs) != 1 || menu.APIs[0].Path != "/admin/roles" || menu.APIs[0].Method != http.MethodGet {
		t.Errorf("custom menu bindings changed: %+v", menu.APIs)
	}
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/users", token, ""), http.StatusOK, 0)
	requireAdminResponse(t, adminIntegrationRequest(t, server, http.MethodGet, "/admin/roles", token, ""), http.StatusForbidden, http.StatusForbidden)
}

type legacyAdminConfig struct {
	key, value, options string
	items               []repository.ConfigOption
}

var legacyAdminConfigs = []legacyAdminConfig{
	{
		key: "integration.typed", value: "9007199254740993",
		options: `["plain",{"value":"named","label":"Named"},{"value":9007199254740993,"label":"Exact"},{"value":true,"label":"Yes"}]`,
		items: []repository.ConfigOption{
			{Value: "plain", Label: "plain"},
			{Value: "named", Label: "Named"},
			{Value: "9007199254740993", Label: "Exact"},
			{Value: "true", Label: "Yes"},
		},
	},
	{
		key: "integration.formatted", value: "1e+06",
		options: `[{"value":1000000,"label":"Million"}]`,
		items:   []repository.ConfigOption{{Value: "1e+06", Label: "Million"}},
	},
	{
		key: "integration.unmapped", value: "missing",
		options: `["available"]`,
	},
}

func seedLegacyAdminConfigs(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, legacy := range legacyAdminConfigs {
		checkAdminSQL(t, "create legacy config "+legacy.key, db.Table("sys_config").Create(map[string]any{
			"group": "integration", "key": legacy.key, "name": "Legacy selection",
			"type": "select", "value": legacy.value, "options": legacy.options,
			"enabled": false, "revision": 7, "editable": true, "remark": "Legacy remark",
		}))
	}
}

func checkUpgradedAdminConfigs(t *testing.T, db *gorm.DB, server *httptest.Server, token string) {
	t.Helper()
	dictResponse := adminIntegrationRequest(t, server, http.MethodGet, dictionaryChoices, token, "")
	var dictionaries []repository.ConfigDictionary
	if err := json.Unmarshal(requireAdminResponse(t, dictResponse, http.StatusOK, 0), &dictionaries); err != nil {
		t.Fatalf("decode upgraded dictionaries: %v", err)
	}
	dictionariesByID := make(map[uint]repository.ConfigDictionary, len(dictionaries))
	for _, dictionary := range dictionaries {
		dictionariesByID[dictionary.ID] = dictionary
	}

	cfgResponse := adminIntegrationRequest(t, server, http.MethodGet, configList+"?group=integration", token, "")
	var configs []model.SysConfig
	if err := json.Unmarshal(requireAdminResponse(t, cfgResponse, http.StatusOK, 0), &configs); err != nil {
		t.Fatalf("decode upgraded configs: %v", err)
	}
	configsByKey := make(map[string]model.SysConfig, len(configs))
	for _, cfg := range configs {
		configsByKey[cfg.Key] = cfg
	}

	for _, legacy := range legacyAdminConfigs {
		cfg, ok := configsByKey[legacy.key]
		if !ok {
			t.Errorf("legacy config %s missing from HTTP response", legacy.key)
			continue
		}
		if cfg.Type != "select" || cfg.Value != legacy.value || cfg.Enabled || cfg.Revision != 7 ||
			!cfg.Editable || cfg.Group != "integration" || cfg.Name != "Legacy selection" || cfg.Remark != "Legacy remark" {
			t.Errorf("legacy config metadata changed: %+v", cfg)
		}
		var stored struct{ Options string }
		checkAdminSQL(t, "load original options for "+legacy.key, db.Table("sys_config").Select("options").Where("id = ?", cfg.ID).Take(&stored))
		if stored.Options != legacy.options {
			t.Errorf("stored options for %s = %q, want %q", legacy.key, stored.Options, legacy.options)
		}
		if len(legacy.items) == 0 {
			if cfg.DictionaryID != nil {
				t.Errorf("unmapped config %s unexpectedly bound to dictionary %d", legacy.key, *cfg.DictionaryID)
			}
			continue
		}
		if cfg.DictionaryID == nil {
			t.Errorf("legacy config %s has no migrated dictionary", legacy.key)
			continue
		}
		if got := dictionariesByID[*cfg.DictionaryID].Items; !slices.Equal(got, legacy.items) {
			t.Errorf("migrated options for %s = %+v, want %+v", legacy.key, got, legacy.items)
		}
	}
	if len(dictionaries) != 3 {
		t.Errorf("got %d active dictionaries after two migrations, want the existing dictionary and two converted dictionaries", len(dictionaries))
	}
}
