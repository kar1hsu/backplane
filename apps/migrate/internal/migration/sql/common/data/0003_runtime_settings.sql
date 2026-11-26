-- Existing keys include soft-deleted rows. Preserve their values, metadata and deletion state.
INSERT INTO sys_config ("group", "key", name, type, value, remark, options, sort,
                        editable, builtin, enabled, revision, created_at, updated_at)
SELECT s.section, s.setting_key, s.name, s.kind, s.setting_value, s.remark, '', 0,
       TRUE, TRUE, TRUE, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM (
    SELECT 1 AS seed_order, '站点' AS section, 'site.name' AS setting_key, '站点名称' AS name,
           'string' AS kind, 'Backplane Admin' AS setting_value, '登录页 / 浏览器标题' AS remark
    UNION ALL SELECT 2,  '站点', 'site.logo',                    '站点 Logo',        'string', '',             'Logo 图片 URL'
    UNION ALL SELECT 3,  '站点', 'site.resource_domain',         '资源域名',         'string', '',             '静态资源域名，如 https://cdn.example.com；留空使用当前域名'
    UNION ALL SELECT 4,  '站点', 'site.description',             '站点描述',         'text',   '后台管理系统', ''
    UNION ALL SELECT 5,  '站点', 'site.copyright',               '版权信息',         'string', '',             ''
    UNION ALL SELECT 6,  '站点', 'site.icp',                     'ICP 备案号',       'string', '',             ''
    UNION ALL SELECT 7,  '用户', 'user.allow_register',          '允许注册',         'bool',   'false',        '是否开放自助注册'
    UNION ALL SELECT 8,  '用户', 'user.default_role',            '默认角色编码',     'string', '',             '注册用户默认角色'
    UNION ALL SELECT 9,  '安全', 'security.login_fail_limit',    '登录失败锁定次数', 'int',    '5',            '同一用户名 + IP 在锁定时长内允许的登录尝试次数'
    UNION ALL SELECT 10, '安全', 'security.login_lock_minutes',  '锁定时长(分钟)',   'int',    '15',           ''
    UNION ALL SELECT 11, '安全', 'security.password_min_length', '密码最小长度',     'int',    '6',            '创建用户、修改密码时生效，不低于 6'
    UNION ALL SELECT 12, '日志', 'log.operation_retain_days',    '操作日志保留天数', 'int',    '30',           '留存清理任务读取此值，0 表示不清理'
) AS s
WHERE NOT EXISTS (SELECT 1 FROM sys_config c WHERE c."key" = s.setting_key)
ORDER BY s.seed_order;
