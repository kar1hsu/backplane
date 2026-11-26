package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

// ReadCORSOrigins reads a service's origins, falling back to the shared legacy
// key only when the service key is absent. An explicit empty list is retained.
func ReadCORSOrigins(v *viper.Viper, key string) ([]string, error) {
	value := v.Get(key)
	if value == nil {
		key = "server.allow_origins"
		value = v.Get(key)
	}

	var origins []string
	switch values := value.(type) {
	case nil:
		return nil, nil
	case string:
		origins = strings.Split(values, ",")
	case []string:
		origins = slices.Clone(values)
	case []any:
		origins = make([]string, len(values))
		for i, item := range values {
			origin, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s[%d]: expected an origin string", key, i)
			}
			origins[i] = origin
		}
	default:
		return nil, fmt.Errorf("%s: expected a list of origins or a comma-separated string", key)
	}
	for i, origin := range origins {
		origins[i] = strings.TrimSpace(origin)
		if origins[i] == "" {
			return nil, fmt.Errorf("%s[%d]: origin must not be empty", key, i)
		}
	}
	return origins, nil
}
