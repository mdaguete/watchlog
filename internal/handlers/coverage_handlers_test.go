package handlers

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func TestCoverageUnauthGuards(t *testing.T) {
	h, _, _ := newTestHandler(t)
	handlers := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"APIFillAired", h.APIFillAired},
		{"APIFetchTMDB", h.APIFetchTMDB},
		{"APIFetchAllTMDB", h.APIFetchAllTMDB},
		{"APIAddShowFromTMDB", h.APIAddShowFromTMDB},
		{"APIAddMovieFromTMDB", h.APIAddMovieFromTMDB},
		{"APICreateKey", h.APICreateKey},
		{"APIDeleteKey", h.APIDeleteKey},
		{"APIMeGet", h.APIMeGet},
		{"APIMeSave", h.APIMeSave},
		{"APIContinueWatchingJSON", h.APIContinueWatchingJSON},
		{"APIUpcomingJSON", h.APIUpcomingJSON},
		{"APITimelineJSON", h.APITimelineJSON},
		{"APICalendarJSON", h.APICalendarJSON},
		{"APITMDBSearch", h.APITMDBSearch},
		{"APIAdminGet", h.APIAdminGet},
		{"APIAdminSave", h.APIAdminSave},
		{"APIAdminInvite", h.APIAdminInvite},
		{"APIAdminRevokeInvite", h.APIAdminRevokeInvite},
		{"APIAdminToggleBlock", h.APIAdminToggleBlock},
		{"APIAdminDeleteUser", h.APIAdminDeleteUser},
		{"APIImportTVTime", h.APIImportTVTime},
		{"APIHistoryList", h.APIHistoryList},
		{"APIHistoryAnalyze", h.APIHistoryAnalyze},
		{"APIHistoryGet", h.APIHistoryGet},
		{"APIHistoryUpdateChange", h.APIHistoryUpdateChange},
		{"APIHistoryApply", h.APIHistoryApply},
		{"APIHistoryDelete", h.APIHistoryDelete},
		{"APIHistoryTMDBSearch", h.APIHistoryTMDBSearch},
		{"APIHistoryResolve", h.APIHistoryResolve},
	}
	for _, tc := range handlers {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/x", nil)
			req.SetPathValue("id", "1")
			req.SetPathValue("cid", "1")
			w := httptest.NewRecorder()
			tc.fn(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", w.Code)
			}
		})
	}
}

func TestCoverageInvalidIDs(t *testing.T) {
	h, _, token := newTestHandler(t)
	h.TMDB = tmdbClientForTests()
	handlers := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"APIFillAired", h.APIFillAired},
		{"APIFetchTMDB", h.APIFetchTMDB},
		{"APIDeleteKey", h.APIDeleteKey},
		{"APIHistoryGet", h.APIHistoryGet},
		{"APIHistoryUpdateChange", h.APIHistoryUpdateChange},
		{"APIHistoryApply", h.APIHistoryApply},
		{"APIHistoryDelete", h.APIHistoryDelete},
		{"APIHistoryTMDBSearch", h.APIHistoryTMDBSearch},
		{"APIHistoryResolve", h.APIHistoryResolve},
		{"APIAdminRevokeInvite", h.APIAdminRevokeInvite},
		{"APIAdminToggleBlock", h.APIAdminToggleBlock},
		{"APIAdminDeleteUser", h.APIAdminDeleteUser},
	}
	for _, tc := range handlers {
		t.Run(tc.name, func(t *testing.T) {
			req := bearerRequest("POST", "/api/x", token, nil)
			req.SetPathValue("id", "bad")
			req.SetPathValue("cid", "bad")
			w := httptest.NewRecorder()
			tc.fn(w, req)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", w.Code)
			}
		})
	}
}

func tmdbClientForTests() *tmdb.Client {
	return tmdb.NewClient("key")
}

func TestCoverageAuthAndMailBranches(t *testing.T) {
	t.Run("invalid session token", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := authedRequest("GET", "/api/me", "not-a-real-token", nil)
		w := httptest.NewRecorder()
		h.APIMeGet(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
	})

	t.Run("SMTP helpers error paths", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		h.DB.SetSetting("smtp_url", "ftp://bad")
		if cfg := h.getSMTPConfig(); cfg.Configured() {
			t.Errorf("invalid SMTP config should not be configured: %+v", cfg)
		}
		h.syncMailSettings()
		if err := h.sendMail("to@example.com", "subj", "body"); err == nil {
			t.Error("expected sendMail error with invalid SMTP setting")
		}
	})

	t.Run("non-admin API forbidden", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		hash, _ := auth.HashPassword("password123")
		uid2, _ := h.DB.CreateUser("user2", hash)
		token2 := h.Sessions.Create(uid2)
		req := bearerRequest("GET", "/api/admin", token2, nil)
		w := httptest.NewRecorder()
		h.APIAdminGet(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("non-admin API status = %d", w.Code)
		}
	})
}

func TestCoverageAPIBranches(t *testing.T) {
	t.Run("fill aired branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		req := authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		w := httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("fill aired JSON status = %d", w.Code)
		}
		// Missing show.
		req = authedRequest("POST", "/api/shows/9999/fill-aired", token, nil)
		req.SetPathValue("id", "9999")
		w = httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("fill aired missing status = %d", w.Code)
		}
	})

	t.Run("fill aired TMDB refresh error", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show", TMDBID: 999})
		req := authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		w := httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("fill aired refresh error status = %d", w.Code)
		}
	})

	t.Run("fill aired backup error", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		breakBackups(t, h)
		req := authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		w := httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("fill aired backup error status = %d", w.Code)
		}
	})

	t.Run("fill aired DB error", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		execTestSQL(t, h, "DROP TABLE episode_details")
		req := authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		w := httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("fill aired DB error status = %d", w.Code)
		}
	})

	t.Run("TMDB disabled branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		cases := []struct {
			name string
			fn   func(http.ResponseWriter, *http.Request)
		}{
			{"APIFetchTMDB", h.APIFetchTMDB},
			{"APIFetchAllTMDB", h.APIFetchAllTMDB},
			{"APIAddShowFromTMDB", h.APIAddShowFromTMDB},
			{"APIAddMovieFromTMDB", h.APIAddMovieFromTMDB},
		}
		for _, tc := range cases {
			req := bearerRequest("POST", "/api/tmdb/x", token, nil)
			w := httptest.NewRecorder()
			tc.fn(w, req)
			if w.Code != http.StatusServiceUnavailable {
				t.Errorf("%s disabled status = %d, want 503", tc.name, w.Code)
			}
		}
	})

	t.Run("fetch TMDB error branches", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)

		req := bearerRequest("POST", "/api/shows/9999/fetch-tmdb", token, nil)
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIFetchTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing show status = %d", w.Code)
		}

		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show", TMDBID: 999})
		req = bearerRequest("POST", "/api/shows/1/fetch-tmdb", token, nil)
		req.SetPathValue("id", itoa(showID))
		w = httptest.NewRecorder()
		h.APIFetchTMDB(w, req)
		if w.Code != http.StatusBadGateway {
			t.Errorf("refresh failed status = %d", w.Code)
		}

		show2, _ := h.DB.UpsertShow(models.Show{ExternalID: 200, Name: "Fail Show"})
		req = bearerRequest("POST", "/api/shows/2/fetch-tmdb", token, nil)
		req.SetPathValue("id", itoa(show2))
		w = httptest.NewRecorder()
		h.APIFetchTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("resolve failed status = %d", w.Code)
		}
	})

	t.Run("fetch all TMDB full loops", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		h.DB.UpsertShow(models.Show{ExternalID: 100, Name: "Good Show"})
		h.DB.UpsertShow(models.Show{ExternalID: 200, Name: "Fail Show"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "good", Name: "Good Movie", ReleaseDate: "2020-01-01"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "fail", Name: "Fail Movie"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "broken", Name: "Broken Movie"})

		req := bearerRequest("POST", "/api/tmdb/fetch-all", token, nil)
		w := httptest.NewRecorder()
		h.APIFetchAllTMDB(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("fetch all status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("add show/movie from TMDB error and success", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)

		req := bearerRequest("POST", "/api/tmdb/add-show", token, map[string]int{"tmdb_id": 999})
		w := httptest.NewRecorder()
		h.APIAddShowFromTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("add show missing status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/tmdb/add-show", token, map[string]int{"tmdb_id": 10})
		w = httptest.NewRecorder()
		h.APIAddShowFromTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"ok"`) {
			t.Errorf("add show status=%d body=%s", w.Code, w.Body.String())
		}

		req = bearerRequest("POST", "/api/tmdb/add-movie", token, map[string]int{"tmdb_id": 999})
		w = httptest.NewRecorder()
		h.APIAddMovieFromTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("add movie missing status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/tmdb/add-movie", token, map[string]int{"tmdb_id": 20})
		w = httptest.NewRecorder()
		h.APIAddMovieFromTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"ok"`) {
			t.Errorf("add movie status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("create and delete API key branches", func(t *testing.T) {
		h, userID, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/keys", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APICreateKey(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "wl_") {
			t.Errorf("create default key status=%d body=%s", w.Code, w.Body.String())
		}
		req = httptest.NewRequest("POST", "/api/keys", strings.NewReader("key_name=custom&scopes=read&scopes=mark"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+token)
		w = httptest.NewRecorder()
		h.APICreateKey(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("create custom key status=%d body=%s", w.Code, w.Body.String())
		}
		keys, _ := h.DB.GetUserAPIKeys(userID)
		if len(keys) < 1 {
			t.Fatalf("expected keys, got %d", len(keys))
		}
		req = bearerRequest("DELETE", "/api/keys/1", token, nil)
		req.SetPathValue("id", itoa(keys[0].ID))
		w = httptest.NewRecorder()
		h.APIDeleteKey(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"ok"`) {
			t.Errorf("delete key status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

func TestCoverageExtractZip(t *testing.T) {
	t.Run("extractZip edge cases", func(t *testing.T) {
		bad := t.TempDir()
		badZip := bad + "/bad.zip"
		os.WriteFile(badZip, []byte("nope"), 0644)
		if err := extractZip(badZip, t.TempDir()); err == nil {
			t.Error("expected OpenReader error")
		}

		// Directory and dot entries are skipped; destination create failure is skipped.
		dest := t.TempDir()
		os.Mkdir(filepath.Join(dest, "blocked.txt"), 0755)
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		zw.Create("dir/")
		zw.Create(".hidden")
		zw.Create("blocked.txt")
		fw, _ := zw.Create("ok.txt")
		fw.Write([]byte("ok"))
		zw.Close()
		zpath := filepath.Join(dest, "edge.zip")
		os.WriteFile(zpath, b.Bytes(), 0644)
		if err := extractZip(zpath, dest); err != nil {
			t.Fatalf("extractZip edge: %v", err)
		}

		// Too many entries.
		var many bytes.Buffer
		zw = zip.NewWriter(&many)
		for i := 0; i < 5001; i++ {
			zw.Create(fmt.Sprintf("f%d.txt", i))
		}
		zw.Close()
		manyPath := filepath.Join(t.TempDir(), "many.zip")
		os.WriteFile(manyPath, many.Bytes(), 0644)
		if err := extractZip(manyPath, t.TempDir()); err == nil || !strings.Contains(err.Error(), "too many entries") {
			t.Errorf("expected too many entries error, got %v", err)
		}
	})
}
