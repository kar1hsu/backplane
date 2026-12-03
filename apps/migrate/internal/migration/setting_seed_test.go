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
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sys_config", "sys_dictionary", "sys_dictionary_item"} {
		catalogCount(t, db, "SELECT COUNT(*) FROM "+table, 0)
	}
	if !db.Migrator().HasColumn("sys_config", "options") || !db.Migrator().HasColumn("sys_config", "dictionary_id") {
		t.Fatal("settings schema must retain legacy options and support dictionary binding")
	}
	custom := model.SysConfig{Key: "site.name", Value: "Local Admin", Type: "string"}
	if err := db.Create(&custom).Error; err != nil {
		t.Fatal(err)
	}
	dictionary := model.SysDictionary{Code: "custom", Name: "自定义", Items: []model.SysDictionaryItem{{Value: "x", Label: "X"}}}
	if err := db.Create(&dictionary).Error; err != nil {
		t.Fatal(err)
	}
	// An existing installation may have recorded the former seed file.
	const previousSeed = "333a08d6054ca854e9afc69ef554128ffbcc632d779805464a4b36f7eb93dabe"
	if err := db.Exec("UPDATE backplane_schema_migrations SET checksum = ? WHERE stage = 'data' AND version = 3", previousSeed).Error; err != nil {
		t.Fatal(err)
	}
	if err := applySQLMigrations(db, "data"); err != nil {
		t.Fatal(err)
	}
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_dictionary WHERE code = 'custom'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_dictionary_item WHERE label = 'X'", 1)
	catalogCount(t, db, "SELECT COUNT(*) FROM sys_config WHERE value = 'Local Admin'", 1)
}
