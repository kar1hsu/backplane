package migration

import "testing"

const configOptionsRules = "SELECT COUNT(*) FROM casbin_rule WHERE ptype='p' AND v1='/admin/configs/dictionaries' AND v2='GET'"

func TestConfigOptionsPermissionUpgradeRequiresAnEffectiveListGrant(t *testing.T) {
	db := setupSeedTest(t)
	catalogExec(t, db, `INSERT INTO sys_role (id,name,code,status) VALUES
		(101,'Viewer','viewer',1), (102,'Menu only','menu_only',1),
		(103,'Policy only','policy_only',1), (104,'Disabled','disabled',0),
		(105,'Disabled page','disabled_page',1), (106,'Unbound page','unbound',1),
		(107,'Wrong case','wrong_case',1), (108,'Trailing space','trailing',1)`)
	catalogExec(t, db, `INSERT INTO sys_menu (id,name,permission,type,status) VALUES
		(101,'Custom settings title','system:config:list',1,1),
		(102,'Disabled page','system:config:list',1,0),
		(103,'Unbound page','system:config:list',1,1)`)
	catalogExec(t, db, `INSERT INTO sys_api (id,method,path) VALUES (101,'GET','/admin/configs')`)
	catalogExec(t, db, `INSERT INTO sys_menu_api VALUES (101,101),(102,101)`)
	catalogExec(t, db, `INSERT INTO sys_role_menu VALUES (101,101),(102,101),(104,101),(105,102),(106,103),(107,101),(108,101)`)
	catalogExec(t, db, `INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5) VALUES
		('p','viewer','/admin/configs','GET','','',''), ('p','viewer','/custom','PATCH','','',''),
		('p','policy_only','/admin/configs','GET','','',''), ('p','disabled','/admin/configs','GET','','',''),
		('p','disabled_page','/admin/configs','GET','','',''), ('p','unbound','/admin/configs','GET','','',''),
		('p','wrong_case','/ADMIN/CONFIGS','GET','','',''), ('p','trailing','/admin/configs ','GET','','','')`)
	for range 2 {
		applyCatalogData(t, db)
	}
	catalogCount(t, db, configOptionsRules, 1)
	catalogCount(t, db, configOptionsRules+" AND v0='viewer'", 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_api a ON a.id=ma.sys_api_id
		WHERE a.path='/admin/configs/dictionaries' AND a.method='GET' AND ma.sys_menu_id=101`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu WHERE id=101 AND name='Custom settings title'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM casbin_rule WHERE v0='viewer' AND v1='/custom' AND v2='PATCH'`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM casbin_rule WHERE v1 IN ('/admin/roles/:id/apis','/admin/apis/:id')`, 0)

	// Re-running the migrator must not restore an intentionally revoked grant.
	catalogExec(t, db, `DELETE FROM casbin_rule WHERE v1='/admin/configs/dictionaries'`)
	catalogExec(t, db, `DELETE FROM sys_menu_api WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path='/admin/configs/dictionaries')`)
	applyCatalogData(t, db)
	catalogCount(t, db, configOptionsRules, 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api ma JOIN sys_api a ON a.id=ma.sys_api_id WHERE a.path='/admin/configs/dictionaries'`, 0)
}

func TestConfigOptionsPermissionUpgradePreservesAnExistingEndpoint(t *testing.T) {
	for _, deleted := range []string{"NULL", "CURRENT_TIMESTAMP"} {
		t.Run(deleted, func(t *testing.T) {
			db := setupSeedTest(t)
			catalogExec(t, db, `INSERT INTO sys_role (id,name,code,status) VALUES (101,'Viewer','viewer',1)`)
			catalogExec(t, db, `INSERT INTO sys_menu (id,name,permission,type,status) VALUES
				(101,'Config','system:config:list',1,1), (102,'Custom','custom:list',1,1)`)
			catalogExec(t, db, `INSERT INTO sys_api (id,method,path,description,deleted_at) VALUES
				(101,'GET','/admin/configs','List',NULL),
				(102,'GET','/admin/configs/dictionaries','User description',`+deleted+`)`)
			catalogExec(t, db, `INSERT INTO sys_menu_api VALUES (101,101),(102,102)`)
			catalogExec(t, db, `INSERT INTO sys_role_menu VALUES (101,101)`)
			catalogExec(t, db, `INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5) VALUES
				('p','viewer','/admin/configs','GET','','','')`)
			applyCatalogData(t, db)
			catalogCount(t, db, `SELECT COUNT(*) FROM sys_api WHERE id=102 AND description='User description'`, 1)
			catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id=102 AND sys_api_id=102`, 1)
			catalogCount(t, db, `SELECT COUNT(*) FROM sys_menu_api WHERE sys_menu_id=101 AND sys_api_id=102`, 0)
			catalogCount(t, db, configOptionsRules, 0)
		})
	}
}
