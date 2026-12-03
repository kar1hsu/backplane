package migration

import (
	"reflect"
	"strings"
	"testing"
)

func TestLegacyDictionaryChoicesPreserveStoredValues(t *testing.T) {
	for _, tc := range []struct {
		name, options, current string
		values, labels         []string
	}{
		{"strings", `["a","A","á"]`, "A", []string{"a", "A", "á"}, []string{"a", "A", "á"}},
		{"exact numbers", `[{"value":9007199254740993,"label":"整数"},{"value":1.00},{"value":1e3},{"value":false,"label":"关"}]`, "9007199254740993",
			[]string{"9007199254740993", "1.00", "1e3", "false"}, []string{"整数", "1.00", "1e3", "关"}},
		{"legacy float formatting", `[{"value":1000000,"label":"百万"},"other"]`, "1e+06", []string{"1e+06", "other"}, []string{"百万", "other"}},
		{"exact match wins", `[{"value":1.0,"label":"小数"},{"value":"1","label":"字符串"}]`, "1", []string{"1.0", "1"}, []string{"小数", "字符串"}},
		{"boolean", `[{"value":true,"label":"开"},{"value":false,"label":false}]`, "false", []string{"true", "false"}, []string{"开", "false"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			choices, err := legacyChoicesV4(tc.options, tc.current)
			if err != nil {
				t.Fatal(err)
			}
			var values, labels []string
			for i, choice := range choices {
				values = append(values, choice.Value)
				labels = append(labels, choice.Label)
				if !choice.Enabled || choice.Sort != i+1 {
					t.Fatalf("choice order or availability changed: %+v", choice)
				}
			}
			if !reflect.DeepEqual(values, tc.values) || !reflect.DeepEqual(labels, tc.labels) {
				t.Fatalf("converted values %v, labels %v", values, labels)
			}
		})
	}
}

func TestLegacyDictionaryChoicesRequireUnambiguousMapping(t *testing.T) {
	for _, tc := range []struct{ options, current string }{
		{`[{"value":9007199254740992},{"value":9007199254740993}]`, "9.007199254740992e+15"},
		{`["x","x"]`, "x"},
		{`["x"]`, "missing"},
		{`[" x "]`, " x "},
		{`[{"value":"x","label":""}]`, "x"},
		{`[{"value":null}]`, "null"},
		{`[1]`, "1"},
		{`["x\n"]`, "x\n"},
		{`[{"value":"x","label":"` + strings.Repeat("字", 65) + `"}]`, "x"},
		{`[]`, ""},
		{`null`, ""},
		{`["x"] garbage`, "x"},
	} {
		if _, err := legacyChoicesV4(tc.options, tc.current); err == nil {
			t.Errorf("silently converted %s with current value %q", tc.options, tc.current)
		}
	}
}

func TestConfigDictionaryUpgradePreservesDataAndCustomDictionaries(t *testing.T) {
	db := setupSeedTest(t)
	catalogExec(t, db, `INSERT INTO sys_dictionary (id,code,name,description,enabled) VALUES
		(80,'config.legacy_3','User-owned','Custom metadata',false),
		(81,'existing','Bound dictionary','',true)`)
	catalogExec(t, db, `INSERT INTO sys_config (id,key,name,value,type,options,enabled,editable,builtin,revision,created_at,updated_at,deleted_at,dictionary_id) VALUES
		(1,'legacy.valid','Original name','1e+06','select','[{"value":1000000,"label":"百万"}]',false,false,true,7,'2020-01-01','2021-01-01',NULL,NULL),
		(2,'legacy.invalid','Unresolved','missing','select','["a"]',true,true,false,4,'2020-01-01','2021-01-01',NULL,NULL),
		(3,'legacy.collision','Collision','a','select','["a"]',true,true,false,2,'2020-01-01','2021-01-01',NULL,NULL),
		(4,'legacy.deleted','Deleted','a','select','["a"]',true,true,false,1,'2020-01-01','2021-01-01','2022-01-01',NULL),
		(5,'legacy.bound','Bound','a','select','["a"]',true,true,false,3,'2020-01-01','2021-01-01',NULL,81)`)
	for range 2 {
		applyCatalogData(t, db)
	}
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE id=1 AND name='Original name' AND value='1e+06'
		AND options='[{"value":1000000,"label":"百万"}]' AND enabled=false AND editable=false AND builtin=true
		AND revision=7 AND created_at='2020-01-01' AND updated_at='2021-01-01' AND dictionary_id IS NOT NULL`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary_item i JOIN sys_config c ON c.dictionary_id=i.dictionary_id
		WHERE c.id=1 AND i.value='1e+06' AND i.label='百万' AND i.enabled=true`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE id IN (2,3,4) AND dictionary_id IS NULL`, 3)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE id=2 AND value='missing' AND options='["a"]' AND revision=4`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE id=5 AND dictionary_id=81 AND revision=3`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary WHERE id=80 AND name='User-owned' AND description='Custom metadata' AND enabled=false`, 1)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary`, 3)
	catalogCount(t, db, `SELECT COUNT(*) FROM backplane_schema_migrations WHERE stage='data' AND version=4 AND name='0004_config_dictionaries.go'`, 1)
}

func TestConfigDictionaryUpgradeRollsBackAndRetries(t *testing.T) {
	db := setupSeedTest(t)
	catalogExec(t, db, `INSERT INTO sys_config (key,name,value,type,options) VALUES
		('first','First','ok','select','["ok"]'), ('second','Second','reject','select','["reject"]')`)
	catalogExec(t, db, `CREATE TRIGGER reject_item BEFORE INSERT ON sys_dictionary_item WHEN NEW.value='reject'
		BEGIN SELECT RAISE(ABORT, 'simulated insert failure'); END`)
	if err := applySQLMigrations(db, "data"); err == nil || !strings.Contains(err.Error(), "0004_config_dictionaries.go") {
		t.Fatalf("expected conversion failure, got %v", err)
	}
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE dictionary_id IS NOT NULL`, 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary`, 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary_item`, 0)
	catalogCount(t, db, `SELECT COUNT(*) FROM backplane_schema_migrations WHERE stage='data' AND version=4`, 0)
	catalogExec(t, db, `DROP TRIGGER reject_item`)
	for range 2 {
		applyCatalogData(t, db)
	}
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_config WHERE dictionary_id IS NOT NULL`, 2)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary`, 2)
	catalogCount(t, db, `SELECT COUNT(*) FROM sys_dictionary_item`, 2)
	catalogExec(t, db, `UPDATE backplane_schema_migrations SET checksum='changed' WHERE stage='data' AND version=4`)
	if err := applySQLMigrations(db, "data"); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("changed conversion checksum accepted: %v", err)
	}
}
