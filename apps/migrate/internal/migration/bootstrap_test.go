package migration

import (
	"bytes"
	"io"
	"testing"

	"go.uber.org/zap"
)

func TestBootstrapIsAtomicAndPreservesCustomGrants(t *testing.T) {
	db := setupSeedTest(t)
	catalogExec(t, db, "INSERT INTO sys_user (id, username, password) VALUES (95, 'existing', 'old-hash')")
	catalogExec(t, db, "INSERT INTO sys_role (id, name, code) VALUES (96, 'Existing', 'other')")
	catalogExec(t, db, "INSERT INTO sys_menu (id, name) VALUES (97, 'Custom'), (22, 'Conflicting ID')")
	catalogExec(t, db, "INSERT INTO sys_role_menu (sys_role_id, sys_menu_id) VALUES (96, 97)")

	var output bytes.Buffer
	log := zap.NewNop().Sugar()
	if err := seedData(db, log, &output, ""); err == nil {
		t.Fatal("bootstrap succeeded despite a conflicting built-in menu ID")
	}
	if output.Len() != 0 {
		t.Fatal("a password was published for a rolled-back user")
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_user WHERE username = 'admin'", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role WHERE code = 'admin'", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api", 0)
	catalogExec(t, db, "DELETE FROM sys_menu WHERE id = 22")

	if err := seedData(db, log, io.Discard, "bootstrap-test-password"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api", 29)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api", 28)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_role r ON rm.sys_role_id = r.id WHERE r.code = 'admin'", 23)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu WHERE sys_menu_id = 97 AND sys_role_id <> 96", 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_user_role ur JOIN sys_user u ON ur.sys_user_id = u.id
		JOIN sys_role r ON ur.sys_role_id = r.id WHERE u.username = 'admin' AND r.code = 'admin'`, 1)

	catalogExec(t, db, "DELETE FROM sys_menu_api WHERE sys_menu_id = 22 AND sys_api_id = 4")
	catalogExec(t, db, "UPDATE sys_menu SET name = 'Custom title' WHERE id = 22")
	if err := seedData(db, log, io.Discard, "changed-bootstrap-password"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id = 22 AND sys_api_id = 4", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu WHERE id = 22 AND name = 'Custom title'", 1)
}
