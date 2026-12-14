package service

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kar1hsu/backplane/apps/admin/internal/audit"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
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
	change := UpdateConfigRequest{Name: "标题", Value: "live", Enabled: ptr(true), Revision: record.Revision}
	if err := svc.Update(ctx, record.ID, &change); err != nil {
		t.Fatal(err)
	}
	if got := reader.Get(ctx, key); got != "live" {
		t.Fatalf("enabled setting resolved to %q", got)
	}
	if err := svc.Update(ctx, record.ID, &change); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("stale edit returned %v", err)
	}
	if err := svc.Delete(ctx, record.ID, 2); err == nil {
		t.Fatal("deleted an enabled setting")
	}
	change.Revision, change.Enabled = 2, ptr(false)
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
	if err := svc.Delete(ctx, record.ID, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.repo.GetByKey(ctx, key); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("lookup after delete returned %v", err)
	}
	if err := svc.Create(ctx, &disabled); err != nil {
		t.Fatalf("reuse deleted custom key: %v", err)
	}
}

func TestBuiltinReadOnlyConfigAllowsMetadataEdits(t *testing.T) {
	f := setupServiceFixture(t)
	ctx := t.Context()
	dictionary := model.SysDictionary{Code: "choices", Name: "Choices", Enabled: true, Items: []model.SysDictionaryItem{
		{Value: "original", Label: "Original", Enabled: true}, {Value: "changed", Label: "Changed", Enabled: true},
	}}
	f.mustCreate(t, &dictionary)
	other := model.SysDictionary{Code: "other", Name: "Other", Enabled: true, Items: []model.SysDictionaryItem{{Value: "original", Label: "Original", Enabled: true}}}
	f.mustCreate(t, &other)
	record := model.SysConfig{Key: "builtin.choice", Name: "Choice", Type: "select", Value: "original",
		DictionaryID: &dictionary.ID, Enabled: true, Builtin: true}
	f.mustCreate(t, &record)
	if err := f.db.Model(&record).Update("editable", false).Error; err != nil {
		t.Fatal(err)
	}
	update := UpdateConfigRequest{Name: "Updated", Value: "changed", Revision: record.Revision}
	if err := f.configs.Update(ctx, record.ID, &update); err == nil {
		t.Fatal("changed a read-only value")
	}
	update.Value = record.Value
	update.DictionaryID = &other.ID
	if err := f.configs.Update(ctx, record.ID, &update); err == nil {
		t.Fatal("replaced a built-in dictionary")
	}
	update.DictionaryID, update.Enabled = &dictionary.ID, ptr(false)
	if err := f.configs.Update(ctx, record.ID, &update); err == nil {
		t.Fatal("disabled a built-in setting")
	}
	if err := f.configs.Delete(ctx, record.ID, record.Revision); err == nil {
		t.Fatal("deleted a built-in setting")
	}
	update.Enabled = ptr(true)
	if err := f.configs.Update(ctx, record.ID, &update); err != nil {
		t.Fatalf("edit metadata for read-only built-in setting: %v", err)
	}
	stored, err := f.configs.repo.GetByID(ctx, record.ID)
	if err != nil || stored.DictionaryID == nil || *stored.DictionaryID != dictionary.ID || !stored.Enabled || stored.Editable ||
		stored.Value != record.Value || stored.Name != update.Name || stored.Revision != record.Revision+1 {
		t.Fatalf("updated record = %+v, error %v", stored, err)
	}
}

func TestBatchConfigHistoryRetainsEveryKey(t *testing.T) {
	f := setupServiceFixture(t)
	if err := f.db.AutoMigrate(&model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	ctx, changes := audit.Begin(t.Context())
	var items []ConfigItem
	for i := 0; i < 7; i++ {
		row := model.SysConfig{Key: fmt.Sprintf("site.help%d", i), Type: "text", Value: strings.Repeat("a", 4096), Enabled: true, Editable: true}
		f.mustCreate(t, &row)
		items = append(items, ConfigItem{ID: row.ID, Key: row.Key, Revision: row.Revision, Value: ptr(strings.Repeat("b", 4096))})
	}
	if err := f.configs.BatchUpdate(ctx, items); err != nil {
		t.Fatal(err)
	}
	f.mustCreate(t, &model.SysOperationLog{Kind: model.LogOperation, Route: "/admin/configs", Changes: changes.Rows()})
	logs := NewOperationLogService(sharedrepo.NewOperationLogRepo(f.db), nil)
	for _, item := range items {
		_, total, err := logs.List(ctx, 1, 10, &ListOperationLogRequest{ConfigKey: item.Key})
		if err != nil || total != 1 {
			t.Fatalf("history for %s: count=%d, err=%v", item.Key, total, err)
		}
		saved, err := f.configs.repo.GetByKey(ctx, item.Key)
		if err != nil || saved.Value != *item.Value {
			t.Fatalf("configuration %s was truncated: %v", item.Key, err)
		}
	}
}

func TestBatchConfigRejectsUnindexableBatch(t *testing.T) {
	f := setupServiceFixture(t)
	items := make([]ConfigItem, 1000)
	for i := range items {
		items[i] = ConfigItem{ID: uint(i + 1), Key: fmt.Sprintf("site.help%d", i), Revision: 1, Value: ptr("")}
	}
	if err := f.configs.BatchUpdate(t.Context(), items); !errors.Is(err, ErrConfigBatchTooLarge) {
		t.Fatalf("expected split-batch error before writing, got %v", err)
	}
}

func TestBatchConfigConflictRollsBackAllValuesAndCache(t *testing.T) {
	svc, ctx := setupServiceFixture(t).configs, t.Context()
	ids := make(map[string]uint)
	for _, key := range []string{"prices.low", "prices.high"} {
		if err := svc.Create(ctx, &CreateConfigRequest{Name: key, Key: key, Type: "int", Value: "10"}); err != nil {
			t.Fatal(err)
		}
		record, err := svc.repo.GetByKey(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		ids[key] = record.ID
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{ID: ids["prices.high"], Key: "prices.high", Value: ptr("20"), Revision: 1}}); err != nil {
		t.Fatal(err)
	}
	first := ConfigItem{ID: ids["prices.low"], Key: "prices.low", Value: ptr("5"), Revision: 1}
	stale := ConfigItem{ID: ids["prices.high"], Key: "prices.high", Value: ptr("30"), Revision: 1}
	if err := svc.BatchUpdate(ctx, []ConfigItem{first, stale}); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("stale batch returned %v", err)
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{first, first}); err == nil {
		t.Fatal("batch accepted the same key twice")
	}
	for _, want := range []struct {
		key, value string
		revision   int64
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

func TestBatchConfigRejectsRecreatedKey(t *testing.T) {
	svc, ctx := setupServiceFixture(t).configs, t.Context()
	create := func(key, value string) *model.SysConfig {
		t.Helper()
		if err := svc.Create(ctx, &CreateConfigRequest{Key: key, Name: key, Value: value}); err != nil {
			t.Fatal(err)
		}
		record, err := svc.repo.GetByKey(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	first := create("site.title", "title")
	old := create(setting.SiteNameKey, "old")
	items := []ConfigItem{
		{ID: first.ID, Key: first.Key, Revision: first.Revision, Value: ptr("edited title")},
		{ID: old.ID, Key: old.Key, Revision: old.Revision, Value: ptr("stale draft")},
	}
	if err := svc.Update(ctx, old.ID, &UpdateConfigRequest{
		Name: old.Name, Value: old.Value, Revision: old.Revision, Enabled: ptr(false),
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, old.ID, old.Revision+1); err != nil {
		t.Fatal(err)
	}
	if err := svc.BatchUpdate(ctx, items); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("batch with deleted record returned %v", err)
	}
	replacement := create(old.Key, "new")
	if old.ID == replacement.ID || old.Revision != replacement.Revision {
		t.Fatal("fixture must reuse the key and revision but have a different ID")
	}
	if err := svc.BatchUpdate(ctx, items); !errors.Is(err, repository.ErrConfigChanged) {
		t.Fatalf("batch with replaced record returned %v", err)
	}
	for _, want := range []*model.SysConfig{first, replacement} {
		got, err := svc.repo.GetByKey(ctx, want.Key)
		if err != nil || got.ID != want.ID || got.Value != want.Value || got.Revision != want.Revision {
			t.Fatalf("after rollback %s = %+v, error %v", want.Key, got, err)
		}
		if value, hit := svc.cache.Get(want.Key); !hit || value != want.Value {
			t.Fatalf("cache after rollback %s = %q, present %v", want.Key, value, hit)
		}
	}
}

func TestOperationLogRetentionSetting(t *testing.T) {
	svc, ctx := setupServiceFixture(t).configs, t.Context()
	const key = setting.OperationLogRetainDaysKey
	for _, tc := range []struct{ typ, value string }{
		{"string", "30"}, {"int", ""}, {"int", "30天"}, {"int", "-1"}, {"int", "3651"}, {"int", "9223372036854775808"},
	} {
		err := svc.Create(ctx, &CreateConfigRequest{Key: key, Name: key, Type: tc.typ, Value: tc.value})
		if !errors.Is(err, setting.ErrOperationLogRetainDays) {
			t.Fatalf("create %+v returned %v", tc, err)
		}
	}
	if err := svc.Create(ctx, &CreateConfigRequest{Key: key, Name: key, Type: "int", Value: "0"}); err != nil {
		t.Fatal(err)
	}
	row, err := svc.repo.GetByKey(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(ctx, row.ID, &UpdateConfigRequest{
		Name: key, Value: "3651", Revision: row.Revision,
	}); !errors.Is(err, setting.ErrOperationLogRetainDays) {
		t.Fatalf("invalid edit returned %v", err)
	}
	item := ConfigItem{ID: row.ID, Key: key, Revision: row.Revision, Value: ptr("-1")}
	if err := svc.BatchUpdate(ctx, []ConfigItem{item}); !errors.Is(err, setting.ErrOperationLogRetainDays) {
		t.Fatalf("invalid batch returned %v", err)
	}
	item.Value = ptr("3650")
	if err := svc.BatchUpdate(ctx, []ConfigItem{item}); err != nil {
		t.Fatalf("valid upper bound returned %v", err)
	}
}

func TestInvalidRetentionRuleCanBeDisabled(t *testing.T) {
	f := setupServiceFixture(t)
	row := model.SysConfig{Key: setting.OperationLogRetainDaysKey, Name: "保留天数", Type: "string", Value: "30天", Enabled: true}
	f.mustCreate(t, &row)
	edit := UpdateConfigRequest{Name: row.Name, Value: row.Value, Revision: row.Revision, Enabled: ptr(false)}
	if err := f.configs.Update(t.Context(), row.ID, &edit); err != nil {
		t.Fatalf("disable malformed retention rule: %v", err)
	}
	edit.Revision++
	edit.Enabled = ptr(true)
	if err := f.configs.Update(t.Context(), row.ID, &edit); !errors.Is(err, setting.ErrOperationLogRetainDays) {
		t.Fatalf("re-enabling malformed retention rule returned %v", err)
	}
}

func TestConfigDefinitionsAndMetadataValidation(t *testing.T) {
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
	edit := UpdateConfigRequest{Name: req.Name, Value: req.Value, Key: ptr("other"), Revision: c.Revision}
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed a stable key")
	}
	edit.Key, edit.Type = nil, "select"
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed an existing type")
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
	edit := UpdateConfigRequest{Name: req.Name, Value: "de", DictionaryID: &other.ID, Revision: c.Revision}
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("rebound to disabled dictionary")
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{ID: c.ID, Key: c.Key, Value: ptr("de"), Revision: c.Revision}}); err == nil {
		t.Fatal("batch selected a disabled item")
	}
	if err := svc.BatchUpdate(ctx, []ConfigItem{{ID: c.ID, Key: c.Key, Value: ptr("en"), Revision: c.Revision}}); err != nil {
		t.Fatal(err)
	}
	if got, ok := svc.cache.Get(c.Key); !ok || got != "en" {
		t.Fatalf("cached selection = %q, present %v", got, ok)
	}
	if err := f.db.Model(&other).Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	edit.Revision++
	if err := svc.Update(ctx, c.ID, &edit); err != nil {
		t.Fatalf("rebind: %v", err)
	}
	if err := f.db.Model(&other).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	edit.Revision++
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("saved an active setting with a retired choice")
	}
	edit.Enabled = ptr(false)
	if err := svc.Update(ctx, c.ID, &edit); err != nil {
		t.Fatalf("retire obsolete selection: %v", err)
	}
}
