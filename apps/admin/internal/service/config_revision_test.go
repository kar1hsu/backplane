package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
	"gorm.io/gorm"
)

func TestConfigLifecycleAndRuntimeReads(t *testing.T) {
	f := setupServiceFixture(t)
	svc, ctx := f.configs, t.Context()
	const key = "checkout.label"
	disabled := CreateConfigRequest{Key: key, Name: "标题", Value: "draft", Enabled: ptr(false)}
	if err := svc.Create(ctx, &disabled); err != nil {
		t.Fatal(err)
	}
	record, err := svc.repo.GetByKey(ctx, key)
	if err != nil || record.Enabled || record.Revision != 1 {
		t.Fatalf("created setting = %+v, error %v", record, err)
	}
	reader := setting.NewReader(f.db, svc.cache)
	if got := reader.Get(ctx, key); got != "" {
		t.Fatalf("disabled setting resolved to %q", got)
	}
	change := UpdateConfigRequest{Name: "标题", Value: "live", Enabled: ptr(true), Revision: &record.Revision}
	if err := svc.Update(ctx, record.ID, &change); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, key); got != "live" {
		t.Fatalf("enabled setting resolved to %q", got)
	}
	if err := svc.Update(ctx, record.ID, &change); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("stale edit returned %v", err)
	}
	if err := svc.Delete(ctx, record.ID, ptr(uint64(2))); err == nil {
		t.Fatal("deleted an enabled setting")
	}
	change.Revision, change.Enabled = ptr(uint64(2)), ptr(false)
	if err := svc.Update(ctx, record.ID, &change); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, record.ID, change.Revision); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("stale delete returned %v", err)
	}
	if err := svc.Refresh(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, key); got != "" {
		t.Fatalf("refresh republished disabled setting %q", got)
	}
	if _, hit := svc.cache.Get(key); hit {
		t.Fatal("disabled setting is present in Redis")
	}
	if err := svc.Delete(ctx, record.ID, ptr(uint64(3))); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.repo.GetByKey(ctx, key); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("lookup after delete returned %v", err)
	}
	if err := svc.Create(ctx, &disabled); err != nil {
		t.Fatalf("reuse deleted custom key: %v", err)
	}
}

func TestLegacyReadOnlyConfigCanConfirmItsFirstDictionary(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	record := model.SysConfig{Key: "legacy.pending", Name: "Pending", Type: "select", Value: "preserved", Options: "invalid legacy JSON", Builtin: true}
	if err := f.db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&record).Updates(map[string]any{"enabled": false, "editable": false}).Error; err != nil {
		t.Fatal(err)
	}
	dictionary := model.SysDictionary{Code: "confirmed", Name: "Confirmed", Enabled: true,
		Items: []model.SysDictionaryItem{{Value: "preserved", Label: "Original", Enabled: true}, {Value: "changed", Label: "Changed", Enabled: true}}}
	if err := f.db.Create(&dictionary).Error; err != nil {
		t.Fatal(err)
	}
	update := UpdateConfigRequest{Name: "Confirmed", Value: "changed", DictionaryID: &dictionary.ID, Enabled: ptr(false)}
	if err := f.configs.Update(ctx, record.ID, &update); err == nil {
		t.Fatal("changed a read-only legacy value during its first dictionary binding")
	}
	update.Value = record.Value
	if err := f.configs.Update(ctx, record.ID, &update); err != nil {
		t.Fatalf("confirm dictionary for a disabled built-in legacy setting: %v", err)
	}
	stored, err := f.configs.repo.GetByID(ctx, record.ID)
	if err != nil || stored.DictionaryID == nil || *stored.DictionaryID != dictionary.ID || stored.Enabled || stored.Editable || stored.Options != record.Options || stored.Value != record.Value {
		t.Fatalf("confirmed record = %+v, error %v", stored, err)
	}
	update.DictionaryID = ptr(dictionary.ID + 1)
	if err := f.configs.Update(ctx, record.ID, &update); err == nil {
		t.Fatal("replaced an already bound built-in dictionary")
	}
}

func TestBatchConfigConflictRollsBackAllValuesAndCache(t *testing.T) {
	svc, ctx := setupServiceFixture(t).configs, t.Context()
	for _, key := range []string{"prices.low", "prices.high"} {
		if err := svc.Create(ctx, &CreateConfigRequest{Name: key, Key: key, Type: "int", Value: "10"}); err != nil {
			t.Fatal(err)
		}
	}
	// A legacy client can omit the revision. Its commit invalidates the open form.
	if err := svc.BatchUpdate(ctx, []ConfigItem{{Key: "prices.high", Value: "20"}}); err != nil {
		t.Fatal(err)
	}
	first := ConfigItem{Key: "prices.low", Value: "5", Revision: ptr(uint64(1))}
	stale := ConfigItem{Key: "prices.high", Value: "30", Revision: ptr(uint64(1))}
	if err := svc.BatchUpdate(ctx, []ConfigItem{first, stale}); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("stale batch returned %v", err)
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{first, first}); err == nil {
		t.Fatal("batch accepted the same key twice")
	}
	for _, want := range []struct {
		key, value string
		revision   uint64
	}{{"prices.low", "10", 1}, {"prices.high", "20", 2}} {
		record, err := svc.repo.GetByKey(ctx, want.key)
		if err != nil || record.Value != want.value || record.Revision != want.revision {
			t.Fatalf("%s after rollback = %+v, error %v", want.key, record, err)
		}
		if value, hit := svc.cache.Get(want.key); !hit || value != want.value {
			t.Fatalf("%s in cache after rollback = %q, present %v", want.key, value, hit)
		}
	}
}

func TestConfigDefinitionsAndLegacyMetadataEdits(t *testing.T) {
	f := setupServiceFixture(t)
	svc, ctx := f.configs, t.Context()
	bad := []CreateConfigRequest{
		{Key: "Bad.Key", Name: "Title"},
		{Key: "title", Name: " "},
		{Key: "title", Name: "Title", Group: strings.Repeat("组", 65)},
		{Key: "title", Name: "Title", Value: strings.Repeat("x", 4097)},
		{Key: "title", Name: "Title", Type: "float", Value: "NaN"},
		{Key: "title", Name: "Title", Type: "select", Value: "a"},
		{Key: "title", Name: "Title", DictionaryID: ptr(uint(1))},
	}
	for _, req := range bad {
		if err := svc.Create(ctx, &req); err == nil {
			t.Fatalf("invalid configuration accepted: %+v", req)
		}
	}
	req := CreateConfigRequest{Key: "site.title", Name: "Title", Value: "A", Type: "string"}
	if err := svc.Create(ctx, &req); err != nil {
		t.Fatal(err)
	}
	if err := svc.Create(ctx, &req); err == nil {
		t.Fatal("accepted duplicate config key")
	}
	c, err := svc.repo.GetByKey(ctx, req.Key)
	if err != nil {
		t.Fatal(err)
	}
	edit := UpdateConfigRequest{Name: req.Name, Value: req.Value, Key: ptr("other")}
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed a stable key")
	}
	edit.Key, edit.Type = nil, "select"
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed an existing type")
	}

	legacy := model.SysConfig{Key: "OLD-Key", Name: "旧配置", Value: "1", Type: "bool", Builtin: true}
	f.mustCreate(t, &legacy)
	meta := UpdateConfigRequest{Name: "可辨识的名称", Value: "1"}
	if err := svc.Update(ctx, legacy.ID, &meta); err != nil {
		t.Fatalf("metadata-only edit rejected a historical stored key or value: %v", err)
	}
	meta.Enabled = ptr(false)
	if err := svc.Update(ctx, legacy.ID, &meta); err == nil {
		t.Fatal("disabled a built-in setting")
	}
}

func TestSelectUsesEnabledDictionaryItems(t *testing.T) {
	f := setupServiceFixture(t)
	svc, ctx := f.configs, t.Context()
	d := model.SysDictionary{Code: "languages", Name: "语言", Enabled: true, Items: []model.SysDictionaryItem{
		{Value: "zh", Label: "中文", Enabled: true, Sort: 2},
		{Value: "en", Label: "英语", Enabled: true, Sort: 1},
		{Value: "de", Label: "德语"},
	}}
	other := model.SysDictionary{Code: "other", Name: "Other", Enabled: false, Items: []model.SysDictionaryItem{
		{Value: "de", Label: "Deutsch", Enabled: true},
	}}
	f.mustCreate(t, &d)
	f.mustCreate(t, &other)
	choices, err := svc.Dictionaries(ctx)
	if err != nil || len(choices) != 1 || choices[0].ID != d.ID || len(choices[0].Items) != 2 ||
		choices[0].Items[0].Value != "en" || choices[0].Items[1].Label != "中文" {
		t.Fatalf("dictionary choices = %+v, %v", choices, err)
	}

	req := CreateConfigRequest{Key: "site.language", Name: "语言", Type: "select", DictionaryID: &d.ID}
	for _, invalid := range []string{"", "not-listed", "de", "ZH"} {
		req.Value = invalid
		if err := svc.Create(ctx, &req); err == nil {
			t.Errorf("created selection %q", invalid)
		}
	}
	req.Value = "zh"
	if err := svc.Create(ctx, &req); err != nil {
		t.Fatal(err)
	}
	c, err := svc.repo.GetByKey(ctx, req.Key)
	if err != nil || c.DictionaryID == nil || *c.DictionaryID != d.ID {
		t.Fatalf("stored config %+v, %v", c, err)
	}
	edit := UpdateConfigRequest{Name: req.Name, Value: "de", DictionaryID: &other.ID}
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("rebound to disabled dictionary")
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{Key: c.Key, Value: "de"}}); err == nil {
		t.Fatal("batch selected a disabled item")
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{Key: c.Key, Value: "en"}}); err != nil {
		t.Fatal(err)
	}
	if got, ok := svc.cache.Get(c.Key); !ok || got != "en" {
		t.Fatalf("cached selection = %q, present %v", got, ok)
	}
	if err := f.db.Model(&other).Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(ctx, c.ID, &edit); err != nil {
		t.Fatalf("rebind: %v", err)
	}
	if err := f.db.Model(&other).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("saved an active setting with a retired choice")
	}
	edit.Enabled = ptr(false)
	if err := svc.Update(ctx, c.ID, &edit); err != nil {
		t.Fatalf("retire obsolete selection: %v", err)
	}
}
