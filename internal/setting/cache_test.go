package setting

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/kar1hsu/backplane/internal/cache"
	"github.com/redis/go-redis/v9"
)

func TestConfigCache(t *testing.T) {
	redisServer := miniredis.RunT(t)
	cfgCache := testCache(t, redisServer, "test:")

	if err := cfgCache.Set("site.name", "Backplane"); err != nil {
		t.Fatal(err)
	}
	if got, ok := cfgCache.Get("site.name"); !ok || got != "Backplane" {
		t.Fatalf("Get() = %q, %v", got, ok)
	}
	if got := redisServer.HGet("test:config", "site.name"); got != "Backplane" {
		t.Fatalf("existing Redis hash contract: got %q", got)
	}
	if err := cfgCache.Delete("site.name"); err != nil {
		t.Fatal(err)
	}
	if _, hit := cfgCache.Get("site.name"); hit {
		t.Fatal("deleted field is still cached")
	}
}

func testCache(t *testing.T, redisServer *miniredis.Miniredis, prefix string) *Cache {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewCache(cache.NewRedisStore(client, prefix))
}
