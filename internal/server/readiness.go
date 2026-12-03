package server

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const readinessTimeout = 2 * time.Second

// Readiness checks the application's own connection pools. Redis clients
// opened by cache.Open respect the request's deadline, including socket I/O.
type Readiness struct {
	database *sql.DB
	redis    *redis.Client
}

type DependencyStatus struct {
	Database string `json:"database"`
	Redis    string `json:"redis"`
}

func (status DependencyStatus) Ready() bool {
	return status.Database == "up" && status.Redis == "up"
}

func NewReadiness(db *gorm.DB, client *redis.Client) (*Readiness, error) {
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	return &Readiness{database: pool, redis: client}, nil
}

func (r *Readiness) Check(ctx context.Context) DependencyStatus {
	status := DependencyStatus{Database: "down", Redis: "down"}
	if r == nil {
		return status
	}
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()
	// Independent checks ensure a slow database does not hide Redis's state.
	var checks sync.WaitGroup
	checks.Add(2)
	go func() {
		defer checks.Done()
		if r.database != nil && r.database.PingContext(ctx) == nil {
			status.Database = "up"
		}
	}()
	go func() {
		defer checks.Done()
		if r.redis != nil && r.redis.Ping(ctx).Err() == nil {
			status.Redis = "up"
		}
	}()
	checks.Wait()
	return status
}
