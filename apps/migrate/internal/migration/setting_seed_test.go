package migration

import (
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
)

func TestRuntimeSettingsSQLSeedsEmptyDatabaseAndPreservesEdits(t *testing.T) {
	db := setupSeedTest(t)
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
	var settings []model.SysConfig
	if err := db.Order("id").Find(&settings).Error; err != nil {
		t.Fatal(err)
	}
	if len(settings) != 12 {
		t.Fatalf("seeded %d settings, want 12", len(settings))
	}
	groups := map[string]int{}
	for _, s := range settings {
		groups[s.Group]++
		if !s.Editable || !s.Builtin || !s.Enabled || s.Revision != 1 || s.Name == "" || s.Type == "" || s.CreatedAt.IsZero() || s.UpdatedAt.IsZero() {
			t.Fatalf("incomplete seed metadata for %q: %+v", s.Key, s)
		}
	}
	if len(groups) != 4 || groups["站点"] != 6 || groups["用户"] != 2 || groups["安全"] != 3 || groups["日志"] != 1 {
		t.Fatalf("unexpected group counts: %v", groups)
	}
	first, last := settings[0], settings[len(settings)-1]
	if first.Key != "site.name" || first.Name != "站点名称" || first.Value != "Backplane Admin" ||
		last.Key != "log.operation_retain_days" || last.Type != "int" || last.Value != "30" {
		t.Fatalf("unexpected first/last seed: %+v, %+v", first, last)
	}

	changes := map[string]any{"group": "custom", "value": "Local Admin", "editable": false, "enabled": false, "revision": 9}
	if err := db.Model(&first).Updates(changes).Error; err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
	var after model.SysConfig
	if err := db.First(&after, first.ID).Error; err != nil {
		t.Fatal(err)
	}
	if after.Group != "custom" || after.Value != "Local Admin" || after.Editable || after.Enabled || after.Revision != 9 {
		t.Fatalf("repeat changed administrator edits: %+v", after)
	}
}
