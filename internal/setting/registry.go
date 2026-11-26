package setting

import "github.com/kar1hsu/backplane/internal/model"

const (
	ResourceDomainKey    = "site.resource_domain"
	LoginFailLimitKey    = "security.login_fail_limit"
	LoginLockMinutesKey  = "security.login_lock_minutes"
	PasswordMinLengthKey = "security.password_min_length"
)

// The migration command seeds missing registry entries. Admins can edit them in the UI.
var registry = []model.SysConfig{
	{Group: "站点", Key: "site.name", Name: "站点名称", Type: "string", Value: "Backplane Admin", IsPublic: true, Remark: "登录页 / 浏览器标题"},
	{Group: "站点", Key: "site.logo", Name: "站点 Logo", Type: "string", Value: "", IsPublic: true, Remark: "Logo 图片 URL"},
	{Group: "站点", Key: ResourceDomainKey, Name: "资源域名", Type: "string", Value: "", IsPublic: true, Remark: "静态资源域名，如 https://cdn.example.com；留空使用当前域名"},
	{Group: "站点", Key: "site.description", Name: "站点描述", Type: "text", Value: "后台管理系统", IsPublic: true},
	{Group: "站点", Key: "site.copyright", Name: "版权信息", Type: "string", Value: "", IsPublic: true},
	{Group: "站点", Key: "site.icp", Name: "ICP 备案号", Type: "string", Value: "", IsPublic: true},

	{Group: "用户", Key: "user.allow_register", Name: "允许注册", Type: "bool", Value: "false", Remark: "是否开放自助注册"},
	{Group: "用户", Key: "user.default_role", Name: "默认角色编码", Type: "string", Value: "", Remark: "注册用户默认角色"},

	{Group: "安全", Key: LoginFailLimitKey, Name: "登录失败锁定次数", Type: "int", Value: "5", Remark: "同一用户名 + IP 在锁定时长内允许的登录尝试次数"},
	{Group: "安全", Key: LoginLockMinutesKey, Name: "锁定时长(分钟)", Type: "int", Value: "15"},
	{Group: "安全", Key: PasswordMinLengthKey, Name: "密码最小长度", Type: "int", Value: "6", Remark: "创建用户、修改密码时生效，不低于 6"},

	{Group: "日志", Key: "log.operation_retain_days", Name: "操作日志保留天数", Type: "int", Value: "30", Remark: "留存清理任务读取此值，0 表示不清理"},
}

// defaultValue returns the compiled-in default for key, or "" if unknown.
func defaultValue(key string) string {
	for i := range registry {
		if registry[i].Key == key {
			return registry[i].Value
		}
	}
	return ""
}

// Defaults returns independent seed rows for the migration command. Assigning
// IDs during an insert must not mutate the application's fallback registry.
func Defaults() []model.SysConfig {
	rows := make([]model.SysConfig, len(registry))
	copy(rows, registry)
	for i := range rows {
		rows[i].Editable = true
		rows[i].Builtin = true
	}
	return rows
}
