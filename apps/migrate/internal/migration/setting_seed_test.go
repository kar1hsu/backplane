package migration

import (
	"io"
	"testing"

	"github.com/kar1hsu/backplane/internal/model"
	"go.uber.org/zap"
)

func TestFreshInstallHasEmptySettingsAndDictionaries(t *testing.T) {
	db := setupSeedTest(t)
	if err := seedData(db, zap.NewNop().Sugar(), io.Discard, "test-password"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sys_config", "sys_dictionary", "sys_dictionary_item"} {
		catalogCount(t, db, "SELECT COUNT(*) FROM "+table, 0)
	}
	custom := model.SysConfig{Key: "site.name", Value: "Local Admin", Type: "string"}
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
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_config WHERE value = 'Local Admin'", 1)
}
