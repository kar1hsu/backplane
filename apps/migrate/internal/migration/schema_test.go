package migration

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestSQLInitialSchema(t *testing.T) {
	db := setupSeedTest(t)
	migrator := db.Migrator()
	for _, column := range []struct{ table, name string }{
		{"sys_config", "dictionary_id"},
		{"sys_config", "editable"},
		{"sys_config", "builtin"},
		{"sys_config", "enabled"},
		{"sys_config", "revision"},
		{"sys_user", "token_version"},
		{"sys_user", "revision"},
		{"sys_user", "last_login_at"},
		{"sys_user", "last_login_ip"},
		{"sys_operation_log", "resp_params"},
		{"sys_operation_log", "kind"},
		{"sys_operation_log", "changes"},
	} {
		if !migrator.HasColumn(column.table, column.name) {
			t.Errorf("missing %s.%s", column.table, column.name)
		}
	}
	for _, name := range []string{"options", "is_public"} {
		if migrator.HasColumn("sys_config", name) {
			t.Errorf("unexpected sys_config.%s", name)
		}
	}
	if !migrator.HasIndex("sys_config", "idx_sys_config_dictionary") {
		t.Error("missing configuration dictionary index")
	}
}

func TestSQLDictionaryConstraints(t *testing.T) {
	db := setupSeedTest(t)
	if err := db.Exec("INSERT INTO sys_dictionary (code, name, description, enabled) VALUES ('status', 'Status', '', true)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_dictionary (code, name, description, enabled) VALUES ('status', 'Duplicate', '', true)").Error; err == nil {
		t.Fatal("duplicate dictionary code accepted")
	}
	if err := db.Exec("INSERT INTO sys_config (key, type, dictionary_id) VALUES ('site.language', 'select', 1)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_config (key, type, dictionary_id) VALUES ('invalid.selection', 'select', 9)").Error; err == nil {
		t.Fatal("accepted a setting referencing a nonexistent dictionary")
	}
	if err := db.Exec("DELETE FROM sys_dictionary WHERE id=1").Error; err == nil {
		t.Fatal("deleted a dictionary still referenced by a setting")
	}
	if err := db.Exec("DELETE FROM sys_config WHERE dictionary_id=1").Error; err != nil {
		t.Fatal(err)
	}
	addItem := "INSERT INTO sys_dictionary_item (dictionary_id, value, label, sort, enabled) VALUES (?, ?, 'Label', 1, true)"
	for _, value := range []string{"a", "A", "á", "a "} {
		if err := db.Exec(addItem, 1, value).Error; err != nil {
			t.Fatalf("distinct dictionary value %q: %v", value, err)
		}
	}
	if err := db.Exec(addItem, 1, "a").Error; err == nil {
		t.Fatal("duplicate item value accepted")
	}
	if err := db.Exec(addItem, 9, "orphan").Error; err == nil {
		t.Fatal("orphan item accepted")
	}
	if err := db.Exec("DELETE FROM sys_dictionary WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	var items int64
	if err := db.Table("sys_dictionary_item").Count(&items).Error; err != nil || items != 0 {
		t.Fatalf("items after cascade: %d, error %v", items, err)
	}
}

func TestMigrationHistoryAndFailedSchemaRetry(t *testing.T) {
	db := setupMigrationTestDB(t)
	history, err := migrationSQL.ReadFile("sql/history.sql")
	if err != nil {
		t.Fatal(err)
	}
	const baseline = "sql/sqlite/schema/0001_base.sql"
	const update = "sql/sqlite/schema/0002_update.sql"
	files := fstest.MapFS{
		"sql/history.sql": {Data: history},
		baseline:          {Data: []byte("CREATE TABLE records (name TEXT);")},
		update:            {Data: []byte("INSERT INTO records VALUES ('left;right');\n-- +statement\nINSERT INTO missing_table VALUES (1);")},
	}
	if err := applyMigrationFiles(db, files); err == nil || !strings.Contains(err.Error(), "0002_update.sql") {
		t.Fatalf("invalid migration returned %v", err)
	}
	var records, applied int64
	if err := db.Table("records").Count(&records).Error; err != nil || records != 0 {
		t.Fatalf("failed migration retained %d records (error %v)", records, err)
	}
	if err := db.Table("backplane_schema_migrations").Count(&applied).Error; err != nil || applied != 1 {
		t.Fatalf("failed migration left %d history rows (error %v)", applied, err)
	}

	files[update].Data = []byte("INSERT INTO records VALUES ('left;right');")
	for range 2 {
		if err := applyMigrationFiles(db, files); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("records").Where("name = ?", "left;right").Count(&records).Error; err != nil || records != 1 {
		t.Fatalf("retried migration produced %d records (error %v)", records, err)
	}
	files[update].Data = []byte("INSERT INTO records VALUES ('altered');")
	if err := applyMigrationFiles(db, files); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("edited applied migration returned %v", err)
	}
	files[update].Data = []byte("INSERT INTO records VALUES ('left;right');")
	for _, field := range []struct{ change, restore string }{
		{"UPDATE backplane_schema_migrations SET name = '0002_other.sql' WHERE version = 2",
			"UPDATE backplane_schema_migrations SET name = '0002_update.sql' WHERE version = 2"},
		{"UPDATE backplane_schema_migrations SET version = 3 WHERE version = 2",
			"UPDATE backplane_schema_migrations SET version = 2 WHERE version = 3"},
	} {
		catalogExec(t, db, field.change)
		if err := applyMigrationFiles(db, files); err == nil || !strings.Contains(err.Error(), "differs") {
			t.Fatalf("mismatched history returned %v", err)
		}
		catalogExec(t, db, field.restore)
	}
	delete(files, update)
	if err := applyMigrationFiles(db, files); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("missing applied migration returned %v", err)
	}
	files["sql/sqlite/schema/0001_duplicate.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}
	if _, err := migrationPaths(files, "sqlite"); err == nil {
		t.Fatal("duplicate versions accepted")
	}
}
