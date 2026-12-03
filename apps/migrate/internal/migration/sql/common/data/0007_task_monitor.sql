-- The task monitor only grants read access. Existing ordinary roles opt in
-- through the role editor; no queue mutation routes are registered.
INSERT INTO sys_api (method, path, "group", description, created_at, updated_at)
SELECT resource.method, resource.path, '任务运维', resource.description, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT 'GET' AS method, '/admin/tasks' AS path, '查看计划和队列状态' AS description
    UNION ALL SELECT 'GET', '/admin/tasks/failures', '查看失败任务'
) AS resource
WHERE NOT EXISTS (
    SELECT 1 FROM sys_api a WHERE a.method = resource.method AND a.path = resource.path
      AND LENGTH(REPLACE(a.method, resource.method, '')) = 0
      AND LENGTH(REPLACE(a.path, resource.path, '')) = 0
);

-- +statement
INSERT INTO sys_menu (parent_id, name, path, component, icon, sort, type, permission, visible, status, created_at, updated_at)
SELECT 0, '任务运维', '/ops/tasks', 'ops/tasks/index', 'Monitor', 30, 1, 'ops:task:read', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM sys_menu m WHERE m.parent_id = 0 AND m.type = 1 AND m.deleted_at IS NULL
      AND m.path = '/ops/tasks' AND LENGTH(REPLACE(m.path, '/ops/tasks', '')) = 0
      AND m.component = 'ops/tasks/index' AND LENGTH(REPLACE(m.component, 'ops/tasks/index', '')) = 0
      AND m.permission = 'ops:task:read'
      AND LENGTH(REPLACE(m.permission, 'ops:task:read', '')) = 0
);

-- +statement
INSERT INTO sys_menu_api (sys_menu_id, sys_api_id)
SELECT m.id, a.id FROM (
    SELECT MIN(id) AS id FROM sys_menu WHERE parent_id = 0 AND type = 1 AND deleted_at IS NULL
      AND path = '/ops/tasks' AND LENGTH(REPLACE(path, '/ops/tasks', '')) = 0
      AND component = 'ops/tasks/index' AND LENGTH(REPLACE(component, 'ops/tasks/index', '')) = 0
      AND permission = 'ops:task:read' AND LENGTH(REPLACE(permission, 'ops:task:read', '')) = 0
) AS m CROSS JOIN sys_api a
WHERE m.id IS NOT NULL AND a.method = 'GET' AND LENGTH(REPLACE(a.method, 'GET', '')) = 0 AND a.deleted_at IS NULL
  AND ((a.path = '/admin/tasks' AND LENGTH(REPLACE(a.path, '/admin/tasks', '')) = 0)
    OR (a.path = '/admin/tasks/failures' AND LENGTH(REPLACE(a.path, '/admin/tasks/failures', '')) = 0))
  AND NOT EXISTS (SELECT 1 FROM sys_menu_api ma WHERE ma.sys_menu_id = m.id AND ma.sys_api_id = a.id);

-- +statement
INSERT INTO sys_role_menu (sys_role_id, sys_menu_id)
SELECT r.id, m.id FROM sys_role r CROSS JOIN (
    SELECT MIN(id) AS id FROM sys_menu WHERE parent_id = 0 AND type = 1 AND deleted_at IS NULL
      AND path = '/ops/tasks' AND LENGTH(REPLACE(path, '/ops/tasks', '')) = 0
      AND component = 'ops/tasks/index' AND LENGTH(REPLACE(component, 'ops/tasks/index', '')) = 0
      AND permission = 'ops:task:read' AND LENGTH(REPLACE(permission, 'ops:task:read', '')) = 0
) AS m
WHERE r.code = 'admin' AND r.deleted_at IS NULL AND LENGTH(REPLACE(r.code, 'admin', '')) = 0
  AND m.id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.sys_role_id = r.id AND rm.sys_menu_id = m.id);
