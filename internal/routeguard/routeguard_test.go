package routeguard

import "testing"

func TestIsAdminPath(t *testing.T) {
	blocked := []string{
		"/_",
		"/_/",
		"/_/auth",
		"/api/collections",
		"/api/collections/",
		"/api/collections/shows",
		"/api/collections/import",
		"/api/collections/_superusers",
		"/api/collections/_superusers/records",
		"/api/settings",
		"/api/settings/",
		"/api/logs",
		"/api/logs/123",
		"/api/backups",
		"/api/backups/create",
		"/api/cron",
		"/api/cron/jobs",
		"/api/sql",
		"/api/admins",
		"/api/collections/",
	}
	for _, p := range blocked {
		if !IsAdminPath(p) {
			t.Errorf("IsAdminPath(%q) = false, want true", p)
		}
	}
	allowed := []string{
		"/",
		"/spa/app.js",
		"/api/status",
		"/api/health",
		"/api/files/x.jpg",
		"/api/realtime",
		"/api/collections/users/records",
		"/api/collections/users/auth-with-password",
		"/api/collections/users/request-password-reset",
		"/api/collections/shows/records",
		"/api/collections/shows/records/1",
		"/api/collections/_superusersX/records",
	}
	for _, p := range allowed {
		if IsAdminPath(p) {
			t.Errorf("IsAdminPath(%q) = true, want false", p)
		}
	}
}
