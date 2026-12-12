package migration

import (
	"bytes"
	"io"
	"testing"

	"go.uber.org/zap"
)

func TestBootstrapRollsBackAndRetries(t *testing.T) {
	db := setupSeedTest(t)
	catalogExec(t, db, `CREATE TRIGGER reject_grant BEFORE INSERT ON sys_role_menu
		BEGIN SELECT RAISE(ABORT, 'test rollback'); END`)

	var output bytes.Buffer
	log := zap.NewNop().Sugar()
	if err := seedData(db, log, &output, ""); err == nil {
		t.Fatal("bootstrap succeeded despite a failed grants insert")
	}
	if output.Len() != 0 {
		t.Fatal("a password was published for a rolled-back user")
	}
	for _, table := range []string{"sys_user", "sys_config", "sys_role", "sys_api", "sys_menu", "sys_menu_api", "sys_user_role", "sys_role_menu"} {
		catalogCount(t, db, "SELECT COUNT(*) FROM "+table, 0)
	}

	catalogExec(t, db, "DROP TRIGGER reject_grant")
	if err := seedData(db, log, io.Discard, "bootstrap-test-password"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_user WHERE username = 'admin'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_config WHERE builtin", 6)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu", 31)
}

func TestBootstrapDoesNotRestoreModifiedGrants(t *testing.T) {
	db := setupSeedTest(t)
	log := zap.NewNop().Sugar()
	if err := seedData(db, log, io.Discard, "bootstrap-test-password"); err != nil {
		t.Fatal(err)
	}
	catalogExec(t, db, "DELETE FROM sys_menu_api WHERE sys_menu_id = 22 AND sys_api_id = 4")
	catalogExec(t, db, "UPDATE sys_menu SET name = 'Custom title' WHERE id = 22")
	if err := seedData(db, log, io.Discard, "changed-bootstrap-password"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id = 22 AND sys_api_id = 4", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu WHERE id = 22 AND name = 'Custom title'", 1)
}
