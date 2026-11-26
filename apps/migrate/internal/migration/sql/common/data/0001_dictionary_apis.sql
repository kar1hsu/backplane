INSERT INTO sys_api (method, path, "group", description, created_at, updated_at)
SELECT resource.method, resource.path, resource.section, resource.description, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT 'GET' AS method, '/admin/dictionaries' AS path, '数据字典' AS section, '字典列表' AS description
    UNION ALL SELECT 'GET',    '/admin/dictionaries/:id', '数据字典', '字典详情'
    UNION ALL SELECT 'POST',   '/admin/dictionaries',     '数据字典', '新增字典'
    UNION ALL SELECT 'PUT',    '/admin/dictionaries/:id', '数据字典', '编辑字典'
    UNION ALL SELECT 'DELETE', '/admin/dictionaries/:id', '数据字典', '删除字典'
) AS resource
WHERE NOT EXISTS (
    SELECT 1 FROM sys_api a
    WHERE a.method = resource.method AND a.path = resource.path AND a.deleted_at IS NULL
);

-- +statement
-- The next migration activates this row after carrying forward the batch-edit
-- grants. The temporary method cannot be created by the API editor. Including
-- soft-deleted endpoints in the existence check preserves intentional removal.
INSERT INTO sys_api (method, path, "group", description, created_at, updated_at)
SELECT 'MIGRATE_PUT', '/admin/configs/:id', '系统配置', '编辑配置', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM sys_api WHERE method IN ('PUT', 'MIGRATE_PUT') AND path = '/admin/configs/:id'
);
