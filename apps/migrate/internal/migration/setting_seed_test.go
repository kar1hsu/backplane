package migration

import (
	"io"
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
	"go.uber.org/zap"
)

func TestBootstrapSettingsAndEmptyDictionaries(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "test-password"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sys_dictionary", "sys_dictionary_item"} {
		catalogCount(t, db, "SELECT COUNT(*) FROM "+table, 0)
	}
	want := []struct{ key, typ, value string }{
		{setting.SiteNameKey, "string", "Backplane Admin"},
		{setting.ResourceDomainKey, "string", ""},
		{setting.LoginFailLimitKey, "int", "5"},
		{setting.LoginLockMinutesKey, "int", "15"},
		{setting.PasswordMinLengthKey, "int", "6"},
		{setting.OperationLogRetainDaysKey, "int", "0"},
	}
	var rows []model.SysConfig
	if err := db.Order("sort, id").Find(&rows).Error; err != nil || len(rows) != len(want) {
		t.Fatalf("initial settings = %+v, error = %v", rows, err)
	}
	for i, row := range rows {
		if row.Key != want[i].key || row.Type != want[i].typ || row.Value != want[i].value ||
			!row.Builtin || !row.Enabled || !row.Editable || row.Revision != 1 || row.DictionaryID != nil ||
			row.Group == "" || row.Name == "" || row.Remark == "" || row.CreatedAt.IsZero() || row.UpdatedAt.IsZero() {
			t.Errorf("unexpected initial setting: %+v", row)
		}
	}

	// The next migrate run must not restore defaults, overwrite custom rows
	// or recreate settings on a previously initialized database.
	catalogExec(t, db, `UPDATE sys_config SET value = 'Local Admin', revision = 2 WHERE "key" = 'site.name'`)
	catalogExec(t, db, `DELETE FROM sys_config WHERE "key" = 'site.resource_domain'`)
	custom := model.SysConfig{Key: "custom.title", Value: "My title", Type: "string", Enabled: true}
	if err := db.Create(&custom).Error; err != nil {
		t.Fatal(err)
	}
	dictionary := model.SysDictionary{Code: "custom", Name: "自定义", Items: []model.SysDictionaryItem{{Value: "x", Label: "X"}}}
	if err := db.Create(&dictionary).Error; err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db); err != nil {
		t.Fatal(err)
	}
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "different-password"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_dictionary WHERE code = 'custom'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_dictionary_item WHERE label = 'X'", 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE "key" = 'site.name' AND value = 'Local Admin' AND revision = 2`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE "key" = 'site.resource_domain'`, 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE "key" = 'custom.title' AND value = 'My title' AND NOT builtin`, 1)
}
