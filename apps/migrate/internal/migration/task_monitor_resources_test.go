package migration

import (
	"io"
	"testing"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestTaskMonitorResourceMigrationReplay(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "task-test-password"); err != nil {
		t.Fatal(err)
	}
	catalogExec(t, db, "INSERT INTO sys_role (name,code,status) VALUES ('Ordinary','task_reader',1)")
	applyCatalogData(t, db)
	replayTaskMonitorSQL(t, db)

	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu WHERE parent_id=0 AND type=1 AND path='/ops/tasks'
		AND component='ops/tasks/index' AND permission='ops:task:read'`, 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path IN ('/admin/tasks','/admin/tasks/failures')", 2)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_menu m ON m.id=ma.sys_menu_id
		JOIN sys_api a ON a.id=ma.sys_api_id WHERE m.permission='ops:task:read'
		AND a.method='GET' AND a.path IN ('/admin/tasks','/admin/tasks/failures')`, 2)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id
		JOIN sys_role r ON r.id=rm.sys_role_id WHERE m.permission='ops:task:read' AND r.code='admin'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id
		JOIN sys_role r ON r.id=rm.sys_role_id WHERE m.permission='ops:task:read' AND r.code<>'admin'`, 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v1 IN ('/admin/tasks','/admin/tasks/failures')", 0)
}

func TestTaskMonitorResourcesPreserveCollidingMenus(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "task-test-password"); err != nil {
		t.Fatal(err)
	}
	catalogExec(t, db, "INSERT INTO sys_role (id, name, code, status) VALUES (901, 'Ordinary', 'custom_role', 1)")
	catalogExec(t, db, `INSERT INTO sys_menu (id, parent_id, name, path, component, type, permission, status) VALUES
		(901, 0, 'Custom directory', '/custom', '', 0, '', 1),
		(902, 0, 'Custom tasks', '/ops/tasks', 'custom/tasks/index', 1, 'ops:task:read', 1),
		(903, 901, 'Nested tasks', '/ops/tasks', 'ops/tasks/index', 1, 'ops:task:read', 1),
		(904, 0, 'Unrelated report', '/custom/report', 'custom/report/index', 1, 'ops:task:read', 1),
		(905, 0, 'Task directory', '/ops/tasks', 'ops/tasks/index', 0, 'ops:task:read', 1)`)
	catalogExec(t, db, "INSERT INTO sys_api (id, method, path) VALUES (901, 'GET', '/admin/custom-report')")
	catalogExec(t, db, "INSERT INTO sys_menu_api (sys_menu_id, sys_api_id) VALUES (902, 901)")
	catalogExec(t, db, `INSERT INTO sys_role_menu (sys_role_id, sys_menu_id) VALUES
		(901, 901), (901, 902), (901, 903), (901, 904), (901, 905)`)
	catalogExec(t, db, `INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES ('p', 'custom_role', '/admin/custom-report', 'GET')`)

	applyCatalogData(t, db)
	replayTaskMonitorSQL(t, db)

	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu WHERE parent_id=0 AND type=1 AND path='/ops/tasks'
		AND component='ops/tasks/index' AND permission='ops:task:read'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_api a ON a.id=ma.sys_api_id
		WHERE ma.sys_menu_id>905 AND a.method='GET' AND a.path IN ('/admin/tasks','/admin/tasks/failures')`, 2)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id BETWEEN 901 AND 905", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id=902 AND sys_api_id=901", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu WHERE sys_role_id=901", 5)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_role r ON r.id=rm.sys_role_id
		JOIN sys_menu m ON m.id=rm.sys_menu_id WHERE m.id>905 AND m.permission='ops:task:read' AND r.code='admin'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_role r ON r.id=rm.sys_role_id
		WHERE rm.sys_menu_id BETWEEN 901 AND 905 AND r.code='admin'`, 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v0='custom_role' AND v1='/admin/custom-report' AND v2='GET'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v0='custom_role'", 1)
}

func replayTaskMonitorSQL(t *testing.T, db *gorm.DB) {
	t.Helper()
	const path = "sql/common/data/0007_task_monitor.sql"
	script, err := migrationSQL.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := executeSQLFile(db, string(script)); err != nil {
		t.Fatalf("replay %s: %v", path, err)
	}
}
