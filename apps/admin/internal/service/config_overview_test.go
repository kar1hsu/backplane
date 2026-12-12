package service

import (
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
)

func TestConfigTemplatesAreOptionalAndCreateOrdinarySettings(t *testing.T) {
	ctx, svc := t.Context(), setupServiceFixture(t).configs
	want := map[string]string{
		setting.SiteNameKey: "Backplane Admin", setting.ResourceDomainKey: "",
		setting.LoginFailLimitKey: "5", setting.LoginLockMinutesKey: "15",
		setting.PasswordMinLengthKey: "6", setting.OperationLogRetainDaysKey: "0",
	}
	overview, err := svc.Overview(ctx, "")
	if err != nil || overview.List == nil || len(overview.List) != 0 || len(overview.Templates) != len(want) {
		t.Fatalf("fresh overview = %+v, %v", overview, err)
	}
	for _, template := range overview.Templates {
		value, ok := want[template.Key]
		if !ok || template.DefaultValue != value || template.Fallback == "" || template.Service == "" ||
			template.EffectiveAt == "" || template.Remark == "" || template.CacheStatus != "synced" {
			t.Fatalf("unexpected template: %+v", template)
		}
		delete(want, template.Key)
		err := svc.Create(ctx, &CreateConfigRequest{
			Key: template.Key, Name: template.Name, Type: template.Type, Value: template.DefaultValue,
			Group: template.Group, Remark: template.Remark,
		})
		if err != nil {
			t.Fatalf("create %s: %v", template.Key, err)
		}
	}
	overview, err = svc.Overview(ctx, "")
	if err != nil || !overview.CacheAvailable || overview.OrphanCount != 0 || len(overview.List) != 6 {
		t.Fatalf("populated overview = %+v, %v", overview, err)
	}
	for _, row := range overview.List {
		if row.Builtin || !row.Editable || row.CacheStatus != "synced" {
			t.Fatalf("template created an unexpected record: %+v", row)
		}
	}
}

func TestConfigOverviewComparesPresenceAndValue(t *testing.T) {
	f := setupServiceFixture(t)
	ctx, svc := t.Context(), f.configs
	for _, row := range []model.SysConfig{
		{Key: "empty", Enabled: true, Group: "sample"},
		{Key: "missing", Enabled: true, Group: "sample"},
		{Key: "inactive"},
		{Key: "retired"},
		{Key: setting.SiteNameKey, Enabled: true, Value: "new"},
	} {
		f.mustCreate(t, &row)
	}
	for key, value := range map[string]string{
		"empty": "", "retired": "", setting.SiteNameKey: "old", setting.PasswordMinLengthKey: "8",
	} {
		if err := svc.cache.Set(key, value); err != nil {
			t.Fatal(err)
		}
	}
	overview, err := svc.Overview(ctx, "")
	want := map[string]string{
		"empty": "synced", "missing": "pending", "inactive": "synced", "retired": "pending", setting.SiteNameKey: "pending",
	}
	if err != nil || len(overview.List) != len(want) || overview.OrphanCount != 1 {
		t.Fatalf("overview = %+v, %v", overview, err)
	}
	for _, row := range overview.List {
		if row.CacheStatus != want[row.Key] {
			t.Errorf("%s state %s, want %s", row.Key, row.CacheStatus, want[row.Key])
		}
	}
	for _, template := range overview.Templates {
		if (template.Key == setting.SiteNameKey || template.Key == setting.PasswordMinLengthKey) && template.CacheStatus != "pending" {
			t.Errorf("stale template state: %+v", template)
		}
	}
	group, err := svc.Overview(ctx, "sample")
	if err != nil || len(group.List) != 2 || group.OrphanCount != 1 {
		t.Fatalf("filtered overview = %+v, %v", group, err)
	}
}
