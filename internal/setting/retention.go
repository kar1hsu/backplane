package setting

import (
	"context"
	"fmt"
	"strconv"

	"github.com/kar1hsu/backplane/internal/model"
)

const maxOperationLogRetainDays = 3650

var ErrOperationLogRetainDays = fmt.Errorf("操作日志保留天数须使用 int 类型，范围为 0–%d 天，0 表示关闭清理", maxOperationLogRetainDays)

// ParseOperationLogRetainDays applies the same limits when saving and executing cleanup.
func ParseOperationLogRetainDays(typ, value string) (int, error) {
	days, err := strconv.Atoi(value)
	if typ != "int" || err != nil || days < 0 || days > maxOperationLogRetainDays {
		return 0, ErrOperationLogRetainDays
	}
	return days, nil
}

// OperationLogRetainDays bypasses Redis. A stale cache entry must never authorize
// deletion after the setting has been disabled or its retention extended.
func (r *Reader) OperationLogRetainDays(ctx context.Context) (int, error) {
	var row model.SysConfig
	result := r.db.WithContext(ctx).Select("type", "value").
		Where(map[string]any{"key": OperationLogRetainDaysKey, "enabled": true}).Limit(1).Find(&row)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected == 0 {
		return 0, nil
	}
	return ParseOperationLogRetainDays(row.Type, row.Value)
}
