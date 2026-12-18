package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/models"
)

func TestCoverageSPASetupMagicInvite(t *testing.T) {
	t.Run("APISetup branches", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/setup", strings.NewReader("{"))
		w := httptest.NewRecorder()
		h.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid body status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/setup", "", map[string]any{"step": "1"})
		w = httptest.NewRecorder()
		h.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("setup already started status = %d", w.Code)
		}

		h2, _, _ := newTestHandler(t)
		h2.DB.DeleteUser(1)
		req = bearerRequest("POST", "/api/setup", "", map[string]any{
			"step": "1", "username": "", "email": "a@b.com",
			"password": "password123", "password_confirm": "password123",
		})
		w = httptest.NewRecorder()
		h2.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid setup data status = %d", w.Code)
		}

		longPass := strings.Repeat("a", 80)
		req = bearerRequest("POST", "/api/setup", "", map[string]any{
			"step": "1", "username": "admin2", "email": "a2@b.com",
			"password": longPass, "password_confirm": longPass,
		})
		w = httptest.NewRecorder()
		h2.APISetup(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("hash failed status = %d", w.Code)
		}

		abortWrites(t, h2, "users", "INSERT")
		req = bearerRequest("POST", "/api/setup", "", map[string]any{
			"step": "1", "username": "admin2", "email": "a2@b.com",
			"password": "password123", "password_confirm": "password123",
		})
		w = httptest.NewRecorder()
		h2.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("create user failed status = %d", w.Code)
		}

		// Step 2 auth / validation / toggles.
		h3, _, token := newTestHandler(t)
		req = bearerRequest("POST", "/api/setup", "", map[string]any{"step": "2"})
		w = httptest.NewRecorder()
		h3.APISetup(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("step2 unauth status = %d", w.Code)
		}
		hash, _ := auth.HashPassword("password123")
		uid2, _ := h3.DB.CreateUser("user2", hash)
		token2 := h3.Sessions.Create(uid2)
		req = bearerRequest("POST", "/api/setup", token2, map[string]any{"step": "2"})
		w = httptest.NewRecorder()
		h3.APISetup(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("step2 non-admin status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/setup", token, map[string]any{"step": "2", "smtp_url": "ftp://bad"})
		w = httptest.NewRecorder()
		h3.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("step2 invalid smtp status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/setup", token, map[string]any{
			"step": "2", "tmdb_key": "abcdef", "registration_enabled": false,
		})
		w = httptest.NewRecorder()
		h3.APISetup(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("step2 tmdb/toggles status=%d body=%s", w.Code, w.Body.String())
		}
		if h3.TMDB == nil || !h3.TMDB.Enabled() {
			t.Error("TMDB client not configured by setup")
		}
		req = bearerRequest("POST", "/api/setup", token, map[string]any{"step": "9"})
		w = httptest.NewRecorder()
		h3.APISetup(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid step status = %d", w.Code)
		}
	})

	t.Run("APIMagicLogin branches", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		h.DB.SetSetting("auth_magic_link", "disabled")
		req := httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"x"}`))
		w := httptest.NewRecorder()
		h.APIMagicLogin(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("magic disabled status = %d", w.Code)
		}

		h2, _, _ := newTestHandler(t)
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"x"}`))
		w = httptest.NewRecorder()
		h2.APIMagicLogin(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("smtp disabled status = %d", w.Code)
		}

		configureSMTP(h2)
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader("{"))
		w = httptest.NewRecorder()
		h2.APIMagicLogin(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid body status = %d", w.Code)
		}
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":""}`))
		w = httptest.NewRecorder()
		h2.APIMagicLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("empty username status = %d", w.Code)
		}
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"nobody"}`))
		w = httptest.NewRecorder()
		h2.APIMagicLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("unknown user status = %d", w.Code)
		}

		h3, _, _ := newTestHandler(t)
		configureSMTP(h3)
		h3.DB.UpdateUserEmail(1, "test@example.com")
		abortWrites(t, h3, "magic_links", "INSERT")
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"testuser"}`))
		w = httptest.NewRecorder()
		h3.APIMagicLogin(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("magic link create error status = %d", w.Code)
		}

		h4, _, _ := newTestHandler(t)
		configureSMTP(h4)
		h4.DB.UpdateUserEmail(1, "test@example.com")
		bindMailer(t, h4, errors.New("mail failed"))
		req = httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"testuser"}`))
		w = httptest.NewRecorder()
		h4.APIMagicLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("magic mail error status = %d", w.Code)
		}
	})

	t.Run("magic auth and invite branches", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := httptest.NewRequest("GET", "/api/auth/magic?token=bad", nil)
		w := httptest.NewRecorder()
		h.APIMagicAuth(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("magic auth invalid status = %d", w.Code)
		}
		req = httptest.NewRequest("GET", "/api/invite?token=bad", nil)
		w = httptest.NewRecorder()
		h.APIInviteGet(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invite get invalid status = %d", w.Code)
		}

		req = httptest.NewRequest("POST", "/api/invite", strings.NewReader("{"))
		w = httptest.NewRecorder()
		h.APIInviteAccept(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invite accept invalid body status = %d", w.Code)
		}

		h.DB.CreateInvitation("cov@example.com", "inv-cov", time.Now().Add(time.Hour))
		cases := []struct {
			name   string
			body   string
			status int
		}{
			{"invalid invitation", `{"token":"bad","username":"u"}`, http.StatusBadRequest},
			{"username required", `{"token":"inv-cov","username":" "}`, http.StatusBadRequest},
			{"password too short", `{"token":"inv-cov","username":"cov","password":"short"}`, http.StatusBadRequest},
			{"hash failed", `{"token":"inv-cov","username":"cov","password":"` + strings.Repeat("a", 80) + `"}`, http.StatusInternalServerError},
			{"username taken", `{"token":"inv-cov","username":"testuser","password":"password123"}`, http.StatusBadRequest},
		}
		for _, tc := range cases {
			req = httptest.NewRequest("POST", "/api/invite", strings.NewReader(tc.body))
			w = httptest.NewRecorder()
			h.APIInviteAccept(w, req)
			if w.Code != tc.status {
				t.Errorf("%s: status=%d want=%d body=%s", tc.name, w.Code, tc.status, w.Body.String())
			}
		}
	})
}

func TestCoverageSPAMeTimelineSearchAdmin(t *testing.T) {
	t.Run("me save invalid body", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/me", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APIMeSave(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected decode error, got status %d", w.Code)
		}
	})

	t.Run("JSON endpoints empty and fallback branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("GET", "/api/continue-watching/json?page=0", token, nil)
		w := httptest.NewRecorder()
		h.APIContinueWatchingJSON(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("continue page status = %d", w.Code)
		}
		req = bearerRequest("GET", "/api/upcoming", token, nil)
		w = httptest.NewRecorder()
		h.APIUpcomingJSON(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("upcoming empty status = %d", w.Code)
		}
		req = bearerRequest("GET", "/api/timeline/json?limit=5000", token, nil)
		w = httptest.NewRecorder()
		h.APITimelineJSON(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("timeline invalid limit status = %d", w.Code)
		}
		req = bearerRequest("GET", "/api/timeline/json?from=2024-01-01&to=2024-01-02", token, nil)
		w = httptest.NewRecorder()
		h.APITimelineJSON(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("timeline range status = %d", w.Code)
		}
		req = bearerRequest("GET", "/api/calendar/json?month=bad", token, nil)
		w = httptest.NewRecorder()
		h.APICalendarJSON(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("calendar fallback status = %d", w.Code)
		}
	})

	t.Run("TMDBSearch enabled", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		h.DB.UpsertShow(models.Show{ExternalID: 50, Name: "Many Show", TMDBID: 100})
		h.DB.UpsertMovie(models.Movie{ExternalID: "many-movie", Name: "Many Movie", TMDBID: 200})
		req := bearerRequest("GET", "/api/tmdb/search?q=Many", token, nil)
		w := httptest.NewRecorder()
		h.APITMDBSearch(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "tmdb_shows") {
			t.Errorf("tmdb search status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("admin save and invite branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/admin", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APIAdminSave(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("admin save invalid body status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/admin", token, map[string]any{"smtp_url": "ftp://bad"})
		w = httptest.NewRecorder()
		h.APIAdminSave(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("admin save invalid smtp status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/admin", token, map[string]any{
			"tmdb_key": "abcdefgh", "smtp_url": "smtp://user:pass@localhost:2525/watchlog@example.com",
		})
		w = httptest.NewRecorder()
		h.APIAdminSave(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "tmdb_key_hint") || !strings.Contains(w.Body.String(), "smtp_display") {
			t.Errorf("admin save status=%d body=%s", w.Code, w.Body.String())
		}

		req = httptest.NewRequest("POST", "/api/admin/invites", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w = httptest.NewRecorder()
		h.APIAdminInvite(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("admin invite invalid body status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/admin/invites", token, map[string]any{"email": "bad"})
		w = httptest.NewRecorder()
		h.APIAdminInvite(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("admin invite invalid email status = %d", w.Code)
		}
		h.DB.UpdateUserEmail(1, "taken@example.com")
		req = bearerRequest("POST", "/api/admin/invites", token, map[string]any{"email": "taken@example.com"})
		w = httptest.NewRecorder()
		h.APIAdminInvite(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("admin invite existing email status = %d", w.Code)
		}

		h2, _, token2 := newTestHandler(t)
		abortWrites(t, h2, "invitations", "INSERT")
		req = bearerRequest("POST", "/api/admin/invites", token2, map[string]any{"email": "new@example.com"})
		w = httptest.NewRecorder()
		h2.APIAdminInvite(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("admin invite DB error status = %d", w.Code)
		}

		h3, _, token3 := newTestHandler(t)
		configureSMTP(h3)
		bindMailer(t, h3, errors.New("smtp failed"))
		req = bearerRequest("POST", "/api/admin/invites", token3, map[string]any{"email": "new@example.com"})
		w = httptest.NewRecorder()
		h3.APIAdminInvite(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("admin invite mail error status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/admin/users/1/block", token, nil)
		req.SetPathValue("id", "1")
		w = httptest.NewRecorder()
		h.APIAdminToggleBlock(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("block admin status = %d", w.Code)
		}
		req = bearerRequest("DELETE", "/api/admin/users/1", token, nil)
		req.SetPathValue("id", "1")
		w = httptest.NewRecorder()
		h.APIAdminDeleteUser(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("delete admin status = %d", w.Code)
		}
	})
}
