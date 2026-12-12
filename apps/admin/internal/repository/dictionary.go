package repository

import (
	"context"
	"strings"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DictionaryRepo struct {
	sharedrepo.BaseRepo[model.SysDictionary]
}

func NewDictionaryRepo(db *gorm.DB) *DictionaryRepo {
	return &DictionaryRepo{sharedrepo.NewBase[model.SysDictionary](db)}
}

func (r *DictionaryRepo) Page(ctx context.Context, page, size int, keyword string, enabled *bool) ([]model.SysDictionary, int64, error) {
	q := r.DB(ctx).Model(&model.SysDictionary{})
	if keyword != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword)
		pattern := "%" + escaped + "%"
		q = q.Where("(LOWER(code) LIKE LOWER(?) ESCAPE '!' OR LOWER(name) LIKE LOWER(?) ESCAPE '!')", pattern, pattern)
	}
	if enabled != nil {
		q = q.Where("enabled = ?", *enabled)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.SysDictionary{}
	err := q.Select("sys_dictionary.*, (SELECT COUNT(*) FROM sys_dictionary_item WHERE dictionary_id = sys_dictionary.id) AS item_count").
		Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error
	return items, total, err
}

// Hold a shared lock until the items have also been read. At READ COMMITTED
// this keeps a reader from pairing an old revision with a newer item set.
func (r *DictionaryRepo) ReadWithItems(ctx context.Context, id uint) (*model.SysDictionary, error) {
	var record model.SysDictionary
	if err := r.DB(ctx).Clauses(clause.Locking{Strength: "SHARE"}).First(&record, id).Error; err != nil {
		return nil, err
	}
	items := []model.SysDictionaryItem{}
	err := r.DB(ctx).Where("dictionary_id = ?", id).Order("sort ASC, value ASC").Find(&items).Error
	record.Items = items
	record.ItemCount = int64(len(items))
	return &record, err
}

func (r *DictionaryRepo) ConfigReferences(ctx context.Context, id uint) ([]model.SysConfig, error) {
	var configs []model.SysConfig
	err := r.DB(ctx).Select("id", "revision", "name", "key", "enabled", "value").
		Where("dictionary_id = ?", id).Order("id ASC").Find(&configs).Error
	return configs, err
}

func (r *DictionaryRepo) InsertItems(ctx context.Context, id uint, items []model.SysDictionaryItem) error {
	if len(items) == 0 {
		return nil
	}
	rows := append([]model.SysDictionaryItem(nil), items...)
	for i := range rows {
		rows[i].DictionaryID = id
	}
	return r.DB(ctx).CreateInBatches(&rows, 100).Error
}

func (r *DictionaryRepo) ClearItems(ctx context.Context, id uint) error {
	return r.DB(ctx).Where("dictionary_id = ?", id).Delete(&model.SysDictionaryItem{}).Error
}

// Compare the revision in the write itself. A concurrent writer must acquire
// the parent lock and satisfy this predicate before it can change any items.
func (r *DictionaryRepo) UpdateRevision(ctx context.Context, id uint, revision int64, code *string, name, description string, enabled bool) (bool, error) {
	q := r.DB(ctx).Model(&model.SysDictionary{}).Where("id = ? AND revision = ?", id, revision)
	if code != nil {
		q = q.Where("code = ?", *code)
	}
	res := q.Updates(map[string]any{
		"name": name, "description": description, "enabled": enabled, "revision": gorm.Expr("revision + 1"),
	})
	return res.RowsAffected == 1, res.Error
}

func (r *DictionaryRepo) DeleteDisabled(ctx context.Context, id uint, revision int64) (bool, error) {
	// Guard the write even on SQLite connections without FK enforcement.
	refs := r.DB(ctx).Model(&model.SysConfig{}).Select("1").Where("dictionary_id = ?", id)
	res := r.DB(ctx).Where("id = ? AND revision = ? AND enabled = ?", id, revision, false).
		Where("NOT EXISTS (?)", refs).Delete(&model.SysDictionary{})
	return res.RowsAffected == 1, res.Error
}
