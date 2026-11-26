package middleware

import (
	"fmt"
	"regexp"
	"strings"
)

var corsOriginPattern = regexp.MustCompile(`^/(.+)/[gimuy]?$`)

// ValidateCORSOriginPatterns catches malformed slash-delimited regexps before
// gin-contrib/cors lowercases, trims and compiles them on the request path.
func ValidateCORSOriginPatterns(origins []string) error {
	for _, origin := range origins {
		match := corsOriginPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(origin)))
		if match == nil {
			continue
		}
		if _, err := regexp.Compile(match[1]); err != nil {
			return fmt.Errorf("invalid origin pattern %q: %w", origin, err)
		}
	}
	return nil
}
