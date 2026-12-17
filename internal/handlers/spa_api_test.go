package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/models"
)

func mustTime(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func bearerRequest(method, path, token string, body any) *http.Request {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}

func decodeJSON(t *testing.T, w *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode JSON (status %d, body %q): %v", w.Code, w.Body.String(), err)
	}
}

func TestSPIAPIStatusAndMe(t *testing.T) {
	h, userID, token := newTestHandler(t)
	h.DB.SetSetting("setup_complete", "true")

	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()
	h.APIStatus(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	var status map[string]any
	decodeJSON(t, w, &status)
	if status["setup_complete"] != true {
		t.Errorf("setup_complete = %v", status["setup_complete"])
	}

	// Bearer PB token works on custom JSON APIs.
	req = bearerRequest("GET", "/api/me", token, nil)
	w = httptest.NewRecorder()
	h.APIMeGet(w, req)
	if w.Code != 200 {
		t.Fatalf("me status = %d body=%s", w.Code, w.Body.String())
	}
	var me map[string]any
	decodeJSON(t, w, &me)
	if int64(me["id"].(float64)) != userID || me["username"] != "testuser" {
		t.Errorf("unexpected me: %v", me)
	}

	req = bearerRequest("POST", "/api/me", token, map[string]any{
		"lang": "en", "theme": "dark", "region": "us", "email": "new@example.com",
	})
	w = httptest.NewRecorder()
	h.APIMeSave(w, req)
	if w.Code != 200 {
		t.Fatalf("me save status = %d body=%s", w.Code, w.Body.String())
	}
	if h.DB.GetUserLang(userID) != "en" || h.DB.GetUserTheme(userID) != "dark" || h.DB.GetUserRegion(userID) != "US" {
		t.Error("profile settings not updated")
	}
	if u, _ := h.DB.GetUserByID(userID); u.Email != "new@example.com" {
		t.Errorf("email = %q", u.Email)
	}
}

func TestSPIAPIDashboardTimelineCalendarUpcoming(t *testing.T) {
	h, userID, token := newTestHandler(t)
	showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 10, Name: "Test Show"})
	h.DB.FollowShow(userID, showID)
	h.DB.MarkEpisodeWatched(userID, showID, 1, 1)
	movieID, _ := h.DB.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Test Movie", Runtime: 90})
	h.DB.MarkMovieWatched(userID, movieID, mustTime("2024-05-02 10:00:00"))
	h.DB.UpsertUpcomingCache(showID, "Test Show", "", "Next Ep", 1, 2, "2099-01-01", "Overview")

	req := bearerRequest("GET", "/api/continue-watching/json", token, nil)
	w := httptest.NewRecorder()
	h.APIContinueWatchingJSON(w, req)
	if w.Code != 200 {
		t.Fatalf("continue status = %d body=%s", w.Code, w.Body.String())
	}
	var cw map[string]any
	decodeJSON(t, w, &cw)
	if _, ok := cw["items"]; !ok {
		t.Error("missing items in continue watching response")
	}

	req = bearerRequest("GET", "/api/timeline/json", token, nil)
	w = httptest.NewRecorder()
	h.APITimelineJSON(w, req)
	if w.Code != 200 {
		t.Fatalf("timeline status = %d body=%s", w.Code, w.Body.String())
	}
	var tl map[string]any
	decodeJSON(t, w, &tl)
	if len(tl["items"].([]any)) == 0 {
		t.Error("timeline returned no items")
	}

	req = bearerRequest("GET", "/api/calendar/json?month=2024-05", token, nil)
	w = httptest.NewRecorder()
	h.APICalendarJSON(w, req)
	if w.Code != 200 {
		t.Fatalf("calendar status = %d body=%s", w.Code, w.Body.String())
	}
	var cal map[string]any
	decodeJSON(t, w, &cal)
	if cal["month"] != "2024-05" || len(cal["items"].([]any)) == 0 {
		t.Errorf("unexpected calendar: %v", cal)
	}

	req = bearerRequest("GET", "/api/upcoming", token, nil)
	w = httptest.NewRecorder()
	h.APIUpcomingJSON(w, req)
	if w.Code != 200 {
		t.Fatalf("upcoming status = %d body=%s", w.Code, w.Body.String())
	}
	var up []map[string]any
	decodeJSON(t, w, &up)
	if len(up) != 1 || up[0]["episode_name"] != "Next Ep" {
		t.Errorf("unexpected upcoming: %v", up)
	}

	req = bearerRequest("GET", "/api/tmdb/search?q=Test", token, nil)
	w = httptest.NewRecorder()
	h.APITMDBSearch(w, req)
	if w.Code != 200 {
		t.Fatalf("search status = %d body=%s", w.Code, w.Body.String())
	}
	var sr map[string]any
	decodeJSON(t, w, &sr)
	if len(sr["shows"].([]any)) != 1 {
		t.Errorf("search shows = %v", sr["shows"])
	}
}

func TestSPIAPIAdmin(t *testing.T) {
	h, _, token := newTestHandler(t)

	req := bearerRequest("GET", "/api/admin", token, nil)
	w := httptest.NewRecorder()
	h.APIAdminGet(w, req)
	if w.Code != 200 {
		t.Fatalf("admin get status = %d body=%s", w.Code, w.Body.String())
	}

	req = bearerRequest("POST", "/api/admin", token, map[string]any{
		"watchlog_url":         "https://watch.example.com/",
		"registration_enabled": false,
		"password_enabled":     true,
		"magic_link_enabled":   false,
		"default_login":        "password",
	})
	w = httptest.NewRecorder()
	h.APIAdminSave(w, req)
	if w.Code != 200 {
		t.Fatalf("admin save status = %d body=%s", w.Code, w.Body.String())
	}
	if h.DB.GetSetting("auth_registration") != "disabled" || h.DB.GetSetting("watchlog_url") != "https://watch.example.com" {
		t.Error("admin settings not saved")
	}

	req = bearerRequest("POST", "/api/admin/invites", token, map[string]any{"email": "invitee@example.com"})
	w = httptest.NewRecorder()
	h.APIAdminInvite(w, req)
	if w.Code != 200 {
		t.Fatalf("invite status = %d body=%s", w.Code, w.Body.String())
	}
	var inv map[string]any
	decodeJSON(t, w, &inv)
	if inv["invite_link"] == nil {
		t.Error("missing invite_link")
	}
	pending, _ := h.DB.ListPendingInvitations()
	if len(pending) != 1 {
		t.Fatalf("pending invites = %d", len(pending))
	}

	req = bearerRequest("DELETE", "/api/admin/invites/1", token, nil)
	req.SetPathValue("id", "1")
	w = httptest.NewRecorder()
	h.APIAdminRevokeInvite(w, req)
	if w.Code != 200 {
		t.Fatalf("revoke status = %d", w.Code)
	}
	pending, _ = h.DB.ListPendingInvitations()
	if len(pending) != 0 {
		t.Error("invite not revoked")
	}

	hash, _ := auth.HashPassword("pass1234")
	uid2, _ := h.DB.CreateUser("other", hash)
	req = bearerRequest("POST", "/api/admin/users/2/block", token, nil)
	req.SetPathValue("id", "2")
	w = httptest.NewRecorder()
	h.APIAdminToggleBlock(w, req)
	if w.Code != 200 || !h.DB.IsUserBlocked(uid2) {
		t.Errorf("block failed status=%d blocked=%v", w.Code, h.DB.IsUserBlocked(uid2))
	}
	req = bearerRequest("DELETE", "/api/admin/users/2", token, nil)
	req.SetPathValue("id", "2")
	w = httptest.NewRecorder()
	h.APIAdminDeleteUser(w, req)
	if w.Code != 200 {
		t.Fatalf("delete user status = %d", w.Code)
	}
	if _, err := h.DB.GetUserByID(uid2); err == nil {
		t.Error("user not deleted")
	}
}
