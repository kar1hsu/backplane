package cache

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/kar1hsu/backplane/internal/cache"
)

// ── Token Blacklist ──

func BlacklistToken(token string, expiration time.Duration) error {
	return cache.GetStore().Set("token:blacklist:"+token, "1", expiration)
}

func IsTokenBlacklisted(token string) bool {
	val, err := cache.GetStore().Get("token:blacklist:" + token)
	return err == nil && val == "1"
}

// ── User Permission Cache ──

const permCacheTTL = 10 * time.Minute

func permKey(userID uint) string {
	return fmt.Sprintf("perm:user:%d", userID)
}

func SetUserPermissions(userID uint, perms []string) error {
	data, err := json.Marshal(perms)
	if err != nil {
		return err
	}
	return cache.GetStore().Set(permKey(userID), string(data), permCacheTTL)
}

func GetUserPermissions(userID uint) ([]string, bool) {
	val, err := cache.GetStore().Get(permKey(userID))
	if err != nil {
		return nil, false
	}
	var perms []string
	if err := json.Unmarshal([]byte(val), &perms); err != nil {
		return nil, false
	}
	return perms, true
}

func ClearUserPermissions(userID uint) {
	_ = cache.GetStore().Del(permKey(userID))
}

func ClearAllPermissionCache() {
	store := cache.GetStore()
	keys, err := store.Scan("perm:user:*")
	if err != nil {
		return
	}
	for _, k := range keys {
		_ = store.Del(k)
	}
}

// ── Login Rate Limit ──

// Attempts are counted per (username, client IP). Usernames are normalized so
// case or padding variants — which MySQL's default collation resolves to the
// same account — share one counter instead of each getting a fresh budget.
func loginKey(username, ip string) string {
	return "login:fail:" + strings.ToLower(strings.TrimSpace(username)) + ":" + ip
}

// IncrLoginFail atomically counts one login attempt and returns the running
// total. The window slides: every attempt pushes the expiry out again.
func IncrLoginFail(username, ip string, window time.Duration) (int64, error) {
	k := loginKey(username, ip)
	store := cache.GetStore()
	count, err := store.Incr(k)
	if err != nil {
		return 0, err
	}
	if err := store.Expire(k, window); err != nil {
		_ = store.Del(k)
		return 0, err
	}
	return count, nil
}

// DecrLoginFail gives back an attempt counted by IncrLoginFail, for logins that
// failed on a server-side error rather than bad credentials.
func DecrLoginFail(username, ip string) {
	_, _ = cache.GetStore().Decr(loginKey(username, ip))
}

func ClearLoginFail(username, ip string) {
	_ = cache.GetStore().Del(loginKey(username, ip))
}

func GetLoginLockTTL(username, ip string) time.Duration {
	ttl, _ := cache.GetStore().TTL(loginKey(username, ip))
	return ttl
}
