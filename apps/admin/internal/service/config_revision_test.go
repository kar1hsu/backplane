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
		{Key: "title", Name: "Title", Type: "select", Options: `[{}]`, Value: "a"},
		{Key: "title", Name: "Title", Type: "select", Options: `["a",{"value":"a"}]`, Value: "a"},
		{Key: "title", Name: "Title", Type: "select", Options: `["a"]`, Value: "b"},
	}
	for _, req := range bad {
		if err := svc.Create(ctx, &req); err == nil {
			t.Fatalf("invalid configuration accepted: %+v", req)
		}
	}
	options := `["old", {"label":"Large ID", "value":9007199254740993}]`
	req := CreateConfigRequest{Key: "site.selector", Name: "Select", Type: "select", Options: options, Value: "old"}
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
	edit := UpdateConfigRequest{Name: req.Name, Value: "9007199254740993"}
	if err := svc.Update(ctx, c.ID, &edit); err != nil {
		t.Fatalf("edit retained numeric option with omitted options: %v", err)
	}
	edit.Key = ptr("other")
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed a stable key")
	}
	edit.Key, edit.Type = nil, "string"
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("changed an existing type")
	}
	edit.Type, edit.Options = "select", ptr(`["replacement"]`)
	if err := svc.Update(ctx, c.ID, &edit); err == nil {
		t.Fatal("removed the current selection without choosing a replacement")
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
