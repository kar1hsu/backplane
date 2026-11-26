package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestTransactionJoinsOnlyItsOwnPool(t *testing.T) {
	type record struct{ ID uint }
	open := func() *gorm.DB {
		t.Helper()
		db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "app.db")))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = Close(db) })
		if err := db.AutoMigrate(&record{}); err != nil {
			t.Fatal(err)
		}
		return db
	}

	first, second := open(), open()
	rollback := errors.New("rollback first pool")
	err := Transaction(context.Background(), first, func(ctx context.Context) error {
		if err := Transaction(ctx, first, func(ctx context.Context) error {
			return WithContext(ctx, first).Create(&record{}).Error
		}); err != nil {
			return err
		}
		if err := Transaction(ctx, second, func(ctx context.Context) error {
			return WithContext(ctx, second).Create(&record{}).Error
		}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("transaction error = %v", err)
	}
	for db, want := range map[*gorm.DB]int64{first: 0, second: 1} {
		var count int64
		if err := db.Model(&record{}).Count(&count).Error; err != nil || count != want {
			t.Fatalf("record count = %d, %v; want %d", count, err, want)
		}
	}
}
