package service

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/apps/admin/internal/repository"
	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDictionaryDB(t *testing.T, path string) (*gorm.DB, *DictionaryService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"), &gorm.Config{
		TranslateError: true, Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&model.SysDictionary{}, &model.SysDictionaryItem{}, &model.SysConfig{}); err != nil {
		t.Fatal(err)
	}
	return db, NewDictionaryService(repository.NewDictionaryRepo(db), newGormEnforcer(t, db))
}

func TestDictionaryLifecycle(t *testing.T) {
	db, svc := openDictionaryDB(t, filepath.Join(t.TempDir(), "dictionary.db"))
	ctx := t.Context()
	create := CreateDictionaryRequest{Code: "order.status", DictionaryFields: DictionaryFields{
		Name: "订单_状态", Description: " 说明 ", Enabled: true,
		Items: []model.SysDictionaryItem{
			{Value: "a", Label: "小写", Sort: 10, Enabled: false},
			{Value: "Z", Label: "排在首项", Sort: 0, Enabled: true},
			{Value: "A", Label: "大写", Sort: 10, Enabled: true},
		},
	}}
	detail, err := svc.Create(ctx, &create)
	if err != nil {
		t.Fatal(err)
	}
	id := detail.Record.ID
	if id == 0 || detail.Record.Revision != 1 || detail.Record.Description != "说明" || detail.Record.ItemCount != 3 ||
		len(detail.Items) != 3 || detail.Items[0].Value != "Z" || detail.Items[1].Value != "A" || detail.Items[2].Enabled {
		t.Fatalf("unexpected detail: %+v, %+v", detail.Record, detail.Items)
	}
	if _, err := svc.Create(ctx, &create); !errors.Is(err, ErrDictionaryCodeUsed) {
		t.Fatalf("duplicate code: %v", err)
	}
	if err := svc.Delete(ctx, id, 1); !errors.Is(err, ErrDictionaryEnabled) {
		t.Fatalf("delete enabled dictionary: %v", err)
	}
	_, err = svc.Create(ctx, &CreateDictionaryRequest{Code: "order.other", DictionaryFields: DictionaryFields{
		Name: "订单其他", Items: []model.SysDictionaryItem{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		keyword string
		enabled *bool
		total   int64
	}{
		{"订单", nil, 2}, {"ORDER.", nil, 2}, {"_", nil, 1}, {"订单", &create.Enabled, 1}, {"%", nil, 0},
	} {
		list, total, err := svc.List(ctx, 1, 1, tc.keyword, tc.enabled)
		if err != nil || total != tc.total || len(list) > 1 || (tc.total > 0 && len(list) != 1) {
			t.Fatalf("list %q: %+v, %d, %v", tc.keyword, list, total, err)
		}
		if tc.total == 1 && list[0].ItemCount != 3 {
			t.Fatalf("list count for %q: %+v", tc.keyword, list)
		}
	}
	update := UpdateDictionaryRequest{Revision: 1, DictionaryFields: DictionaryFields{
		Name: "已停用", Items: []model.SysDictionaryItem{},
	}}
	badCode := "order.modified"
	update.Code = &badCode
	if _, err := svc.Update(ctx, id, &update); !errors.Is(err, ErrDictionaryInput) {
		t.Fatalf("mutable code: %v", err)
	}
	update.Code = nil
	detail, err = svc.Update(ctx, id, &update)
	if err != nil || detail.Record.Revision != 2 || detail.Record.Enabled || detail.Items == nil || len(detail.Items) != 0 {
		t.Fatalf("clear items: %+v, %v", detail, err)
	}
	if _, err := svc.Update(ctx, id, &update); !errors.Is(err, ErrDictionaryRevision) {
		t.Fatalf("stale update: %v", err)
	}
	if err := svc.Delete(ctx, id, 1); !errors.Is(err, ErrDictionaryRevision) {
		t.Fatalf("stale delete: %v", err)
	}
	update.Revision = 2
	update.Items = create.Items
	if _, err := svc.Update(ctx, id, &update); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, id, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetByID(ctx, superAdmin, id); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("read after delete: %v", err)
	}
	var count int64
	if err := db.Model(&model.SysDictionaryItem{}).Where("dictionary_id = ?", id).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("orphan items: %d, %v", count, err)
	}
	if _, err := svc.Create(ctx, &create); err != nil {
		t.Fatalf("reuse deleted code: %v", err)
	}
}

func TestDictionaryConcurrentRevision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "race.db")
	_, svc1 := openDictionaryDB(t, path)
	_, svc2 := openDictionaryDB(t, path)
	ctx := t.Context()
	detail, err := svc1.Create(ctx, &CreateDictionaryRequest{Code: "test.race", DictionaryFields: DictionaryFields{Name: "初始", Items: []model.SysDictionaryItem{}}})
	if err != nil {
		t.Fatal(err)
	}
	id := detail.Record.ID
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, svc := range []*DictionaryService{svc1, svc2} {
		go func() {
			<-start
			name := strconv.Itoa(i)
			_, err := svc.Update(ctx, id, &UpdateDictionaryRequest{Revision: 1, DictionaryFields: DictionaryFields{
				Name: name, Items: []model.SysDictionaryItem{{Value: name, Label: name}},
			}})
			results <- err
		}()
	}
	close(start)
	conflicts, successes := 0, 0
	for i := 0; i < 2; i++ {
		switch err := <-results; {
		case errors.Is(err, ErrDictionaryRevision):
			conflicts++
		case err == nil:
			successes++
		default:
			t.Fatal(err)
		}
	}
	got, err := svc1.GetByID(ctx, superAdmin, id)
	if err != nil || conflicts != 1 || successes != 1 || got.Record.Revision != 2 || len(got.Items) != 1 || got.Items[0].Label != got.Record.Name {
		t.Fatalf("concurrent update: successes=%d conflicts=%d detail=%+v err=%v", successes, conflicts, got, err)
	}
}

func TestDictionaryChangesPreserveReferences(t *testing.T) {
	db, svc := openDictionaryDB(t, filepath.Join(t.TempDir(), "references.db"))
	ctx := t.Context()
	initial, err := svc.Create(ctx, &CreateDictionaryRequest{Code: "order.status", DictionaryFields: DictionaryFields{
		Name: "状态", Enabled: true, Items: []model.SysDictionaryItem{
			{Value: "A", Label: "大写", Enabled: true}, {Value: "a", Label: "小写", Enabled: true},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	id := initial.Record.ID
	configs := []model.SysConfig{
		{Key: "order.first", Value: "A", Enabled: true, Type: "select", DictionaryID: &id},
		{Key: "order.second", Value: "a", Enabled: false, Type: "select", DictionaryID: &id},
		{Key: "unrelated", Value: "A", Enabled: true},
	}
	if err := db.Create(&configs).Error; err != nil {
		t.Fatal(err)
	}
	before, err := svc.GetByID(ctx, superAdmin, id)
	if err != nil || before.References == nil || len(before.References.Configs) != 2 ||
		before.References.ItemCounts["A"] != 1 || before.References.ItemCounts["a"] != 1 {
		t.Fatalf("initial references = %+v, %v", before, err)
	}
	if _, err := svc.Update(ctx, id, &UpdateDictionaryRequest{Revision: 1, DictionaryFields: DictionaryFields{
		Name: "状态", Enabled: false, Items: []model.SysDictionaryItem{{Value: "A", Label: "大写", Enabled: false}},
	}}); err != nil {
		t.Fatal(err)
	}
	after, err := svc.GetByID(ctx, superAdmin, id)
	if err != nil || after.References == nil || after.References.Total != 2 ||
		after.References.ItemCounts["A"] != 1 || len(after.References.ItemCounts) != 1 || after.References.Configs[1].Item != "" {
		t.Fatalf("updated references = %+v, %v", after, err)
	}
	for _, original := range configs[:2] {
		var stored model.SysConfig
		if err := db.First(&stored, original.ID).Error; err != nil || stored.DictionaryID == nil || *stored.DictionaryID != id ||
			stored.Value != original.Value || stored.Enabled != original.Enabled || stored.Revision != original.Revision {
			t.Fatalf("configuration changed: %+v, %v", stored, err)
		}
	}
	if err := db.Unscoped().Delete(&configs[0]).Error; err != nil {
		t.Fatal(err)
	}
	// The disabled config still holds a reference even though its item is gone.
	if err := svc.Delete(ctx, id, 2); !errors.Is(err, ErrDictionaryInUse) {
		t.Fatalf("deleted a dictionary with a disabled config: %v", err)
	}
}

func TestDictionaryItemFailureRollsBackRecordAndItems(t *testing.T) {
	db, svc := openDictionaryDB(t, filepath.Join(t.TempDir(), "rollback.db"))
	ctx := t.Context()
	create := CreateDictionaryRequest{Code: "test.rollback", DictionaryFields: DictionaryFields{
		Name: "原名称", Enabled: true, Items: []model.SysDictionaryItem{{Value: "original", Label: "原项"}},
	}}
	detail, err := svc.Create(ctx, &create)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER reject_item BEFORE INSERT ON sys_dictionary_item
		WHEN NEW.value = 'error' BEGIN SELECT RAISE(ABORT, 'injected failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	fields := DictionaryFields{Name: "新名称", Items: []model.SysDictionaryItem{
		{Value: "pass", Label: "正常"}, {Value: "error", Label: "阻断"},
	}}
	_, err = svc.Update(ctx, detail.Record.ID, &UpdateDictionaryRequest{Revision: 1, DictionaryFields: fields})
	if err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("expected database failure: %v", err)
	}
	got, err := svc.GetByID(ctx, superAdmin, detail.Record.ID)
	if err != nil || got.Record.Revision != 1 || got.Record.Name != create.Name || !got.Record.Enabled || len(got.Items) != 1 || got.Items[0].Value != "original" {
		t.Fatalf("rollback: %+v, %v", got, err)
	}
	if _, err := svc.Create(ctx, &CreateDictionaryRequest{Code: "test.new", DictionaryFields: fields}); err == nil {
		t.Fatal("create with injected failure succeeded")
	}
	list, count, err := svc.List(ctx, 1, 10, "test.new", nil)
	if err != nil || count != 0 || len(list) != 0 {
		t.Fatalf("partial create: %+v, %d, %v", list, count, err)
	}
}

func TestDictionaryValidation(t *testing.T) {
	for _, code := range []string{"", "A", "foo..bar", "a.0b", "foo.", strings.Repeat("a", 65)} {
		if err := validateDictionaryCode(code); !errors.Is(err, ErrDictionaryInput) {
			t.Errorf("accepted code %q: %v", code, err)
		}
	}
	tests := []struct {
		name string
		edit func(*DictionaryFields)
	}{
		{"empty name", func(v *DictionaryFields) { v.Name = "  " }},
		{"name width", func(v *DictionaryFields) { v.Name = strings.Repeat("字", 65) }},
		{"description width", func(v *DictionaryFields) { v.Description = strings.Repeat("字", 257) }},
		{"description control char", func(v *DictionaryFields) { v.Description = "一\t二" }},
		{"missing items", func(v *DictionaryFields) { v.Items = nil }},
		{"too many items", func(v *DictionaryFields) { v.Items = make([]model.SysDictionaryItem, 201) }},
		{"empty value", func(v *DictionaryFields) { v.Items[0].Value = "" }},
		{"padded value", func(v *DictionaryFields) { v.Items[0].Value = " padded" }},
		{"value width", func(v *DictionaryFields) { v.Items[0].Value = strings.Repeat("字", 65) }},
		{"control char", func(v *DictionaryFields) { v.Items[0].Value = "a\x00b" }},
		{"label width", func(v *DictionaryFields) { v.Items[0].Label = strings.Repeat("字", 65) }},
		{"negative sort", func(v *DictionaryFields) { v.Items[0].Sort = -1 }},
		{"high sort", func(v *DictionaryFields) { v.Items[0].Sort = 10000 }},
		{"duplicate value", func(v *DictionaryFields) { v.Items = append(v.Items, v.Items[0]) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := DictionaryFields{Name: "状态", Items: []model.SysDictionaryItem{{Value: "ok", Label: "标签"}}}
			tc.edit(&v)
			if err := v.validate(); !errors.Is(err, ErrDictionaryInput) {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}

func TestDictionaryDescriptionPreservesLineBreaks(t *testing.T) {
	_, svc := openDictionaryDB(t, filepath.Join(t.TempDir(), "dictionary.db"))
	const description = "第一行\n第二行\r\n第三行"
	req := CreateDictionaryRequest{
		Code: "multi.line",
		DictionaryFields: DictionaryFields{
			Name: "多行说明", Description: description, Items: []model.SysDictionaryItem{},
		},
	}
	detail, err := svc.Create(t.Context(), &req)
	if err != nil || detail.Record.Description != description {
		t.Fatalf("create with line breaks = %+v, error %v", detail, err)
	}
	req.Description = "更新\n说明"
	updated, err := svc.Update(t.Context(), detail.Record.ID, &UpdateDictionaryRequest{
		Revision: detail.Record.Revision, DictionaryFields: req.DictionaryFields,
	})
	if err != nil || updated.Record.Description != req.Description {
		t.Fatalf("update with line breaks = %+v, error %v", updated, err)
	}
}
