package service

import (
	"context"

	"github.com/kar1hsu/backplane/internal/model"
)

type ConfigOverviewRow struct {
	model.SysConfig
	CacheStatus string `json:"cache_status"`
}

type ConfigOverview struct {
	List           []ConfigOverviewRow `json:"list"`
	CacheAvailable bool                `json:"cache_available"`
	OrphanCount    int                 `json:"orphan_count"`
}

// Overview compares one DB read and one Redis hash read. Failure to inspect
// Redis must not hide the database rows or turn unknown states into misses.
func (s *ConfigService) Overview(ctx context.Context, group string) (*ConfigOverview, error) {
	rows, err := s.List(ctx, "")
	if err != nil {
		return nil, err
	}
	cached, cacheErr := s.cache.Snapshot(ctx)
	result := &ConfigOverview{
		List:           make([]ConfigOverviewRow, 0, len(rows)),
		CacheAvailable: cacheErr == nil,
	}
	// Count cached keys across all groups so filtering cannot create false orphans.
	if result.CacheAvailable {
		result.OrphanCount = len(cached)
	}
	for _, row := range rows {
		value, found := cached[row.Key]
		if result.CacheAvailable && found {
			result.OrphanCount--
		}
		if group != "" && group != row.Group {
			continue
		}
		state := "synced"
		if !result.CacheAvailable {
			state = "unknown"
		} else if found != row.Enabled || (found && value != row.Value) {
			state = "pending"
		}
		result.List = append(result.List, ConfigOverviewRow{SysConfig: row, CacheStatus: state})
	}
	return result, nil
}
