// Package routeguard classifies PocketBase admin-only routes that must not be
// exposed on the public WatchLog web port.
package routeguard

import "strings"

// IsAdminPath reports whether path is a PocketBase admin UI or admin-only API
// route. The public port blocks these paths; they are served on the optional
// separate admin listener (-admin-addr).
func IsAdminPath(path string) bool {
	if path == "/_" || strings.HasPrefix(path, "/_/") {
		return true
	}
	switch path {
	case "/api/collections", "/api/collections/":
		return true
	case "/api/settings", "/api/settings/":
		return true
	}
	for _, prefix := range []string{
		"/api/logs", "/api/backups", "/api/cron", "/api/sql", "/api/admins",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	if strings.HasPrefix(path, "/api/collections/") {
		rest := strings.TrimPrefix(path, "/api/collections/")
		parts := strings.Split(rest, "/")
		if len(parts) == 0 || parts[0] == "" || parts[0] == "_superusers" {
			return true
		}
		// Collection schema management: /api/collections/{name} exactly.
		if len(parts) == 1 {
			return true
		}
	}
	return false
}
