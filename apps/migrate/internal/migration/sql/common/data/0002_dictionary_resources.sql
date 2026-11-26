-- Append the page to the existing settings group, including installations
-- whose system group was renamed or moved. Existing menu rows are preserved.
INSERT INTO sys_menu (parent_id, name, path, component, icon, sort, type, permission, visible, status, created_at, updated_at)
SELECT anchor.parent_id, '数据字典', '/system/dictionary', 'system/dictionary/index', 'Collection',
       (SELECT COALESCE(MAX(s.sort), 0) + 1 FROM sys_menu s WHERE s.parent_id = anchor.parent_id AND s.deleted_at IS NULL),
       1, 'system:dictionary:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT COALESCE(
        (SELECT m.parent_id FROM sys_menu m WHERE m.permission = 'system:config:list' AND m.type = 1 AND m.deleted_at IS NULL
         AND LENGTH(REPLACE(m.permission, 'system:config:list', '')) = 0 ORDER BY m.id LIMIT 1),
        (SELECT m.id FROM sys_menu m WHERE m.path = '/system' AND m.type = 0 AND m.deleted_at IS NULL
         AND LENGTH(REPLACE(m.path, '/system', '')) = 0 ORDER BY m.id LIMIT 1),
        0
    ) AS parent_id
) AS anchor
WHERE NOT EXISTS (
    SELECT 1 FROM sys_menu m WHERE m.permission = 'system:dictionary:list' AND m.deleted_at IS NULL
      AND LENGTH(REPLACE(m.permission, 'system:dictionary:list', '')) = 0
);

-- +statement
INSERT INTO sys_menu (parent_id, name, sort, type, permission, visible, status, created_at, updated_at)
SELECT page.id, action.name, action.sort, 2, action.permission, 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT MIN(id) AS id FROM sys_menu WHERE permission = 'system:dictionary:list' AND type = 1 AND deleted_at IS NULL
      AND LENGTH(REPLACE(permission, 'system:dictionary:list', '')) = 0
) AS page
CROSS JOIN (
    SELECT 'system:dictionary:add' AS permission, '新增字典' AS name, 1 AS sort
    UNION ALL SELECT 'system:dictionary:edit', '编辑字典', 2
    UNION ALL SELECT 'system:dictionary:delete', '删除字典', 3
) AS action
WHERE page.id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM sys_menu m WHERE m.permission = action.permission AND m.deleted_at IS NULL
      AND LENGTH(REPLACE(m.permission, action.permission, '')) = 0
);

-- +statement
INSERT INTO sys_menu_api (sys_menu_id, sys_api_id)
SELECT m.id, a.id
FROM (
    SELECT 'system:dictionary:list' AS permission, 'GET' AS method, '/admin/dictionaries' AS path
    UNION ALL SELECT 'system:dictionary:list',   'GET',    '/admin/dictionaries/:id'
    UNION ALL SELECT 'system:dictionary:add',    'POST',   '/admin/dictionaries'
    UNION ALL SELECT 'system:dictionary:edit',   'PUT',    '/admin/dictionaries/:id'
    UNION ALL SELECT 'system:dictionary:delete', 'DELETE', '/admin/dictionaries/:id'
) AS binding
JOIN sys_menu m ON m.permission = binding.permission AND m.deleted_at IS NULL
    AND LENGTH(REPLACE(m.permission, binding.permission, '')) = 0
JOIN sys_api a ON a.path = binding.path AND a.method = binding.method AND a.deleted_at IS NULL
    AND LENGTH(REPLACE(a.path, binding.path, '')) = 0
    AND LENGTH(REPLACE(a.method, binding.method, '')) = 0
WHERE NOT EXISTS (SELECT 1 FROM sys_menu_api ma WHERE ma.sys_menu_id = m.id AND ma.sys_api_id = a.id);

-- +statement
-- Ordinary roles get dictionary access through the existing role editor.
INSERT INTO sys_role_menu (sys_role_id, sys_menu_id)
SELECT r.id, m.id
FROM (
    SELECT 'system:dictionary:list' AS permission
    UNION ALL SELECT 'system:dictionary:add'
    UNION ALL SELECT 'system:dictionary:edit'
    UNION ALL SELECT 'system:dictionary:delete'
) AS builtin
JOIN sys_menu m ON m.permission = builtin.permission AND m.deleted_at IS NULL
    AND LENGTH(REPLACE(m.permission, builtin.permission, '')) = 0
CROSS JOIN sys_role r
WHERE r.code = 'admin' AND r.deleted_at IS NULL AND LENGTH(REPLACE(r.code, 'admin', '')) = 0
  AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.sys_role_id = r.id AND rm.sys_menu_id = m.id);

-- +statement
-- Only a newly introduced endpoint inherits an active button's existing
-- batch-edit binding. An installed endpoint keeps its current menu bindings.
INSERT INTO sys_menu_api (sys_menu_id, sys_api_id)
SELECT DISTINCT m.id, single_edit.id
FROM sys_menu m
JOIN sys_menu_api old_binding ON old_binding.sys_menu_id = m.id
JOIN sys_api batch_edit ON batch_edit.id = old_binding.sys_api_id
CROSS JOIN sys_api single_edit
WHERE m.permission = 'system:config:edit' AND m.type = 2 AND m.status = 1 AND m.deleted_at IS NULL
  AND LENGTH(REPLACE(m.permission, 'system:config:edit', '')) = 0
  AND batch_edit.path = '/admin/configs' AND batch_edit.method = 'PUT' AND batch_edit.deleted_at IS NULL
  AND LENGTH(REPLACE(batch_edit.path, '/admin/configs', '')) = 0
  AND LENGTH(REPLACE(batch_edit.method, 'PUT', '')) = 0
  AND single_edit.path = '/admin/configs/:id' AND single_edit.method = 'MIGRATE_PUT' AND single_edit.deleted_at IS NULL
  AND LENGTH(REPLACE(single_edit.path, '/admin/configs/:id', '')) = 0
  AND LENGTH(REPLACE(single_edit.method, 'MIGRATE_PUT', '')) = 0
  AND NOT EXISTS (SELECT 1 FROM sys_menu_api ma WHERE ma.sys_menu_id = m.id AND ma.sys_api_id = single_edit.id);

-- +statement
-- A menu assignment and its effective batch-edit Casbin rule must both
-- exist. Never rebuild roles here: direct grants and exclusions are user data.
INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
SELECT DISTINCT 'p', r.code, '/admin/configs/:id', 'PUT', '', '', ''
FROM sys_api single_edit
JOIN sys_menu_api ma ON ma.sys_api_id = single_edit.id
JOIN sys_role_menu rm ON rm.sys_menu_id = ma.sys_menu_id
JOIN sys_role r ON r.id = rm.sys_role_id
WHERE single_edit.path = '/admin/configs/:id' AND single_edit.method = 'MIGRATE_PUT' AND single_edit.deleted_at IS NULL
  AND LENGTH(REPLACE(single_edit.path, '/admin/configs/:id', '')) = 0
  AND LENGTH(REPLACE(single_edit.method, 'MIGRATE_PUT', '')) = 0
  AND r.status = 1 AND r.deleted_at IS NULL
  AND (r.code <> 'admin' OR LENGTH(REPLACE(r.code, 'admin', '')) <> 0)
  AND EXISTS (
      SELECT 1 FROM casbin_rule old
      WHERE old.ptype = 'p' AND old.v0 = r.code AND old.v1 = '/admin/configs' AND old.v2 = 'PUT'
        -- Casbin compares identifiers literally, including trailing spaces.
        AND LENGTH(REPLACE(old.ptype, 'p', '')) = 0 AND LENGTH(REPLACE(old.v0, r.code, '')) = 0
        AND LENGTH(REPLACE(old.v1, '/admin/configs', '')) = 0 AND LENGTH(REPLACE(old.v2, 'PUT', '')) = 0
        AND LENGTH(COALESCE(old.v3, '')) = 0 AND LENGTH(COALESCE(old.v4, '')) = 0 AND LENGTH(COALESCE(old.v5, '')) = 0
  )
  -- Keep the unique index's collation here so existing rules cannot cause a duplicate-key failure.
  AND NOT EXISTS (
      SELECT 1 FROM casbin_rule already_granted
      WHERE already_granted.ptype = 'p' AND already_granted.v0 = r.code
        AND already_granted.v1 = '/admin/configs/:id' AND already_granted.v2 = 'PUT'
  );

-- +statement
UPDATE sys_api SET method = 'PUT'
WHERE method = 'MIGRATE_PUT' AND path = '/admin/configs/:id' AND deleted_at IS NULL
  AND LENGTH(REPLACE(method, 'MIGRATE_PUT', '')) = 0
  AND LENGTH(REPLACE(path, '/admin/configs/:id', '')) = 0;
