package service

import (
	"testing"
	"time"

	"github.com/kar1hsu/backplane/internal/model"
	sharedrepo "github.com/kar1hsu/backplane/internal/repository"
	"github.com/kar1hsu/backplane/internal/setting"
)

func TestOperationLogIncludesEntireEndSecondAndDay(t *testing.T) {
	f := setupServiceFixture(t)
	if err := f.db.AutoMigrate(&model.SysOperationLog{}); err != nil {
		t.Fatal(err)
	}
	logs := NewOperationLogService(sharedrepo.NewOperationLogRepo(f.db), setting.NewReader(f.db, nil))
	end := time.Date(2026, 1, 31, 23, 59, 59, 0, time.Local)
	utc := end.UTC().Format(time.RFC3339)
	offset := end.In(time.FixedZone("UTC+05:30", 19800)).Format(time.RFC3339)
	for _, offset := range []time.Duration{-time.Second, 0, 500 * time.Millisecond, 999 * time.Millisecond, time.Second} {
		entry := model.SysOperationLog{}
		entry.CreatedAt = end.Add(offset)
		f.mustCreate(t, &entry)
	}
	for _, tt := range []struct {
		from, to string
		want     int
		last     time.Duration
	}{
		{"2026-01-31 23:59:59", "2026-01-31 23:59:59", 3, 999 * time.Millisecond},
		{"2026-01-31", "2026-01-31", 4, 999 * time.Millisecond},
		{"2026-01-31 23:59:59.500", "2026-01-31", 2, 999 * time.Millisecond},
		{"2026-01-31 23:59:59.500", "2026-01-31 23:59:59", 2, 999 * time.Millisecond},
		{"2026-01-31 23:59:59", "2026-01-31 23:59:59.500", 2, 500 * time.Millisecond},
		{utc, offset, 3, 999 * time.Millisecond},
		{offset, utc, 3, 999 * time.Millisecond},
		{utc, end.UTC().Format("2006-01-02T15:04:05.000Z"), 1, 0},
	} {
		rows, total, err := logs.List(t.Context(), 1, 10, &ListOperationLogRequest{StartTime: tt.from, EndTime: tt.to})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != tt.want || total != int64(tt.want) || !rows[0].CreatedAt.Equal(end.Add(tt.last)) {
			t.Fatalf("end %q: rows = %+v, total = %d, want %d ending at %s", tt.to, rows, total, tt.want, end.Add(tt.last))
		}
	}
}
