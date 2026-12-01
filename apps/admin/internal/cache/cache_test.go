package cache

import (
	"reflect"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/redis/go-redis/v9"
)

func TestUserPermissionCache(t *testing.T) {
	sessions, _ := setupRedisStore(t)

	wantPermissions := []string{"system:user:list", "system:user:add"}
	if err := sessions.SetUserPermissions(7, wantPermissions); err != nil {
		t.Fatalf("SetUserPermissions() error = %v", err)
	}
	gotPermissions, ok := sessions.GetUserPermissions(7)
	if !ok || !reflect.DeepEqual(gotPermissions, wantPermissions) {
		t.Fatalf("GetUserPermissions() = %v, %v", gotPermissions, ok)
	}

	sessions.ClearUserPermissions(7)
	if _, ok := sessions.GetUserPermissions(7); ok {
		t.Fatal("ClearUserPermissions() left a cached value")
	}

	if err := sessions.SetUserPermissions(8, []string{"a"}); err != nil {
		t.Fatalf("SetUserPermissions(8) error = %v", err)
	}
	if err := sessions.SetUserPermissions(9, []string{"b"}); err != nil {
		t.Fatalf("SetUserPermissions(9) error = %v", err)
	}
	sessions.ClearAllPermissionCache()
	if _, ok := sessions.GetUserPermissions(8); ok {
		t.Fatal("ClearAllPermissionCache() left user 8 cached")
	}
	if _, ok := sessions.GetUserPermissions(9); ok {
		t.Fatal("ClearAllPermissionCache() left user 9 cached")
	}
}

func TestLoginLimiterAndTokenBlacklist(t *testing.T) {
	sessions, server := setupRedisStore(t)
	const window = 15 * time.Minute

	for attempt := int64(1); attempt <= 3; attempt++ {
		count, err := sessions.IncrLoginFail("admin", "127.0.0.1", window)
		if err != nil {
			t.Fatalf("IncrLoginFail() attempt %d error = %v", attempt, err)
		}
		if count != attempt {
			t.Fatalf("attempt %d count = %d", attempt, count)
		}
	}
	if ttl := sessions.GetLoginLockTTL("admin", "127.0.0.1"); ttl <= 0 || ttl > window {
		t.Fatalf("login lock TTL = %v", ttl)
	}

	// Case and padding variants share the counter.
	if count, _ := sessions.IncrLoginFail(" ADMIN ", "127.0.0.1", window); count != 4 {
		t.Fatalf("normalized username count = %d, want 4", count)
	}
	// Another IP has its own budget.
	if count, _ := sessions.IncrLoginFail("admin", "10.0.0.1", window); count != 1 {
		t.Fatalf("other IP count = %d, want 1", count)
	}

	sessions.DecrLoginFail("admin", "127.0.0.1")
	if count, _ := sessions.IncrLoginFail("admin", "127.0.0.1", window); count != 4 {
		t.Fatalf("count after DecrLoginFail = %d, want 4", count)
	}

	server.FastForward(window + time.Second)
	if count, _ := sessions.IncrLoginFail("admin", "127.0.0.1", window); count != 1 {
		t.Fatalf("count after the window expired = %d, want 1", count)
	}
	sessions.ClearLoginFail("admin", "127.0.0.1")
	if ttl := sessions.GetLoginLockTTL("admin", "127.0.0.1"); ttl > 0 {
		t.Fatalf("ClearLoginFail() left TTL %v", ttl)
	}

	if err := sessions.BlacklistToken("signed-token", time.Minute); err != nil {
		t.Fatalf("BlacklistToken() error = %v", err)
	}
	if revoked, err := sessions.IsTokenBlacklisted("signed-token"); err != nil || !revoked {
		t.Fatal("blacklisted token was not found")
	}
	server.FastForward(time.Minute + time.Second)
	if revoked, err := sessions.IsTokenBlacklisted("signed-token"); err != nil || revoked {
		t.Fatal("blacklisted token remained after its TTL expired")
	}
}

func setupRedisStore(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return New(cache.NewRedisStore(client, "test:")), server
}
