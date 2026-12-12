package service

import (
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
)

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
	group, err := svc.Overview(ctx, "sample")
	if err != nil || len(group.List) != 2 || group.OrphanCount != 1 {
		t.Fatalf("filtered overview = %+v, %v", group, err)
	}
}
