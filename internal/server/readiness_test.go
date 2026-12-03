package server

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	redistestserver "github.com/alicebob/miniredis/v2/server"
	"github.com/glebarez/sqlite"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/kar1hsu/backplane/internal/config"
	"gorm.io/gorm"
)

func readinessFixture(t *testing.T) (*Readiness, *miniredis.Miniredis) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "readiness.db")))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	mini := miniredis.RunT(t)
	port, err := strconv.Atoi(mini.Port())
	if err != nil {
		t.Fatal(err)
	}
	client, err := cache.Open(t.Context(), config.RedisConfig{Host: "127.0.0.1", Port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	readiness, err := NewReadiness(db, client)
	if err != nil {
		t.Fatal(err)
	}
	return readiness, mini
}

func TestReadinessReportsDependencyFailureAndRecovery(t *testing.T) {
	ready, mini := readinessFixture(t)
	if got := ready.Check(t.Context()); !got.Ready() {
		t.Fatalf("connected dependencies = %+v", got)
	}
	mini.Close()
	if got := ready.Check(t.Context()); got.Database != "up" || got.Redis != "down" || got.Ready() {
		t.Fatalf("Redis failure = %+v", got)
	}
	if err := mini.Restart(); err != nil {
		t.Fatal(err)
	}
	if got := ready.Check(t.Context()); !got.Ready() {
		t.Fatalf("recovered Redis = %+v", got)
	}
	if err := ready.database.Close(); err != nil {
		t.Fatal(err)
	}
	if got := ready.Check(t.Context()); got.Database != "down" || got.Redis != "up" || got.Ready() {
		t.Fatalf("database failure = %+v", got)
	}
	var missing *Readiness
	if got := missing.Check(t.Context()); got.Ready() || got.Database != "down" || got.Redis != "down" {
		t.Fatalf("uninitialized readiness = %+v", got)
	}
}

func TestReadinessBoundsSlowDependenciesIndependently(t *testing.T) {
	for _, slow := range []string{"database", "redis"} {
		t.Run(slow, func(t *testing.T) {
			ready, mini := readinessFixture(t)
			want := DependencyStatus{Database: "down", Redis: "up"}
			if slow == "database" {
				ready.database.SetMaxOpenConns(1)
				conn, err := ready.database.Conn(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = conn.Close() }()
			} else {
				want = DependencyStatus{Database: "up", Redis: "down"}
				release := make(chan struct{})
				defer close(release)
				mini.Server().SetPreHook(func(_ *redistestserver.Peer, command string, _ ...string) bool {
					if strings.EqualFold(command, "PING") {
						<-release
					}
					return false
				})
			}
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			started := time.Now()
			got := ready.Check(ctx)
			if got != want || time.Since(started) > time.Second {
				t.Fatalf("slow %s = %+v after %s, want %+v within one second", slow, got, time.Since(started), want)
			}
		})
	}
}
