package setting

import (
	"context"
	"fmt"
	"strconv"

	"github.com/kar1hsu/backplane/internal/model"
)

const MaxOperationLogRetainDays = 3650

var ErrOperationLogRetainDays = fmt.Errorf("操作日志保留天数须使用 int 类型，范围为 0–%d 天，0 表示关闭清理", MaxOperationLogRetainDays)

// ParseOperationLogRetainDays applies the same limits when saving and executing cleanup.
func ParseOperationLogRetainDays(typ, value string) (int, error) {
	days, err := strconv.Atoi(value)
	if typ != "int" || err != nil || days < 0 || days > MaxOperationLogRetainDays {
		return 0, ErrOperationLogRetainDays
	}
	return days, nil
}

type RetentionRule struct {
	Days       int
	SkipReason string
}

// OperationLogRetention bypasses Redis. A stale cache entry must never authorize
// deletion after the setting has been disabled or its retention extended.
func (r *Reader) OperationLogRetention(ctx context.Context) (RetentionRule, error) {
	var row model.SysConfig
	result := r.db.WithContext(ctx).Select("enabled", "type", "value").
		Where(map[string]any{"key": OperationLogRetainDaysKey}).Limit(1).Find(&row)
	if result.Error != nil {
		return RetentionRule{}, result.Error
	}
	if result.RowsAffected == 0 {
		return RetentionRule{SkipReason: "未配置操作日志保留天数"}, nil
	}
	if !row.Enabled {
		return RetentionRule{SkipReason: "操作日志保留天数配置已停用"}, nil
	}
	days, err := ParseOperationLogRetainDays(row.Type, row.Value)
	if err != nil {
		return RetentionRule{}, err
	}
	if days == 0 {
		return RetentionRule{SkipReason: "操作日志保留天数设为 0"}, nil
	}
	return RetentionRule{Days: days}, nil
}
