-- A temporary method identifies only the endpoint introduced by this
-- migration. Existing, including soft-deleted, entries keep their grants.
INSERT INTO sys_api (method, path, "group", description, created_at, updated_at)
SELECT 'MIGRATE_GET', '/admin/configs/dictionaries', '系统配置', '配置字典选项', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM sys_api a
    WHERE a.path = '/admin/configs/dictionaries'
      AND LENGTH(REPLACE(a.path, '/admin/configs/dictionaries', '')) = 0
      AND ((a.method = 'GET' AND LENGTH(REPLACE(a.method, 'GET', '')) = 0)
        OR (a.method = 'MIGRATE_GET' AND LENGTH(REPLACE(a.method, 'MIGRATE_GET', '')) = 0))
);

-- +statement
-- Inherit the configuration page's active list binding without changing any
-- existing menu, role assignment, API binding or custom direct policy.
INSERT INTO sys_menu_api (sys_menu_id, sys_api_id)
SELECT DISTINCT m.id, options.id
FROM sys_menu m
JOIN sys_menu_api old_binding ON old_binding.sys_menu_id = m.id
JOIN sys_api config_list ON config_list.id = old_binding.sys_api_id
CROSS JOIN sys_api options
WHERE m.permission = 'system:config:list' AND m.type = 1 AND m.status = 1 AND m.deleted_at IS NULL
  AND LENGTH(REPLACE(m.permission, 'system:config:list', '')) = 0
  AND config_list.path = '/admin/configs' AND config_list.method = 'GET' AND config_list.deleted_at IS NULL
  AND LENGTH(REPLACE(config_list.path, '/admin/configs', '')) = 0
  AND LENGTH(REPLACE(config_list.method, 'GET', '')) = 0
  AND options.path = '/admin/configs/dictionaries' AND options.method = 'MIGRATE_GET' AND options.deleted_at IS NULL
  AND LENGTH(REPLACE(options.path, '/admin/configs/dictionaries', '')) = 0
  AND LENGTH(REPLACE(options.method, 'MIGRATE_GET', '')) = 0
  AND NOT EXISTS (SELECT 1 FROM sys_menu_api ma WHERE ma.sys_menu_id = m.id AND ma.sys_api_id = options.id);

-- +statement
-- Menu membership alone does not prove an effective permission. Require the
-- exact existing list policy as well, including Casbin's case and spaces.
INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
SELECT DISTINCT 'p', r.code, '/admin/configs/dictionaries', 'GET', '', '', ''
FROM sys_api options
JOIN sys_menu_api ma ON ma.sys_api_id = options.id
JOIN sys_role_menu rm ON rm.sys_menu_id = ma.sys_menu_id
JOIN sys_role r ON r.id = rm.sys_role_id
WHERE options.path = '/admin/configs/dictionaries' AND options.method = 'MIGRATE_GET' AND options.deleted_at IS NULL
  AND LENGTH(REPLACE(options.path, '/admin/configs/dictionaries', '')) = 0
  AND LENGTH(REPLACE(options.method, 'MIGRATE_GET', '')) = 0
  AND r.status = 1 AND r.deleted_at IS NULL
  AND (r.code <> 'admin' OR LENGTH(REPLACE(r.code, 'admin', '')) <> 0)
  AND EXISTS (
      SELECT 1 FROM casbin_rule old
      WHERE old.ptype = 'p' AND old.v0 = r.code AND old.v1 = '/admin/configs' AND old.v2 = 'GET'
        AND LENGTH(REPLACE(old.ptype, 'p', '')) = 0 AND LENGTH(REPLACE(old.v0, r.code, '')) = 0
        AND LENGTH(REPLACE(old.v1, '/admin/configs', '')) = 0 AND LENGTH(REPLACE(old.v2, 'GET', '')) = 0
        AND LENGTH(COALESCE(old.v3, '')) = 0 AND LENGTH(COALESCE(old.v4, '')) = 0 AND LENGTH(COALESCE(old.v5, '')) = 0
  )
  -- Respect the policy unique index's collation to avoid duplicate-key errors.
  AND NOT EXISTS (
      SELECT 1 FROM casbin_rule p
      WHERE p.ptype = 'p' AND p.v0 = r.code AND p.v1 = '/admin/configs/dictionaries' AND p.v2 = 'GET'
  );

-- +statement
UPDATE sys_api SET method = 'GET'
WHERE path = '/admin/configs/dictionaries' AND method = 'MIGRATE_GET' AND deleted_at IS NULL
  AND LENGTH(REPLACE(path, '/admin/configs/dictionaries', '')) = 0
  AND LENGTH(REPLACE(method, 'MIGRATE_GET', '')) = 0;
