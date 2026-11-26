package cache

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestConfigCache(t *testing.T) {
	server := setupRedisStore(t)

	if err := RebuildConfigCache(map[string]string{"site.name": "Backplane", "feature.enabled": "true"}); err != nil {
		t.Fatalf("RebuildConfigCache() error = %v", err)
	}
	if value, ok := GetConfigCache("site.name"); !ok || value != "Backplane" {
		t.Fatalf("GetConfigCache() = %q, %v", value, ok)
	}
	if err := DelConfigCache("site.name"); err != nil {
		t.Fatalf("DelConfigCache() error = %v", err)
	}
	if _, ok := GetConfigCache("site.name"); ok {
		t.Fatal("DelConfigCache() left a cached value")
	}

	if server.DB(0).Keys() == nil {
		t.Fatal("test Redis should contain the remaining config hash")
	}
}

func setupRedisStore(t *testing.T) *miniredis.Miniredis {
	t.Helper()

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	previous := GetStore()
	InitStore(NewRedisStore(client, "test:"))
	t.Cleanup(func() {
		InitStore(previous)
		_ = client.Close()
	})
	return server
}
