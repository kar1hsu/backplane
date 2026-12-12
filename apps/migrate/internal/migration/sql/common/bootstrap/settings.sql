-- Built-in settings are editable. The application protects them from deletion and deactivation.
INSERT INTO sys_config ("group", "key", name, type, value, enabled, editable, builtin, sort, remark, created_at, updated_at)
VALUES
    ('站点', 'site.name', '后台站点名称', 'string', 'Backplane Admin', TRUE, TRUE, TRUE, 10,
     '用于登录页、侧边栏和浏览器标题。保存后重新加载页面生效，留空使用默认名称。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('站点', 'site.resource_domain', '资源域名', 'string', '', TRUE, TRUE, TRUE, 20,
     '填写带协议的域名，如 https://cdn.example.com。上传地址已有域名时优先使用原地址，留空时使用上传请求的协议和主机。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('登录', 'security.login_fail_limit', '登录失败次数上限', 'int', '5', TRUE, TRUE, TRUE, 30,
     '同一账号在同一 IP 下的登录失败次数上限。填写正整数，非正值使用默认上限。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('登录', 'security.login_lock_minutes', '登录锁定时长', 'int', '15', TRUE, TRUE, TRUE, 40,
     '达到登录失败上限后的锁定时长，单位为分钟。填写正整数，非正值使用默认时长。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('登录', 'security.password_min_length', '密码最小长度', 'int', '6', TRUE, TRUE, TRUE, 50,
     '创建用户或修改密码时生效，已有密码不受影响。可设置 6–72 个字符，密码总长度不能超过 72 字节。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
    ('日志', 'log.operation_retain_days', '操作日志保留天数', 'int', '0', TRUE, TRUE, TRUE, 60,
     '填写 0–3650 天。0 关闭自动清理，正数会在下次清理任务执行时永久删除超过保留天数的操作日志。', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
