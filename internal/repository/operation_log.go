package repository

import (
	"context"
	"time"

	"github.com/kar1hsu/backplane/internal/model"
	"gorm.io/gorm"
)

type OperationLogRepo struct {
	BaseRepo[model.SysOperationLog]
}

func NewOperationLogRepo(db *gorm.DB) *OperationLogRepo {
	return &OperationLogRepo{BaseRepo: NewBase[model.SysOperationLog](db)}
}

type OperationCounts struct {
	Total  int64 `json:"total"`
	Failed int64 `json:"failed"`
}

// OperationCounts uses the same visibility rules as the operation log list.
func (d *OperationLogRepo) OperationCounts(ctx context.Context, from, until time.Time) (OperationCounts, error) {
	var counts OperationCounts
	err := d.DB(ctx).Model(&model.SysOperationLog{}).
		Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN success THEN 0 ELSE 1 END), 0) AS failed").
		Where("kind = ? AND created_at >= ? AND created_at < ?", model.LogOperation, from, until).
		Scan(&counts).Error
	return counts, err
}

type LoginSummary struct {
	Username  string    `json:"username"`
	ClientIP  string    `json:"client_ip"`
	CreatedAt time.Time `json:"created_at"`
	Success   bool      `json:"success"`
}

func (d *OperationLogRepo) RecentLogins(ctx context.Context, limit int) ([]LoginSummary, error) {
	list := []LoginSummary{}
	err := d.DB(ctx).Model(&model.SysOperationLog{}).
		Select("username", "client_ip", "created_at", "success").
		Where("kind = ? AND route = ?", model.LogLogin, "/admin/login").
		Order("created_at DESC, id DESC").Limit(limit).Find(&list).Error
	return list, err
}

// Export streams summaries only, without loading captured request/response
// bodies, field diffs or the full result set into memory.
func (d *OperationLogRepo) Export(ctx context.Context, q *QueryOptions, write func(*model.SysOperationLog) error) error {
	db := q.applyAll(d.DB(ctx).Model(&model.SysOperationLog{})).
		Select("id", "created_at", "username", "module", "action", "method", "path",
			"success", "client_ip", "user_agent", "latency_ms", "error_msg", "trace_id")
	rows, err := db.Rows()
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var entry model.SysOperationLog
		if err := db.ScanRows(rows, &entry); err != nil {
			return err
		}
		if err := write(&entry); err != nil {
			return err
		}
	}
	return rows.Err()
}

// purgeBatchSize bounds each hard-delete so purging a large backlog does not
// hold one huge transaction and table lock.
const purgeBatchSize = 5000

// DeleteBefore hard-deletes (Unscoped) logs created before t — the retention job
// must reclaim space, not just soft-delete. Returns the number of rows removed.
func (d *OperationLogRepo) DeleteBefore(ctx context.Context, t time.Time) (int64, error) {
	return d.purge(ctx, "created_at < ?", t)
}

// CountBefore includes soft-deleted rows because the retention worker reclaims them too.
func (d *OperationLogRepo) CountBefore(ctx context.Context, t time.Time) (int64, error) {
	var count int64
	err := d.DB(ctx).Unscoped().Model(&model.SysOperationLog{}).
		Where("kind = ? AND created_at < ?", model.LogOperation, t).Count(&count).Error
	return count, err
}

func (d *OperationLogRepo) DeleteOperation(ctx context.Context, id uint) error {
	res := d.DB(ctx).Where("kind = ? AND id = ?", model.LogOperation, id).Delete(&model.SysOperationLog{})
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

// Clear removes operation logs including soft-deleted rows, leaving login events intact.
func (d *OperationLogRepo) Clear(ctx context.Context) error {
	// Freeze the upper bound before the first batch. Operations recorded
	// during a long clear belong to the next audit period.
	var lastID uint
	if err := d.DB(ctx).Unscoped().Model(&model.SysOperationLog{}).
		Where("kind = ?", model.LogOperation).Select("COALESCE(MAX(id), 0)").Scan(&lastID).Error; err != nil {
		return err
	}
	_, err := d.purge(ctx, "id <= ?", lastID)
	return err
}

// purge hard-deletes matching rows in id batches until none are left.
func (d *OperationLogRepo) purge(ctx context.Context, query string, args ...interface{}) (int64, error) {
	var total int64
	for {
		var ids []uint
		if err := d.DB(ctx).Unscoped().Model(&model.SysOperationLog{}).
			Where("kind = ?", model.LogOperation).Where(query, args...).Order("id").Limit(purgeBatchSize).Pluck("id", &ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		res := d.DB(ctx).Unscoped().Where("kind = ? AND id IN ?", model.LogOperation, ids).Delete(&model.SysOperationLog{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if len(ids) < purgeBatchSize {
			return total, nil
		}
	}
}
