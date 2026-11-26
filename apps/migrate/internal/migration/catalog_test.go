package migration

import (
	"io"
	"strings"
	"testing"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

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
		t.Fatalf("%s: count %d, want %d, err %v", query, count, want, err)
	}
}

func applyCatalogData(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
}

// Menu assignment, menu/API binding and active Casbin policy can each have
// been customized independently on a historical installation.
func setupCatalogGrants(t *testing.T, db *gorm.DB) {
	t.Helper()
	catalogExec(t, db, `INSERT INTO sys_role (id,name,code,status) VALUES
		(101,'Admin','admin',1), (102,'Editor','editor',1), (103,'Menu only','menu_only',1),
		(104,'Policy only','policy_only',1), (105,'Disabled role','disabled',0),
		(106,'Disabled button','disabled_button',1), (107,'Unbound button','unbound',1),
		(108,'Wrong path case','wrong_path',1), (109,'Existing grant','already',1)`)
	catalogExec(t, db, `INSERT INTO sys_menu (id,name,permission,type,status) VALUES
		(101,'Save','system:config:edit',2,1), (102,'Disabled save','system:config:edit',2,0),
		(103,'Custom save','system:config:edit',2,1)`)
	catalogExec(t, db, `INSERT INTO sys_api (id,method,path) VALUES (101,'PUT','/admin/configs')`)
	catalogExec(t, db, `INSERT INTO sys_menu_api (sys_menu_id,sys_api_id) VALUES (101,101),(102,101)`)
	catalogExec(t, db, `INSERT INTO sys_role_menu (sys_role_id,sys_menu_id) VALUES
		(102,101),(103,101),(105,101),(106,102),(107,103),(108,101),(109,101)`)
	catalogExec(t, db, `INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5) VALUES
		('p','editor','/admin/configs','PUT','','',''), ('p','policy_only','/admin/configs','PUT','','',''),
		('p','disabled','/admin/configs','PUT','','',''), ('p','disabled_button','/admin/configs','PUT','','',''),
		('p','unbound','/admin/configs','PUT','','',''), ('p','wrong_path','/ADMIN/CONFIGS','PUT','','',''),
		('p','already','/admin/configs','PUT','','',''), ('p','already','/admin/configs/:id','PUT','','','')`)
}

const (
	singleEditAPIs  = "SELECT COUNT(*) FROM sys_api WHERE method='PUT' AND path='/admin/configs/:id' AND deleted_at IS NULL"
	singleEditLinks = "SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_api a ON a.id=ma.sys_api_id WHERE a.method='PUT' AND a.path='/admin/configs/:id'"
	singleEditRules = "SELECT COUNT(*) FROM casbin_rule WHERE ptype='p' AND v1='/admin/configs/:id' AND v2='PUT'"
)

func TestCatalogTransfersOnlyEffectiveLegacyConfigEditGrants(t *testing.T) {
	db := setupSeedTest(t)
	setupCatalogGrants(t, db)
	applyCatalogData(t, db)
	catalogCount(t, db, singleEditAPIs+" AND description='编辑配置'", 1)
	catalogCount(t, db, singleEditLinks, 1)
	catalogCount(t, db, singleEditLinks+" AND ma.sys_menu_id=101", 1)
	catalogCount(t, db, singleEditRules, 2)
	catalogCount(t, db, singleEditRules+" AND v0='editor'", 1)
	catalogCount(t, db, singleEditRules+" AND v0='already'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE method='MIGRATE_PUT'", 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id
		WHERE m.permission LIKE 'system:dictionary:%' AND rm.sys_role_id<>101`, 0)
	catalogExec(t, db, "DELETE FROM casbin_rule WHERE v0='editor' AND v1='/admin/configs/:id'")
	catalogExec(t, db, "DELETE FROM sys_menu_api WHERE sys_api_id IN (SELECT id FROM sys_api WHERE method='PUT' AND path='/admin/configs/:id')")
	applyCatalogData(t, db)
	catalogCount(t, db, singleEditLinks, 0)
	catalogCount(t, db, singleEditRules, 1)
}

func TestCatalogPreservesCustomizedModernConfigEdit(t *testing.T) {
	for _, tc := range []struct {
		name, deleted string
		active        int
	}{
		{"unbound", "NULL", 1},
		{"soft_deleted", "CURRENT_TIMESTAMP", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupSeedTest(t)
			setupCatalogGrants(t, db)
			catalogExec(t, db, "INSERT INTO sys_api (id,method,path,description,deleted_at) VALUES (102,'PUT','/admin/configs/:id','custom description',"+tc.deleted+")")
			applyCatalogData(t, db)
			catalogCount(t, db, singleEditAPIs, tc.active)
			catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path='/admin/configs/:id' AND description='custom description'", 1)
			catalogCount(t, db, singleEditLinks, 0)
			catalogCount(t, db, singleEditRules, 1)
			catalogCount(t, db, singleEditRules+" AND v0='already'", 1)
		})
	}
}

func TestCatalogMatchesLegacyResourceIdentifiersExactly(t *testing.T) {
	db := setupMigrationTestDB(t)
	baseline, err := migrationSQL.ReadFile("sql/sqlite/schema/0001_baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Legacy MySQL commonly uses case-insensitive comparisons and ignores
	// trailing spaces. Exercise those column comparisons in the SQLite test.
	legacy := strings.NewReplacer(
		"path VARCHAR(255) NOT NULL,", "path VARCHAR(255) COLLATE NOCASE NOT NULL,",
		"permission VARCHAR(128),", "permission VARCHAR(128) COLLATE NOCASE,",
		"v1 VARCHAR(100),", "v1 VARCHAR(100) COLLATE RTRIM,",
	).Replace(string(baseline))
	if err := executeSQLFile(db, legacy); err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db, "schema"); err != nil {
		t.Fatal(err)
	}
	setupCatalogGrants(t, db)
	catalogExec(t, db, "INSERT INTO sys_api (id,method,path) VALUES (102,'GET','/ADMIN/DICTIONARIES'), (103,'PUT','/ADMIN/CONFIGS/:id')")
	catalogExec(t, db, "INSERT INTO sys_menu (id,name,permission,type,status) VALUES (104,'Custom','SYSTEM:DICTIONARY:LIST',1,1)")
	catalogExec(t, db, "INSERT INTO sys_role (id,name,code,status) VALUES (110,'Padded path','padded_path',1)")
	catalogExec(t, db, "INSERT INTO sys_role_menu (sys_role_id,sys_menu_id) VALUES (110,101)")
	catalogExec(t, db, "INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5) VALUES ('p','padded_path','/admin/configs ','PUT','','','')")
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path='/admin/dictionaries'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu WHERE permission='system:dictionary:list'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v0='padded_path' AND v1='/admin/configs'", 1)

	for range 2 {
		applyCatalogData(t, db)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path COLLATE BINARY='/admin/dictionaries' AND method='GET'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path COLLATE BINARY='/admin/configs/:id' AND method='PUT'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_menu_api WHERE sys_api_id IN (102,103) OR sys_menu_id=104", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_role_menu WHERE sys_menu_id=104", 0)
	catalogCount(t, db, singleEditRules+" AND v0='editor'", 1)
	catalogCount(t, db, singleEditRules+" AND v0='padded_path'", 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v0='padded_path' AND v1 COLLATE BINARY='/admin/configs '", 1)
}

func TestCatalogFreshInstallGrantsDictionaryToAdmin(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "local-test-only"); err != nil {
		t.Fatal(err)
	}
	catalogExec(t, db, "INSERT INTO sys_role (name,code,status) VALUES ('Ordinary','ordinary',1)")
	applyCatalogData(t, db)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu d JOIN sys_menu l ON l.parent_id = d.parent_id
		WHERE d.permission = 'system:dictionary:list' AND d.sort = 5
		AND l.permission = 'system:operlog:list' AND l.sort = 6`, 1)
	catalogCount(t, db, singleEditLinks, 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_api WHERE path LIKE '/admin/dictionaries%' AND deleted_at IS NULL", 5)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id JOIN sys_role r ON r.id=rm.sys_role_id
		WHERE m.permission LIKE 'system:dictionary:%' AND r.code='admin'`, 4)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id JOIN sys_role r ON r.id=rm.sys_role_id
		WHERE m.permission LIKE 'system:dictionary:%' AND r.code<>'admin'`, 0)
	catalogCount(t, db, "SELECT COUNT(*) FROM casbin_rule WHERE v1 LIKE '/admin/dictionaries%'", 0)
}
