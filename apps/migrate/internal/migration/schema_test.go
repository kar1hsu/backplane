package migration

import (
	"strings"
	"testing"
	"testing/fstest"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/kar1hsu/backplane/internal/model"
)

func TestAdoptsLegacySchemaAndPartiallyAppliedDDL(t *testing.T) {
	db := setupMigrationTestDB(t)
	// Reproduce the last GORM schema. Keep one of the two new columns to
	// simulate interruption between non-transactional ALTERs on MySQL.
	if err := db.AutoMigrate(&model.SysUser{}, &model.SysRole{}, &model.SysMenu{}, &model.SysAPI{}, &model.SysConfig{}, &model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	if _, err := gormadapter.NewAdapterByDB(db); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"ALTER TABLE sys_config ADD COLUMN is_public BOOLEAN DEFAULT FALSE",
		"ALTER TABLE sys_config DROP COLUMN revision",
		"ALTER TABLE sys_user DROP COLUMN token_version",
		"ALTER TABLE sys_operation_log DROP COLUMN resp_params",
		"INSERT INTO sys_config (key, value, is_public, enabled) VALUES ('custom.key', 'unchanged', 1, 0)",
		"INSERT INTO sys_user (id, username, password) VALUES (8, 'existing', 'kept-hash')",
		"INSERT INTO sys_role (id, name, code) VALUES (3, 'Legacy', 'legacy')",
		"INSERT INTO sys_menu (id, name, permission) VALUES (91, 'Custom', 'custom:edit')",
		"INSERT INTO sys_user_role VALUES (8, 3)",
		"INSERT INTO sys_role_menu VALUES (3, 91)",
		"INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5) VALUES ('p', 'legacy', '/custom', 'PATCH', '', '', '')",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := applySQLMigrations(db, "schema"); err != nil {
			t.Fatal(err)
		}
	}
	for _, stmt := range []string{
		"SELECT COUNT(*) FROM sys_config WHERE key = 'custom.key' AND value = 'unchanged' AND is_public = 1 AND enabled = 0 AND revision = 1",
		"SELECT COUNT(*) FROM sys_user WHERE username = 'existing' AND password = 'kept-hash' AND token_version = 0",
		"SELECT COUNT(*) FROM sys_user_role WHERE sys_user_id = 8 AND sys_role_id = 3",
		"SELECT COUNT(*) FROM sys_role_menu WHERE sys_role_id = 3 AND sys_menu_id = 91",
		"SELECT COUNT(*) FROM casbin_rule WHERE v0 = 'legacy' AND v1 = '/custom' AND v2 = 'PATCH'",
	} {
		var count int
		if err := db.Raw(stmt).Scan(&count).Error; err != nil || count != 1 {
			t.Fatalf("%s: count %d, error %v", stmt, count, err)
		}
	}
	if !db.Migrator().HasColumn(&model.SysOperationLog{}, "resp_params") {
		t.Fatal("missing legacy operation log upgrade")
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

func TestPreReleaseCatalogHistoryPreservesExistingAssignments(t *testing.T) {
	db := setupSeedTest(t)
	history := []appliedMigration{
		{1, "0001_dictionary_apis.sql", "3d4423eb2b030340a86e50f9987406f06568f22daf8b308e0359d67053afd246"},
		{2, "0002_dictionary_resources.sql", "73a9d2e1e3ee46015e9137fa49bcbf3beafd88d8151a42db9f2a1ebc6cd75421"},
	}
	for _, old := range history {
		if err := db.Exec("INSERT INTO backplane_schema_migrations (stage, version, name, checksum) VALUES ('data', ?, ?, ?)",
			old.Version, old.Name, old.Checksum).Error; err != nil {
			t.Fatal(err)
		}
		if old.matches(old.Version, "sql/common/data/"+old.Name, strings.Repeat("f", 64)) {
			t.Fatalf("accepted an unrecognized revision of %s", old.Name)
		}
	}
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
	// A removed catalog entry must stay removed. Later migrations still run.
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path = '/admin/dictionaries'", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM backplane_schema_migrations WHERE stage = 'data' AND version = 3", 1)
}

func TestMigrationHistoryAndFailedDataRetry(t *testing.T) {
	db := setupMigrationTestDB(t)
	history, err := migrationSQL.ReadFile("sql/history.sql")
	if err != nil {
		t.Fatal(err)
	}
	const baseline = "sql/sqlite/data/0001_base.sql"
	const update = "sql/common/data/0002_update.sql"
	files := fstest.MapFS{
		"sql/history.sql": {Data: history},
		baseline:          {Data: []byte("CREATE TABLE records (name TEXT);")},
		update:            {Data: []byte("INSERT INTO records VALUES ('left;right');\n-- +statement\nINSERT INTO missing_table VALUES (1);")},
	}
	if err := applyMigrationFiles(db, files, "data"); err == nil || !strings.Contains(err.Error(), "0002_update.sql") {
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
		if err := applyMigrationFiles(db, files, "data"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("records").Where("name = ?", "left;right").Count(&records).Error; err != nil || records != 1 {
		t.Fatalf("retried migration produced %d records (error %v)", records, err)
	}
	files[update].Data = []byte("INSERT INTO records VALUES ('altered');")
	if err := applyMigrationFiles(db, files, "data"); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("edited applied migration returned %v", err)
	}
	delete(files, update)
	if err := applyMigrationFiles(db, files, "data"); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("missing applied migration returned %v", err)
	}
	files["sql/common/data/0001_duplicate.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}
	if _, err := migrationPaths(files, "sqlite", "data"); err == nil {
		t.Fatal("duplicate common and dialect versions accepted")
	}
}
