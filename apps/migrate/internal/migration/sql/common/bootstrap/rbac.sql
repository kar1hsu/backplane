INSERT INTO sys_role (code, name, sort, status, remark, created_at, updated_at)
VALUES ('admin', '超级管理员', 0, 1, '超级管理员，拥有所有权限', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- +statement
-- Stable API IDs are referenced by the grants below.
INSERT INTO sys_api (id, path, method, "group", description, created_at, updated_at)
VALUES
    (1, '/admin/users', 'GET', '用户管理', '用户列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (2, '/admin/users', 'POST', '用户管理', '创建用户', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (3, '/admin/users/:id', 'GET', '用户管理', '用户详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (4, '/admin/users/:id', 'PUT', '用户管理', '更新用户', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (5, '/admin/users/:id', 'DELETE', '用户管理', '删除用户', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (6, '/admin/roles', 'GET', '角色管理', '角色列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (7, '/admin/roles', 'POST', '角色管理', '创建角色', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (8, '/admin/roles/:id', 'GET', '角色管理', '角色详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (9, '/admin/roles/:id', 'PUT', '角色管理', '更新角色', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (10, '/admin/roles/:id', 'DELETE', '角色管理', '删除角色', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (11, '/admin/roles/:id/menus', 'PUT', '角色管理', '分配菜单', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (12, '/admin/menus', 'POST', '菜单管理', '创建菜单', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (13, '/admin/menus/:id', 'GET', '菜单管理', '菜单详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (14, '/admin/menus/:id', 'PUT', '菜单管理', '更新菜单', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (15, '/admin/menus/:id', 'DELETE', '菜单管理', '删除菜单', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (16, '/admin/apis', 'GET', 'API管理', 'API列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (17, '/admin/apis', 'POST', 'API管理', '创建API', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (18, '/admin/apis/:id', 'PUT', 'API管理', '更新API', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (19, '/admin/apis/:id', 'DELETE', 'API管理', '删除API', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (20, '/admin/configs', 'GET', '系统配置', '配置列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (21, '/admin/configs', 'POST', '系统配置', '新增配置', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (22, '/admin/configs', 'PUT', '系统配置', '保存配置', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (23, '/admin/configs/:id', 'DELETE', '系统配置', '删除配置', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (24, '/admin/configs/refresh', 'POST', '系统配置', '刷新配置缓存', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (25, '/admin/configs/:id', 'PUT', '系统配置', '编辑配置', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (26, '/admin/operation-logs', 'GET', '操作日志', '日志列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (27, '/admin/operation-logs/:id', 'GET', '操作日志', '日志详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (28, '/admin/operation-logs/:id', 'DELETE', '操作日志', '删除日志', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (29, '/admin/operation-logs', 'DELETE', '操作日志', '清空日志', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (30, '/admin/dictionaries', 'GET', '数据字典', '字典列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (31, '/admin/dictionaries/:id', 'GET', '数据字典', '字典详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (32, '/admin/dictionaries', 'POST', '数据字典', '新增字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (33, '/admin/dictionaries/:id', 'PUT', '数据字典', '编辑字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (34, '/admin/dictionaries/:id', 'DELETE', '数据字典', '删除字典', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (35, '/admin/configs/dictionaries', 'GET', '系统配置', '配置字典选项', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (36, '/admin/roles/:id/apis', 'GET', '角色管理', '查看角色 API 权限', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (37, '/admin/roles/:id/apis', 'PUT', '角色管理', '配置角色 API 权限', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (38, '/admin/apis/:id', 'GET', 'API管理', 'API详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (39, '/admin/tasks', 'GET', '任务运维', '查看计划和队列状态', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (40, '/admin/tasks/failures', 'GET', '任务运维', '查看失败任务', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (41, '/admin/operation-logs/retention/preview', 'GET', '操作日志', '预览日志清理范围', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (42, '/admin/operation-logs/export/csv', 'GET', '操作日志', '导出操作日志', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (43, '/admin/login-logs', 'GET', '登录日志', '登录日志列表', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (44, '/admin/login-logs/:id', 'GET', '登录日志', '登录日志详情', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (45, '/admin/login-logs/export/csv', 'GET', '登录日志', '导出登录日志', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- +statement
INSERT INTO sys_menu (id, parent_id, name, path, icon, sort, type, permission, visible, status, created_at, updated_at)
VALUES
    (1, 0, '系统管理', '/system', 'Setting', 1, 0, '', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (2, 1, '用户管理', '/system/user', 'User', 1, 1, 'system:user:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (20, 2, '用户详情', '', '', 1, 2, 'system:user:query', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (21, 2, '新增用户', '', '', 2, 2, 'system:user:add', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (22, 2, '编辑用户', '', '', 3, 2, 'system:user:edit', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (23, 2, '删除用户', '', '', 4, 2, 'system:user:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (3, 1, '角色管理', '/system/role', 'UserFilled', 2, 1, 'system:role:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (30, 3, '角色详情', '', '', 1, 2, 'system:role:query', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (31, 3, '新增角色', '', '', 2, 2, 'system:role:add', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (32, 3, '编辑角色', '', '', 3, 2, 'system:role:edit', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (33, 3, '删除角色', '', '', 4, 2, 'system:role:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (4, 1, '菜单管理', '/system/menu', 'Menu', 3, 1, 'system:menu:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (40, 4, '菜单详情', '', '', 1, 2, 'system:menu:query', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (41, 4, '新增菜单', '', '', 2, 2, 'system:menu:add', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (42, 4, '编辑菜单', '', '', 3, 2, 'system:menu:edit', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (43, 4, '删除菜单', '', '', 4, 2, 'system:menu:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (5, 1, '系统配置', '/system/config', 'Tools', 4, 1, 'system:config:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (50, 5, '保存配置', '', '', 1, 2, 'system:config:edit', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (51, 5, '新增配置', '', '', 2, 2, 'system:config:add', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (52, 5, '删除配置', '', '', 3, 2, 'system:config:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (62, 1, '数据字典', '/system/dictionary', 'Collection', 5, 1, 'system:dictionary:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (63, 62, '新增字典', '', '', 1, 2, 'system:dictionary:add', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (64, 62, '编辑字典', '', '', 2, 2, 'system:dictionary:edit', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (65, 62, '删除字典', '', '', 3, 2, 'system:dictionary:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (6, 1, '操作日志', '/system/operlog', 'Document', 6, 1, 'system:operlog:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (60, 6, '删除日志', '', '', 1, 2, 'system:operlog:delete', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (61, 6, '清空日志', '', '', 2, 2, 'system:operlog:clear', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (67, 6, '导出操作日志', '', '', 3, 2, 'system:operlog:export', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (68, 1, '登录日志', '/system/loginlog', 'Key', 7, 1, 'system:loginlog:list', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (69, 68, '导出登录日志', '', '', 1, 2, 'system:loginlog:export', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    (66, 0, '任务运维', '/ops/tasks', 'Monitor', 30, 1, 'ops:task:read', 1, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- +statement
INSERT INTO sys_menu_api (sys_menu_id, sys_api_id)
VALUES
    (2, 1),
    (20, 3),
    (21, 2),
    (22, 3), (22, 4),
    (23, 5),
    (3, 6),
    (30, 8),
    (31, 7),
    (32, 8), (32, 9), (32, 11),
    (33, 10),
    (40, 13),
    (41, 12),
    (42, 13), (42, 14),
    (43, 15),
    (5, 20), (5, 35),
    (50, 22), (50, 24), (50, 25),
    (51, 21),
    (52, 23),
    (62, 30), (62, 31),
    (63, 32),
    (64, 33),
    (65, 34),
    (6, 26), (6, 27), (6, 41),
    (60, 28),
    (61, 29),
    (67, 42),
    (68, 43), (68, 44),
    (69, 45),
    (66, 39), (66, 40);

-- +statement
INSERT INTO sys_user_role (sys_user_id, sys_role_id)
SELECT u.id, r.id FROM sys_user u CROSS JOIN sys_role r
WHERE u.username = 'admin' AND r.code = 'admin';

-- +statement
-- Grant only the menus introduced by this bootstrap, including its buttons.
INSERT INTO sys_role_menu (sys_role_id, sys_menu_id)
SELECT r.id, m.id FROM sys_role r CROSS JOIN sys_menu m
WHERE r.code = 'admin'
  AND m.id IN (1, 2, 3, 4, 5, 6, 20, 21, 22, 23, 30, 31, 32, 33, 40, 41, 42, 43, 50, 51, 52, 60, 61, 62, 63, 64, 65, 66, 67, 68, 69);
