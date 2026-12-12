package storage

import (
	"fmt"
	"net/url"
	"strings"
)

// publicBase accepts a mount point on the API or an absolute CDN base URL.
// A URL with an origin belongs to the external file server.
func publicBase(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || strings.ContainsAny(raw, "?#") || u.RawPath != "" ||
		(!strings.HasPrefix(raw, "/") && !httpOrigin(u)) || strings.HasPrefix(raw, "//") {
		return "", fmt.Errorf("storage.public_url must be a path like /uploads or an HTTP(S) URL")
	}
	if u.Path != "" && u.Path != "/" {
		for _, part := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if !folderSegmentPattern.MatchString(part) {
				return "", fmt.Errorf("invalid path segment in storage.public_url")
			}
		}
	}
	base := strings.TrimRight(raw, "/")
	if base == "" {
		return "", fmt.Errorf("storage.public_url cannot be the root path")
	}
	return base, nil
}

func httpOrigin(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

func origin(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || !httpOrigin(u) || u.Path != "" || strings.ContainsAny(raw, "?#") {
		return ""
	}
	return raw
}

// ResolveURL keeps the stored URL independent of the request and of settings
// that may change between uploads. An absolute URL already has its own origin.
func ResolveURL(fileURL, resourceDomain, requestOrigin string) (domain, fullURL string) {
	domain = origin(resourceDomain)
	if !strings.HasPrefix(fileURL, "/") {
		return domain, fileURL
	}
	if domain != "" {
		return domain, domain + fileURL
	}
	return "", origin(requestOrigin) + fileURL
}
