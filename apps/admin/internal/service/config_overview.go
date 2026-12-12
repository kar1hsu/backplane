package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
)

// Templates describe the settings consumed by the application. They are not
// database rows and never turn a user-created setting into a protected record.
type ConfigTemplate struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Group        string `json:"group"`
	Type         string `json:"type"`
	DefaultValue string `json:"default_value"`
	Fallback     string `json:"fallback"`
	Service      string `json:"service"`
	EffectiveAt  string `json:"effective_at"`
	Remark       string `json:"remark"`
	CacheStatus  string `json:"cache_status"`
}

func configTemplates() []ConfigTemplate {
	return []ConfigTemplate{
		{
			Key: setting.SiteNameKey, Name: "后台站点名称", Group: "站点", Type: "string", Service: "Admin",
			DefaultValue: "Backplane Admin", Fallback: "Backplane Admin", EffectiveAt: "重新加载后台页面后生效",
			Remark: "用于登录页、侧边栏和浏览器标题。留空时使用默认名称。",
		},
		{
			Key: setting.ResourceDomainKey, Name: "资源域名", Group: "站点", Type: "string", Service: "API",
			Fallback: "资源域名为空", EffectiveAt: "下次上传成功时生效",
			Remark: "上传接口返回的资源域名，建议包含 https:// 前缀。此项不会开启上传功能。",
		},
		{
			Key: setting.LoginFailLimitKey, Name: "登录失败次数上限", Group: "登录", Type: "int", Service: "Admin",
			DefaultValue: strconv.Itoa(defaultLoginFailLimit), Fallback: fmt.Sprintf("%d 次", defaultLoginFailLimit),
			EffectiveAt: "下次登录时生效", Remark: "限制同一账号在同一 IP 的失败次数。填写正整数，非正值使用默认上限。",
		},
		{
			Key: setting.LoginLockMinutesKey, Name: "登录锁定时长", Group: "登录", Type: "int", Service: "Admin",
			DefaultValue: strconv.Itoa(defaultLoginLockMinutes), Fallback: fmt.Sprintf("%d 分钟", defaultLoginLockMinutes),
			EffectiveAt: "下次登录时按新时长计时", Remark: "按分钟填写正整数。再次尝试会重新计时，非正值使用默认时长。",
		},
		{
			Key: setting.PasswordMinLengthKey, Name: "密码最小长度", Group: "登录", Type: "int", Service: "Admin",
			DefaultValue: strconv.Itoa(minPasswordFloor), Fallback: fmt.Sprintf("%d 个字符", minPasswordFloor),
			EffectiveAt: "下次创建用户或修改密码时生效",
			Remark:      fmt.Sprintf("可设置 %d–%d 个字符。密码总长度不能超过 %d 字节，已有密码不受影响。", minPasswordFloor, maxPasswordBytes, maxPasswordBytes),
		},
		{
			Key: setting.OperationLogRetainDaysKey, Name: "操作日志保留天数", Group: "日志", Type: "int", Service: "Worker",
			DefaultValue: "0", Fallback: "跳过自动清理", EffectiveAt: "下次清理任务执行时直接读取数据库",
			Remark: fmt.Sprintf("填写 0–%d 天。0 关闭自动清理，正数会永久删除超过保留天数的操作日志。", setting.MaxOperationLogRetainDays),
		},
	}
}

type ConfigOverviewRow struct {
	model.SysConfig
	CacheStatus string `json:"cache_status"`
}

type ConfigOverview struct {
	List           []ConfigOverviewRow `json:"list"`
	Templates      []ConfigTemplate    `json:"templates"`
	CacheAvailable bool                `json:"cache_available"`
	OrphanCount    int                 `json:"orphan_count"`
}

// Overview compares one DB read and one Redis hash read. Failure to inspect
// Redis must not hide the database rows or turn unknown states into misses.
func (s *ConfigService) Overview(ctx context.Context, group string) (*ConfigOverview, error) {
	rows, err := s.List(ctx, "")
	if err != nil {
		return nil, err
	}
	cached, cacheErr := s.cache.Snapshot(ctx)
	result := &ConfigOverview{
		List: make([]ConfigOverviewRow, 0, len(rows)), Templates: configTemplates(),
		CacheAvailable: cacheErr == nil,
	}
	status := func(row model.SysConfig) string {
		if cacheErr != nil {
			return "unknown"
		}
		value, found := cached[row.Key]
		if found != row.Enabled || (found && value != row.Value) {
			return "pending"
		}
		return "synced"
	}
	if result.CacheAvailable {
		result.OrphanCount = len(cached)
	}
	// Compute all statuses before filtering so other groups never count as orphans.
	builtins := make(map[string]*ConfigTemplate, len(result.Templates))
	for i := range result.Templates {
		t := &result.Templates[i]
		t.CacheStatus = status(model.SysConfig{Key: t.Key})
		builtins[t.Key] = t
	}
	for _, row := range rows {
		if _, found := cached[row.Key]; result.CacheAvailable && found {
			result.OrphanCount--
		}
		state := status(row)
		if t := builtins[row.Key]; t != nil {
			t.CacheStatus = state
		}
		if group == "" || group == row.Group {
			result.List = append(result.List, ConfigOverviewRow{SysConfig: row, CacheStatus: state})
		}
	}
	return result, nil
}
