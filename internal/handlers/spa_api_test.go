package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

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

func TestPublicURLAndMagicLoginByEmail(t *testing.T) {
	h, _, _ := newTestHandler(t)
	req := httptest.NewRequest("GET", "/magic-login", nil)
	req.Host = "watch.local"

	h.DB.SetSetting("watchlog_url", "")
	if got := h.publicURL(req, "/magic-login?token=a"); got != "http://watch.local/magic-login?token=a" {
		t.Errorf("publicURL fallback http = %q", got)
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := h.publicURL(req, "/magic-login?token=a"); got != "https://watch.local/magic-login?token=a" {
		t.Errorf("publicURL fallback https = %q", got)
	}
	h.DB.SetSetting("watchlog_url", "https://watch.example.com/")
	if got := h.publicURL(req, "/magic-login?token=a"); got != "https://watch.example.com/magic-login?token=a" {
		t.Errorf("publicURL configured = %q", got)
	}

	configureSMTP(h)
	h.DB.UpdateUserEmail(1, "test@example.com")
	sent := bindMailer(t, h, nil)
	body := httptest.NewRequest("POST", "/api/magic-login", strings.NewReader(`{"username":"TEST@example.com"}`))
	body.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.APIMagicLogin(w, body)
	if w.Code != 200 || *sent != 1 {
		t.Fatalf("magic login by email status=%d sent=%d body=%s", w.Code, *sent, w.Body.String())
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

func TestSPIAPISetupMagicAndInvite(t *testing.T) {
	h, _, token := newTestHandler(t)
	var sent int
	h.DB.App().OnMailerSend().BindFunc(func(e *core.MailerEvent) error { sent++; return nil })

	// Step 2 of setup with admin token.
	req := bearerRequest("POST", "/api/setup", token, map[string]any{
		"step": "2", "smtp_url": "smtp://user:pass@localhost:2525/watchlog@example.com",
		"watchlog_url": "https://watch.example.com/", "registration_enabled": true,
		"password_enabled": true, "magic_link_enabled": true, "default_login": "password",
	})
	w := httptest.NewRecorder()
	h.APISetup(w, req)
	if w.Code != 200 {
		t.Fatalf("setup step2 status = %d body=%s", w.Code, w.Body.String())
	}
	if h.DB.GetSetting("setup_complete") != "true" {
		t.Error("setup_complete not set")
	}
	if !h.DB.App().Settings().SMTP.Enabled || h.DB.App().Settings().SMTP.Host != "localhost" {
		t.Error("SMTP config not synced to PocketBase")
	}

	// Magic login request + token consumption.
	h.DB.UpdateUserEmail(1, "test@example.com")
	req = httptest.NewRequest("POST", "/api/magic-login", bytes.NewBufferString(`{"username":"testuser"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.APIMagicLogin(w, req)
	if w.Code != 200 || sent != 1 {
		t.Fatalf("magic login status=%d sent=%d body=%s", w.Code, sent, w.Body.String())
	}
	var magicToken string
	rows, err := h.DB.RawQuery("SELECT token FROM magic_links WHERE user_id = 1 ORDER BY id DESC LIMIT 1")
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		rows.Scan(&magicToken)
	}
	rows.Close()
	if magicToken == "" {
		t.Fatal("magic link token not created")
	}
	req = httptest.NewRequest("GET", "/api/auth/magic?token="+magicToken, nil)
	w = httptest.NewRecorder()
	h.APIMagicAuth(w, req)
	if w.Code != 200 {
		t.Fatalf("magic auth status = %d body=%s", w.Code, w.Body.String())
	}
	var authResp map[string]any
	decodeJSON(t, w, &authResp)
	if authResp["token"] == nil {
		t.Error("magic auth did not return token")
	}

	// Invitation get + accept.
	invToken := auth.GenerateToken()
	if _, err := h.DB.CreateInvitation("invited@example.com", invToken, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/invite?token="+invToken, nil)
	w = httptest.NewRecorder()
	h.APIInviteGet(w, req)
	if w.Code != 200 {
		t.Fatalf("invite get status = %d", w.Code)
	}
	req = httptest.NewRequest("POST", "/api/invite", bytes.NewBufferString(`{"token":"`+invToken+`","username":"invited","password":"pass12345"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.APIInviteAccept(w, req)
	if w.Code != 200 {
		t.Fatalf("invite accept status = %d body=%s", w.Code, w.Body.String())
	}
	if _, err := h.DB.GetUserByUsername("invited"); err != nil {
		t.Error("invited user not created")
	}

	// Fresh DB: setup step 1 creates the admin user and returns a PB token.
	h2, _, _ := newTestHandler(t)
	h2.DB.DeleteUser(1)
	req = httptest.NewRequest("POST", "/api/setup", bytes.NewBufferString(`{"step":"1","username":"admin2","email":"a2@example.com","password":"password123","password_confirm":"password123"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h2.APISetup(w, req)
	if w.Code != 200 {
		t.Fatalf("setup step1 status = %d body=%s", w.Code, w.Body.String())
	}
	var setupResp map[string]any
	decodeJSON(t, w, &setupResp)
	if setupResp["token"] == nil || setupResp["user"] == nil {
		t.Errorf("setup step1 response missing token/user: %v", setupResp)
	}
	if _, err := h2.DB.GetUserByUsername("admin2"); err != nil {
		t.Error("admin2 not created")
	}
}

func multipartFileRequest(t *testing.T, path, token, field, filename string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(content)
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func TestSPIAPIImportsAndBackup(t *testing.T) {
	h, userID, token := newTestHandler(t)
	h.DB.SetSetting("setup_complete", "true")

	// TVTime ZIP import.
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, _ := zw.Create("followed_tv_show.csv")
	w.Write([]byte("tv_show_id,tv_show_name,active,archived,created_at\n900,\"Zip Show\",1,0,2024-01-02 03:04:05\n"))
	zw.Close()
	req := multipartFileRequest(t, "/api/import", token, "zipfile", "tvtime.zip", zipBuf.Bytes())
	rec := httptest.NewRecorder()
	h.APIImportTVTime(rec, req)
	if rec.Code != 200 {
		t.Fatalf("TVTime import status = %d body=%s", rec.Code, rec.Body.String())
	}
	var impRes map[string]any
	decodeJSON(t, rec, &impRes)
	if impRes["status"] != "ok" {
		t.Errorf("TVTime import status = %v", impRes)
	}
	shows, _ := h.DB.GetUserShowsSorted(userID, "name")
	if len(shows) != 1 || shows[0].Name != "Zip Show" {
		t.Errorf("TVTime import did not import show: %+v", shows)
	}

	// Netflix history: analyze -> list -> get -> update change -> apply -> delete.
	showID := shows[0].ID
	h.DB.MarkEpisodeWatched(userID, showID, 1, 1)
	csv := []byte("Title,Date\n\"Zip Show: Temporada 1: Episodio 1\",\"1/2/24\"\n")
	req = multipartFileRequest(t, "/api/import/history", token, "csvfile", "ViewingHistory.csv", csv)
	rec = httptest.NewRecorder()
	h.APIHistoryAnalyze(rec, req)
	if rec.Code != 200 {
		t.Fatalf("history analyze status = %d body=%s", rec.Code, rec.Body.String())
	}
	var histRes map[string]any
	decodeJSON(t, rec, &histRes)
	batchID := int64(histRes["batch_id"].(float64))
	if batchID == 0 {
		t.Fatal("batch id not returned")
	}

	req = bearerRequest("GET", "/api/import/history", token, nil)
	rec = httptest.NewRecorder()
	h.APIHistoryList(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ViewingHistory.csv") {
		t.Errorf("history list status=%d body=%s", rec.Code, rec.Body.String())
	}

	req = bearerRequest("GET", "/api/import/history/"+itoa(batchID), token, nil)
	req.SetPathValue("id", itoa(batchID))
	rec = httptest.NewRecorder()
	h.APIHistoryGet(rec, req)
	if rec.Code != 200 {
		t.Fatalf("history get status = %d body=%s", rec.Code, rec.Body.String())
	}
	var batchRes map[string]any
	decodeJSON(t, rec, &batchRes)
	changes := batchRes["changes"].([]any)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	changeID := int64(changes[0].(map[string]any)["id"].(float64))

	req = bearerRequest("POST", "/api/import/history/"+itoa(batchID)+"/change/"+itoa(changeID), token, map[string]any{"selected": true, "new_date": "2024-01-02"})
	req.SetPathValue("id", itoa(batchID))
	req.SetPathValue("cid", itoa(changeID))
	rec = httptest.NewRecorder()
	h.APIHistoryUpdateChange(rec, req)
	if rec.Code != 200 {
		t.Fatalf("update change status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = bearerRequest("POST", "/api/import/history/"+itoa(batchID)+"/apply", token, nil)
	req.SetPathValue("id", itoa(batchID))
	rec = httptest.NewRecorder()
	h.APIHistoryApply(rec, req)
	if rec.Code != 200 {
		t.Fatalf("apply status = %d body=%s", rec.Code, rec.Body.String())
	}
	var applyRes map[string]any
	decodeJSON(t, rec, &applyRes)
	if int(applyRes["applied"].(float64)) != 1 {
		t.Errorf("applied = %v, want 1", applyRes["applied"])
	}
	if bkp, _ := applyRes["backup"].(string); bkp == "" {
		t.Error("backup path missing")
	} else if _, err := os.Stat(bkp); err != nil {
		t.Errorf("PocketBase backup file missing: %v", err)
	}

	req = bearerRequest("DELETE", "/api/import/history/"+itoa(batchID), token, nil)
	req.SetPathValue("id", itoa(batchID))
	rec = httptest.NewRecorder()
	h.APIHistoryDelete(rec, req)
	if rec.Code != 200 {
		t.Fatalf("delete batch status = %d", rec.Code)
	}
	batches, _ := h.DB.ListImportBatches(userID)
	if len(batches) != 0 {
		t.Error("batch not deleted")
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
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
