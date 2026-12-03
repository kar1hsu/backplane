-- Register existing protected routes so the built-in catalog matches Gin.
-- Direct API grants remain explicitly assigned; PUT is super-admin-only in
-- the service layer. Keep all existing bindings and soft-deleted endpoints.
INSERT INTO sys_api (method, path, "group", description, created_at, updated_at)
SELECT resource.method, resource.path, resource.section, resource.description, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT 'GET' AS method, '/admin/roles/:id/apis' AS path, '角色管理' AS section, '查看角色 API 权限' AS description
    UNION ALL SELECT 'PUT', '/admin/roles/:id/apis', '角色管理', '配置角色 API 权限'
    UNION ALL SELECT 'GET', '/admin/apis/:id', 'API管理', 'API详情'
) AS resource
WHERE NOT EXISTS (
    SELECT 1 FROM sys_api a
    WHERE a.method = resource.method AND a.path = resource.path
      AND LENGTH(REPLACE(a.method, resource.method, '')) = 0
      AND LENGTH(REPLACE(a.path, resource.path, '')) = 0
);
