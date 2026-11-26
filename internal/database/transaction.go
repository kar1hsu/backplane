package database

import (
	"context"

	"gorm.io/gorm"
)

// The pool is part of the key so unrelated databases used with the same
// context cannot accidentally join each other's transactions.
type txKey struct{ pool *gorm.DB }

// WithContext returns the current transaction for this pool, or the pool itself.
func WithContext(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txKey{db}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return db.WithContext(ctx)
}

// Transaction joins an enclosing transaction on the same pool. Repositories
// using WithContext see the transaction until fn returns.
func Transaction(ctx context.Context, db *gorm.DB, fn func(context.Context) error) error {
	key := txKey{db}
	if _, ok := ctx.Value(key).(*gorm.DB); ok {
		return fn(ctx)
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, key, tx))
	})
}
