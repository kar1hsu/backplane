package cache

// Global store instance, initialized via InitStore.
var store Store

func InitStore(s Store) {
	store = s
}

func GetStore() Store {
	return store
}

// ── System Config Cache ──
// All runtime configs share one Redis hash; each field is a config key. Reads go
// here first and fall back to DB on miss (see internal/setting).

const configHashKey = "config"

// GetConfigCache returns (value, true) on a cache hit. A miss or any Redis error
// returns ("", false) so the caller falls back to the DB.
func GetConfigCache(key string) (string, bool) {
	val, err := store.HGet(configHashKey, key)
	if err != nil {
		return "", false
	}
	return val, true
}

func SetConfigCache(key, value string) error {
	return store.HSet(configHashKey, key, value)
}

func DelConfigCache(key string) error {
	return store.HDel(configHashKey, key)
}

// RebuildConfigCache replaces the config hash during migration or an admin refresh.
func RebuildConfigCache(kv map[string]string) error {
	if err := store.Del(configHashKey); err != nil {
		return err
	}
	if len(kv) == 0 {
		return nil
	}
	return store.HSet(configHashKey, kv)
}
