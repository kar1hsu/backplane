package migration

import (
	"io"
	"testing"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestFreshInstallCatalog(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "catalog-test-password"); err != nil {
		t.Fatal(err)
	}

	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE deleted_at IS NULL", 45)
	catalogCount(t, db, "SELECT COUNT(*) FROM (SELECT method, path FROM sys_api GROUP BY method, path) AS endpoints", 45)
	for _, api := range []struct{ method, path string }{
		{"GET", "/admin/roles/:id/apis"},
		{"PUT", "/admin/roles/:id/apis"},
		{"GET", "/admin/apis/:id"},
	} {
		var count int
		err := db.Raw(`SELECT COUNT(*) FROM sys_api a WHERE method = ? AND path = ?
			AND NOT EXISTS (SELECT 1 FROM sys_menu_api ma WHERE ma.sys_api_id = a.id)`, api.method, api.path).Scan(&count).Error
		if err != nil || count != 1 {
			t.Errorf("catalog entry for direct grants %s %s: count %d, error %v", api.method, api.path, count, err)
		}
	}

	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu", 31)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api", 41)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu", 31)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_user_role ur JOIN sys_user u ON u.id = ur.sys_user_id
		JOIN sys_role r ON r.id = ur.sys_role_id WHERE u.username = 'admin' AND r.code = 'admin'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_role r ON r.id = rm.sys_role_id
		WHERE r.code = 'admin'`, 31)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule", 0)
	if db.Migrator().HasColumn("sys_menu", "component") {
		t.Fatal("sys_menu still has the unused component column")
	}
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu d JOIN sys_menu l ON l.parent_id = d.parent_id
		WHERE d.permission = 'system:dictionary:list' AND d.sort = 5 AND d.path = '/system/dictionary' AND d.type = 1
		AND l.permission = 'system:operlog:list' AND l.sort = 6`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu button JOIN sys_menu page ON page.id = button.parent_id
		WHERE page.permission = 'system:dictionary:list' AND button.type = 2
		AND button.permission IN ('system:dictionary:add', 'system:dictionary:edit', 'system:dictionary:delete')`, 3)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu WHERE parent_id = 0 AND type = 1 AND path = '/ops/tasks'
		AND permission = 'ops:task:read'`, 1)

	for _, binding := range []struct{ permission, method, path string }{
		{"system:config:list", "GET", "/admin/configs"},
		{"system:config:list", "GET", "/admin/configs/dictionaries"},
		{"system:config:edit", "PUT", "/admin/configs"},
		{"system:config:edit", "PUT", "/admin/configs/:id"},
		{"system:config:edit", "POST", "/admin/configs/refresh"},
		{"system:dictionary:list", "GET", "/admin/dictionaries"},
		{"system:dictionary:list", "GET", "/admin/dictionaries/:id"},
		{"system:dictionary:add", "POST", "/admin/dictionaries"},
		{"system:dictionary:edit", "PUT", "/admin/dictionaries/:id"},
		{"system:dictionary:delete", "DELETE", "/admin/dictionaries/:id"},
		{"system:operlog:list", "GET", "/admin/operation-logs/retention/preview"},
		{"system:operlog:export", "GET", "/admin/operation-logs/export/csv"},
		{"system:loginlog:list", "GET", "/admin/login-logs"},
		{"system:loginlog:list", "GET", "/admin/login-logs/:id"},
		{"system:loginlog:export", "GET", "/admin/login-logs/export/csv"},
		{"ops:task:read", "GET", "/admin/tasks"},
		{"ops:task:read", "GET", "/admin/tasks/failures"},
	} {
		var count int
		err := db.Raw(`SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_menu m ON m.id = ma.sys_menu_id
			JOIN sys_api a ON a.id = ma.sys_api_id WHERE m.permission = ? AND a.method = ? AND a.path = ?`,
			binding.permission, binding.method, binding.path).Scan(&count).Error
		if err != nil || count != 1 {
			t.Errorf("%s → %s %s: count %d, error %v", binding.permission, binding.method, binding.path, count, err)
		}
	}
}

func catalogExec(t *testing.T, db *gorm.DB, query string) {
	t.Helper()
	if err := db.Exec(query).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func catalogCount(t *testing.T, db *gorm.DB, query string, want int) {
	t.Helper()
	var count int
	if err := db.Raw(query).Scan(&count).Error; err != nil || count != want {
		t.Fatalf("%s: count %d, want %d, error %v", query, count, want, err)
	}
}
