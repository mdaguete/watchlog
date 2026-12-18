package handlers

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		{"PageDashboard", h.PageDashboard},
		{"APIContinueWatching", h.APIContinueWatching},
		{"PageShows", h.PageShows},
		{"PageShow", h.PageShow},
		{"PageMovies", h.PageMovies},
		{"PageMovie", h.PageMovie},
		{"PageStats", h.PageStats},
		{"PageTimeline", h.PageTimeline},
		{"APITimelineItems", h.APITimelineItems},
		{"PageSearch", h.PageSearch},
		{"SearchResults", h.SearchResults},
		{"PageCalendar", h.PageCalendar},
		{"PageUpcoming", h.PageUpcoming},
		{"APIGetShows", h.APIGetShows},
		{"APIGetShow", h.APIGetShow},
		{"APIToggleFollow", h.APIToggleFollow},
		{"APIToggleFavorite", h.APIToggleFavorite},
		{"APIToggleArchive", h.APIToggleArchive},
		{"APISnoozeShow", h.APISnoozeShow},
		{"APIGetEpisodes", h.APIGetEpisodes},
		{"APIFillAired", h.APIFillAired},
		{"APIMarkEpisodeWatched", h.APIMarkEpisodeWatched},
		{"APIUnmarkEpisodeWatched", h.APIUnmarkEpisodeWatched},
		{"APIMarkSeasonWatched", h.APIMarkSeasonWatched},
		{"APIUnmarkSeasonWatched", h.APIUnmarkSeasonWatched},
		{"APIGetMovies", h.APIGetMovies},
		{"APIMarkMovieWatched", h.APIMarkMovieWatched},
		{"APISetEpisodeDate", h.APISetEpisodeDate},
		{"APISetMovieDate", h.APISetMovieDate},
		{"APIUnmarkMovieWatched", h.APIUnmarkMovieWatched},
		{"APIGetStats", h.APIGetStats},
		{"APIGetWatchStats", h.APIGetWatchStats},
		{"APISearch", h.APISearch},
		{"APIFetchTMDB", h.APIFetchTMDB},
		{"APIRematchSearch", h.APIRematchSearch},
		{"APIRelinkTMDB", h.APIRelinkTMDB},
		{"APIFetchAllTMDB", h.APIFetchAllTMDB},
		{"APIAddShowFromTMDB", h.APIAddShowFromTMDB},
		{"APIAddMovieFromTMDB", h.APIAddMovieFromTMDB},
		{"APIRefreshUpcoming", h.APIRefreshUpcoming},
		{"APIRefreshAllTMDB", h.APIRefreshAllTMDB},
		{"PageSettings", h.PageSettings},
		{"SaveSettings", h.SaveSettings},
		{"PageAdmin", h.PageAdmin},
		{"SaveAdmin", h.SaveAdmin},
		{"AdminInviteUser", h.AdminInviteUser},
		{"AdminRevokeInvite", h.AdminRevokeInvite},
		{"AdminToggleUserBlock", h.AdminToggleUserBlock},
		{"AdminDeleteUser", h.AdminDeleteUser},
		{"PageImport", h.PageImport},
		{"HandleImport", h.HandleImport},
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
		{"APIGetShow", h.APIGetShow},
		{"APIToggleFollow", h.APIToggleFollow},
		{"APIToggleFavorite", h.APIToggleFavorite},
		{"APIToggleArchive", h.APIToggleArchive},
		{"APISnoozeShow", h.APISnoozeShow},
		{"APIGetEpisodes", h.APIGetEpisodes},
		{"APIFillAired", h.APIFillAired},
		{"APIMarkEpisodeWatched", h.APIMarkEpisodeWatched},
		{"APIUnmarkEpisodeWatched", h.APIUnmarkEpisodeWatched},
		{"APIMarkSeasonWatched", h.APIMarkSeasonWatched},
		{"APIUnmarkSeasonWatched", h.APIUnmarkSeasonWatched},
		{"APIMarkMovieWatched", h.APIMarkMovieWatched},
		{"APISetEpisodeDate", h.APISetEpisodeDate},
		{"APISetMovieDate", h.APISetMovieDate},
		{"APIUnmarkMovieWatched", h.APIUnmarkMovieWatched},
		{"APIFetchTMDB", h.APIFetchTMDB},
		{"APIRematchSearch", h.APIRematchSearch},
		{"APIRelinkTMDB", h.APIRelinkTMDB},
		{"AdminRevokeInvite", h.AdminRevokeInvite},
		{"AdminToggleUserBlock", h.AdminToggleUserBlock},
		{"AdminDeleteUser", h.AdminDeleteUser},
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
		req := authedRequest("GET", "/", "not-a-real-token", nil)
		w := httptest.NewRecorder()
		h.PageDashboard(w, req)
		if w.Code != http.StatusFound {
			t.Errorf("status = %d, want 302", w.Code)
		}
	})

	t.Run("PageLogin authenticated setup complete", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		h.DB.SetSetting("setup_complete", "true")
		req := authedRequest("GET", "/login", token, nil)
		w := httptest.NewRecorder()
		h.PageLogin(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
			t.Errorf("status=%d location=%q", w.Code, w.Header().Get("Location"))
		}
	})

	t.Run("PageRegister authenticated", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := authedRequest("GET", "/register", token, nil)
		w := httptest.NewRecorder()
		h.PageRegister(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
			t.Errorf("status=%d location=%q", w.Code, w.Header().Get("Location"))
		}
	})

	t.Run("HandleLogin blocked user", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		h.DB.SetUserBlocked(1, true)
		req := httptest.NewRequest("POST", "/login", nil)
		req.Form = url.Values{"username": {"testuser"}, "password": {"test123"}}
		w := httptest.NewRecorder()
		h.HandleLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleLogin setup complete redirects root", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		h.DB.SetSetting("setup_complete", "true")
		req := httptest.NewRequest("POST", "/login", nil)
		req.Form = url.Values{"username": {"testuser"}, "password": {"test123"}}
		w := httptest.NewRecorder()
		h.HandleLogin(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
			t.Errorf("status=%d location=%q", w.Code, w.Header().Get("Location"))
		}
	})

	t.Run("HandleRegister hash error", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := httptest.NewRequest("POST", "/register", nil)
		req.Form = url.Values{"username": {"longpass"}, "password": {strings.Repeat("a", 80)}}
		w := httptest.NewRecorder()
		h.HandleRegister(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
		if _, ok := findUser(t, h, "longpass"); ok {
			t.Error("user should not be created on hash failure")
		}
	})

	t.Run("HandleRegister email", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := httptest.NewRequest("POST", "/register", nil)
		req.Form = url.Values{"username": {"emailuser"}, "password": {"pass1234"}, "email": {"e@example.com"}}
		w := httptest.NewRecorder()
		h.HandleRegister(w, req)
		if w.Code != http.StatusFound {
			t.Fatalf("status = %d, want 302", w.Code)
		}
		u, err := h.DB.GetUserByUsername("emailuser")
		if err != nil || u.Email != "e@example.com" {
			t.Errorf("user email = %q err=%v", u.Email, err)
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

	t.Run("HandleForgotPassword email lookup success", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		sent := bindMailer(t, h, nil)
		h.DB.UpdateUserEmail(1, "test@example.com")
		req := httptest.NewRequest("POST", "/forgot-password", strings.NewReader("username_or_email=test@example.com"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleForgotPassword(w, req)
		if w.Code != http.StatusOK || *sent != 1 {
			t.Errorf("status=%d sent=%d", w.Code, *sent)
		}
	})

	t.Run("HandleForgotPassword unknown user", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		req := httptest.NewRequest("POST", "/forgot-password", strings.NewReader("username_or_email=nobody"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleForgotPassword(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleForgotPassword magic link error", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		h.DB.UpdateUserEmail(1, "test@example.com")
		abortWrites(t, h, "magic_links", "INSERT")
		req := httptest.NewRequest("POST", "/forgot-password", strings.NewReader("username_or_email=testuser"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleForgotPassword(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleResetPassword invalid token", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		req := httptest.NewRequest("POST", "/reset-password", strings.NewReader("token=bad&password=password123"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleResetPassword(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleMagicLogin empty username", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		req := httptest.NewRequest("POST", "/magic-login", strings.NewReader("username="))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleMagicLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleMagicLogin magic link error", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		h.DB.UpdateUserEmail(1, "test@example.com")
		abortWrites(t, h, "magic_links", "INSERT")
		req := httptest.NewRequest("POST", "/magic-login", strings.NewReader("username=testuser"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleMagicLogin(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("HandleMagicLogin email success", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		configureSMTP(h)
		sent := bindMailer(t, h, nil)
		h.DB.UpdateUserEmail(1, "test@example.com")
		req := httptest.NewRequest("POST", "/magic-login", strings.NewReader("username=testuser"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleMagicLogin(w, req)
		if w.Code != http.StatusOK || *sent != 1 {
			t.Errorf("status=%d sent=%d", w.Code, *sent)
		}
	})
}

func TestCoveragePageBranches(t *testing.T) {
	srv := newCoverageTMDBServer(t)
	h, userID, token := newTestHandler(t)
	setFakeTMDB(t, h, srv)

	// PageShow: episode max updates seasons map.
	showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show", TMDBID: 10})
	h.DB.FollowShow(userID, showID)
	h.DB.UpsertSeasonEpisodes(showID, 1, 1)
	h.DB.MarkEpisodeWatched(userID, showID, 1, 2)
	req := authedRequest("GET", "/shows/1", token, nil)
	req.SetPathValue("id", itoa(showID))
	w := httptest.NewRecorder()
	h.PageShow(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PageShow status = %d", w.Code)
	}

	// PageShow: TMDB fallback for seasons + provider cache fetch and fresh hit.
	show2, _ := h.DB.UpsertShow(models.Show{ExternalID: 2, Name: "Show2", TMDBID: 10})
	req = authedRequest("GET", "/shows/2", token, nil)
	req.SetPathValue("id", itoa(show2))
	w = httptest.NewRecorder()
	h.PageShow(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PageShow fallback status = %d", w.Code)
	}
	req = authedRequest("GET", "/shows/2", token, nil)
	req.SetPathValue("id", itoa(show2))
	w = httptest.NewRecorder()
	h.PageShow(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PageShow cached providers status = %d", w.Code)
	}
	if provs := h.providersForUser(userID, "tv", 10); len(provs) == 0 {
		t.Error("expected cached providers")
	}

	// PageMovie invalid and missing IDs.
	req = authedRequest("GET", "/movies/bad", token, nil)
	req.SetPathValue("id", "bad")
	w = httptest.NewRecorder()
	h.PageMovie(w, req)
	if w.Code != http.StatusFound {
		t.Errorf("PageMovie invalid id status = %d", w.Code)
	}
	req = authedRequest("GET", "/movies/9999", token, nil)
	req.SetPathValue("id", "9999")
	w = httptest.NewRecorder()
	h.PageMovie(w, req)
	if w.Code != http.StatusFound {
		t.Errorf("PageMovie missing id status = %d", w.Code)
	}

	// Seed >10 distinct watched days for timeline truncation branches.
	for i := 0; i < 11; i++ {
		mid, _ := h.DB.UpsertMovie(models.Movie{ExternalID: fmt.Sprintf("tl-%d", i), Name: fmt.Sprintf("Movie %d", i)})
		h.DB.MarkMovieWatched(userID, mid, time.Date(2024, 3, i+1, 12, 0, 0, 0, time.Local))
	}
	req = authedRequest("GET", "/timeline?month=2024-03", token, nil)
	w = httptest.NewRecorder()
	h.PageTimeline(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("PageTimeline status = %d", w.Code)
	}

	// APITimelineItems from/to range and before/truncation paths.
	req = authedRequest("GET", "/api/timeline?from=2024-03-01&to=2024-03-31", token, nil)
	w = httptest.NewRecorder()
	h.APITimelineItems(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("APITimelineItems range status = %d", w.Code)
	}
	req = authedRequest("GET", "/api/timeline?before=2024-04-01", token, nil)
	w = httptest.NewRecorder()
	h.APITimelineItems(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("APITimelineItems before status = %d", w.Code)
	}

	// SearchResults with local TMDB IDs and >max results from TMDB.
	h.DB.UpsertShow(models.Show{ExternalID: 50, Name: "Many Show", TMDBID: 100})
	h.DB.UpsertMovie(models.Movie{ExternalID: "many-movie", Name: "Many Movie", TMDBID: 200})
	req = authedRequest("GET", "/search/results?q=Many", token, nil)
	w = httptest.NewRecorder()
	h.SearchResults(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("SearchResults status = %d", w.Code)
	}
}

func TestCoverageAPIBranches(t *testing.T) {
	t.Run("continue watching page normalization", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := authedRequest("GET", "/api/continue-watching?page=0", token, nil)
		w := httptest.NewRecorder()
		h.APIContinueWatching(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d", w.Code)
		}
	})

	t.Run("toggle favorite and archive HX both states", func(t *testing.T) {
		h, userID, token := newTestHandler(t)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		h.DB.FollowShow(userID, showID)
		for i := 0; i < 2; i++ {
			req := authedRequest("POST", "/api/shows/1/favorite", token, nil)
			req.SetPathValue("id", itoa(showID))
			req.Header.Set("HX-Request", "true")
			w := httptest.NewRecorder()
			h.APIToggleFavorite(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("favorite HX status = %d", w.Code)
			}
			req = authedRequest("POST", "/api/shows/1/archive", token, nil)
			req.SetPathValue("id", itoa(showID))
			req.Header.Set("HX-Request", "true")
			w = httptest.NewRecorder()
			h.APIToggleArchive(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("archive HX status = %d", w.Code)
			}
		}
	})

	t.Run("get show not found", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("GET", "/api/shows/9999", token, nil)
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIGetShow(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", w.Code)
		}
	})

	t.Run("fill aired branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		// HX with zero filled.
		req := authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		req.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()
		h.APIFillAired(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("fill aired HX zero status=%d body=%s", w.Code, w.Body.String())
		}
		// Non-HX JSON path.
		req = authedRequest("POST", "/api/shows/1/fill-aired", token, nil)
		req.SetPathValue("id", itoa(showID))
		w = httptest.NewRecorder()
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

	t.Run("mark season TMDB episodes", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show", TMDBID: 10})
		req := bearerRequest("POST", "/api/shows/1/season/watched", token, map[string]int{"season": 1, "episodes": 0})
		req.SetPathValue("id", itoa(showID))
		w := httptest.NewRecorder()
		h.APIMarkSeasonWatched(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("mark season status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("episode and movie date errors", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := authedRequest("POST", "/api/shows/1/episodes/date", token, []byte("{"))
		req.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		h.APISetEpisodeDate(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("episode invalid body status = %d", w.Code)
		}

		req = authedRequest("POST", "/api/movies/1/date", token, []byte("{"))
		req.SetPathValue("id", "1")
		w = httptest.NewRecorder()
		h.APISetMovieDate(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("movie invalid body status = %d", w.Code)
		}
		req = authedRequest("POST", "/api/movies/1/date", token, []byte(`{"datetime":"nope"}`))
		req.SetPathValue("id", "1")
		w = httptest.NewRecorder()
		h.APISetMovieDate(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("movie invalid datetime status = %d", w.Code)
		}

		h2, _, token2 := newTestHandler(t)
		execTestSQL(t, h2, "DROP TABLE episodes")
		req = authedRequest("POST", "/api/shows/1/episodes/date", token2, []byte(`{"season":1,"episode":1,"datetime":"2024-01-01T10:00"}`))
		req.SetPathValue("id", "1")
		w = httptest.NewRecorder()
		h2.APISetEpisodeDate(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("episode update failed status = %d", w.Code)
		}
	})

	t.Run("search empty query", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("GET", "/api/search", token, nil)
		w := httptest.NewRecorder()
		h.APISearch(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d", w.Code)
		}
	})

	t.Run("rematch empty query", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		req := bearerRequest("GET", "/api/shows/1/rematch?q=", token, nil)
		req.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		h.APIRematchSearch(w, req)
		if w.Code != http.StatusOK || w.Body.Len() != 0 {
			t.Errorf("status=%d body=%q", w.Code, w.Body.String())
		}
	})

	t.Run("relink TMDB branches", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})

		req := bearerRequest("POST", "/api/shows/9999/relink-tmdb", token, map[string]int{"tmdb_id": 10})
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIRelinkTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing show status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/shows/1/relink-tmdb", token, map[string]int{"tmdb_id": 0})
		req.SetPathValue("id", itoa(showID))
		w = httptest.NewRecorder()
		h.APIRelinkTMDB(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid tmdb_id status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/shows/1/relink-tmdb", token, map[string]int{"tmdb_id": 999})
		req.SetPathValue("id", itoa(showID))
		w = httptest.NewRecorder()
		h.APIRelinkTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing tmdb show status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/shows/1/relink-tmdb", token, map[string]int{"tmdb_id": 11})
		req.SetPathValue("id", itoa(showID))
		w = httptest.NewRecorder()
		h.APIRelinkTMDB(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("refresh failed status = %d body=%s", w.Code, w.Body.String())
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

	t.Run("fetch all TMDB disabled HX and full loops", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("POST", "/api/tmdb/fetch-all", token, nil)
		req.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()
		h.APIFetchAllTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-red-600") {
			t.Errorf("disabled HX status=%d body=%s", w.Code, w.Body.String())
		}

		srv := newCoverageTMDBServer(t)
		h2, _, token2 := newTestHandler(t)
		setFakeTMDB(t, h2, srv)
		h2.DB.UpsertShow(models.Show{ExternalID: 100, Name: "Good Show"})
		h2.DB.UpsertShow(models.Show{ExternalID: 200, Name: "Fail Show"})
		h2.DB.UpsertMovie(models.Movie{ExternalID: "good", Name: "Good Movie", ReleaseDate: "2020-01-01"})
		h2.DB.UpsertMovie(models.Movie{ExternalID: "fail", Name: "Fail Movie"})
		h2.DB.UpsertMovie(models.Movie{ExternalID: "broken", Name: "Broken Movie"})

		req = bearerRequest("POST", "/api/tmdb/fetch-all", token2, nil)
		w = httptest.NewRecorder()
		h2.APIFetchAllTMDB(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("fetch all status=%d body=%s", w.Code, w.Body.String())
		}

		req = bearerRequest("POST", "/api/tmdb/fetch-all", token2, nil)
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h2.APIFetchAllTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("fetch all HX status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("add show/movie from TMDB error and HX", func(t *testing.T) {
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
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h.APIAddShowFromTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("add show HX status=%d body=%s", w.Code, w.Body.String())
		}

		req = bearerRequest("POST", "/api/tmdb/add-movie", token, map[string]int{"tmdb_id": 999})
		w = httptest.NewRecorder()
		h.APIAddMovieFromTMDB(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("add movie missing status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/tmdb/add-movie", token, map[string]int{"tmdb_id": 20})
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h.APIAddMovieFromTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("add movie HX status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("refresh upcoming and refresh all branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("POST", "/api/tmdb/refresh-upcoming", token, nil)
		req.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()
		h.APIRefreshUpcoming(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-red-600") {
			t.Errorf("upcoming disabled HX status=%d body=%s", w.Code, w.Body.String())
		}
		req = bearerRequest("POST", "/api/tmdb/refresh-upcoming", token, nil)
		w = httptest.NewRecorder()
		h.APIRefreshUpcoming(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("upcoming disabled status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/tmdb/refresh-all", token, nil)
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h.APIRefreshAllTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-red-600") {
			t.Errorf("refresh all disabled HX status=%d body=%s", w.Code, w.Body.String())
		}
		req = bearerRequest("POST", "/api/tmdb/refresh-all", token, nil)
		w = httptest.NewRecorder()
		h.APIRefreshAllTMDB(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("refresh all disabled status = %d", w.Code)
		}

		srv := newCoverageTMDBServer(t)
		h2, _, token2 := newTestHandler(t)
		setFakeTMDB(t, h2, srv)
		req = bearerRequest("POST", "/api/tmdb/refresh-upcoming", token2, nil)
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h2.APIRefreshUpcoming(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("upcoming enabled HX status=%d body=%s", w.Code, w.Body.String())
		}
		req = bearerRequest("POST", "/api/tmdb/refresh-all", token2, nil)
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h2.APIRefreshAllTMDB(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "text-wl-gray") {
			t.Errorf("refresh all enabled HX status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("save settings region", func(t *testing.T) {
		h, userID, token := newTestHandler(t)
		body := "lang=en&theme=dark&region=us&email=u@example.com"
		req := httptest.NewRequest("POST", "/settings", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		w := httptest.NewRecorder()
		h.SaveSettings(w, req)
		if w.Code != http.StatusFound || h.DB.GetUserRegion(userID) != "US" {
			t.Errorf("status=%d region=%q", w.Code, h.DB.GetUserRegion(userID))
		}
	})

	t.Run("create and delete API key branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/keys", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APICreateKey(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "wl_") {
			t.Errorf("create default key status=%d body=%s", w.Code, w.Body.String())
		}
		req = httptest.NewRequest("POST", "/api/keys", strings.NewReader("key_name=hx"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h.APICreateKey(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "api-key-value") {
			t.Errorf("create HX key status=%d body=%s", w.Code, w.Body.String())
		}
		req = bearerRequest("DELETE", "/api/keys/1", token, nil)
		req.SetPathValue("id", "1")
		req.Header.Set("HX-Request", "true")
		w = httptest.NewRecorder()
		h.APIDeleteKey(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("delete HX key status = %d", w.Code)
		}
	})
}

func TestCoverageAdminSetupBranches(t *testing.T) {
	t.Run("non-admin API forbidden and adminData hints", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		hash, _ := auth.HashPassword("password123")
		uid2, _ := h.DB.CreateUser("user2", hash)
		token2 := h.Sessions.Create(uid2)
		req := bearerRequest("GET", "/api/admin", token2, nil)
		w := httptest.NewRecorder()
		h.APIAdminGet(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("non-admin API status = %d", w.Code)
		}

		h.DB.SetSetting("tmdb_api_key", "abcdefgh")
		configureSMTP(h)
		req = authedRequest("GET", "/admin", token, nil)
		w = httptest.NewRecorder()
		h.PageAdmin(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "••••efgh") {
			t.Errorf("admin page status=%d", w.Code)
		}
	})

	t.Run("SaveAdmin tmdb smtp and disabled toggles", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		form := url.Values{
			"tmdb_key":           {"abcdefgh"},
			"smtp_url":           {"smtp://user:pass@localhost:2525/watchlog@example.com"},
			"watchlog_url":       {"https://watch.example.com/"},
			"auth_default_login": {"magic"},
		}
		req := formRequest("/admin", token, form)
		w := httptest.NewRecorder()
		h.SaveAdmin(w, req)
		if w.Code != http.StatusFound {
			t.Fatalf("SaveAdmin status = %d", w.Code)
		}
		if h.DB.GetSetting("auth_registration") != "disabled" || h.DB.GetSetting("auth_magic_link") != "disabled" {
			t.Error("auth toggles should be disabled when absent")
		}
		if h.TMDB == nil || !h.TMDB.Enabled() {
			t.Error("TMDB client should be configured")
		}
	})

	t.Run("AdminInviteUser DB and mail errors", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		abortWrites(t, h, "invitations", "INSERT")
		req := formRequest("/admin/invites", token, url.Values{"email": {"new@example.com"}})
		w := httptest.NewRecorder()
		h.AdminInviteUser(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("invite DB error status = %d", w.Code)
		}

		h2, _, token2 := newTestHandler(t)
		configureSMTP(h2)
		sent := bindMailer(t, h2, errors.New("smtp failed"))
		req = formRequest("/admin/invites", token2, url.Values{"email": {"new@example.com"}})
		w = httptest.NewRecorder()
		h2.AdminInviteUser(w, req)
		if w.Code != http.StatusOK || *sent != 1 {
			t.Errorf("invite mail error status=%d sent=%d", w.Code, *sent)
		}
	})

	t.Run("HandleAcceptInvite username and hash errors", func(t *testing.T) {
		h, _, _ := newTestHandler(t)
		h.DB.CreateInvitation("x@example.com", "tok-accept", time.Now().Add(time.Hour))
		req := httptest.NewRequest("POST", "/invite", strings.NewReader("token=tok-accept&username="))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleAcceptInvite(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("empty username status = %d", w.Code)
		}
		req = httptest.NewRequest("POST", "/invite", strings.NewReader("token=tok-accept&username=longpass&password="+strings.Repeat("a", 80)))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w = httptest.NewRecorder()
		h.HandleAcceptInvite(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("hash error status = %d", w.Code)
		}
	})

	t.Run("PageSetup branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		h.DB.SetSetting("setup_complete", "true")
		req := authedRequest("GET", "/setup?step=1", token, nil)
		w := httptest.NewRecorder()
		h.PageSetup(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
			t.Errorf("setup complete redirect status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}

		h2, _, _ := newTestHandler(t)
		req = httptest.NewRequest("GET", "/setup", nil)
		w = httptest.NewRecorder()
		h2.PageSetup(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Errorf("setup unauth users status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}

		h3, _, token3 := newTestHandler(t)
		req = authedRequest("GET", "/setup?step=2", token3, nil)
		w = httptest.NewRecorder()
		h3.PageSetup(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("setup step2 status = %d", w.Code)
		}
		req = authedRequest("GET", "/setup", token3, nil)
		w = httptest.NewRecorder()
		h3.PageSetup(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("setup skip step1 status = %d", w.Code)
		}

		h4, _, _ := newTestHandler(t)
		h4.DB.DeleteUser(1)
		req = httptest.NewRequest("GET", "/setup?step=2", nil)
		w = httptest.NewRecorder()
		h4.PageSetup(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/setup" {
			t.Errorf("setup no users status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}
	})

	t.Run("HandleSetup branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/setup", strings.NewReader("step=1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.HandleSetup(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
			t.Errorf("setup unauth status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}

		postSetup := func(h *Handler, token, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("POST", "/setup", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if token != "" {
				req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
			}
			w := httptest.NewRecorder()
			h.HandleSetup(w, req)
			return w
		}

		if w := postSetup(h, token, "step=1&username=x&email=&password=password123&password_confirm=password123"); w.Code != http.StatusOK {
			t.Errorf("email required status = %d", w.Code)
		}
		if w := postSetup(h, token, "step=1&username=x&email=a@b.com&password=short&password_confirm=short"); w.Code != http.StatusOK {
			t.Errorf("password min status = %d", w.Code)
		}
		if w := postSetup(h, token, "step=1&username=testuser&email=a@b.com&password=password123&password_confirm=password123"); w.Code != http.StatusOK {
			t.Errorf("create failed status = %d", w.Code)
		}
		step2 := "step=2&tmdb_key=abcdef&smtp_url=" + url.QueryEscape("smtp://user:pass@localhost:2525/watchlog@example.com") + "&watchlog_url=https://watch.example.com/&auth_registration=on&auth_default_login=password"
		if w := postSetup(h, token, step2); w.Code != http.StatusFound || w.Header().Get("Location") != "/setup?step=3" {
			t.Errorf("step2 status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}
		if w := postSetup(h, token, "step=2"); w.Code != http.StatusFound {
			t.Errorf("step2 disabled toggles status = %d", w.Code)
		}
		if w := postSetup(h, token, "step=99"); w.Code != http.StatusFound || w.Header().Get("Location") != "/setup" {
			t.Errorf("unknown step status=%d loc=%q", w.Code, w.Header().Get("Location"))
		}
	})
}

func TestCoverageImportAndZip(t *testing.T) {
	t.Run("HandleImport input and writer errors", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/import", strings.NewReader("x"))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.HandleImport(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("parse form error status = %d", w.Code)
		}

		req = multipartFileRequest(t, "/import", token, "other", "x.txt", []byte("x"))
		w = httptest.NewRecorder()
		h.HandleImport(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("no file status = %d", w.Code)
		}

		f, _ := os.CreateTemp("", "watchlog-datadir-*")
		dataDir := f.Name()
		f.Close()
		t.Cleanup(func() { os.Remove(dataDir) })
		h.DataDir = dataDir
		req = multipartFileRequest(t, "/import", token, "zipfile", "tvtime.zip", newZip(t))
		w = httptest.NewRecorder()
		h.HandleImport(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("create temp error status = %d", w.Code)
		}

		h2, _, token2 := newTestHandler(t)
		h2.DataDir = t.TempDir()
		req = multipartFileRequest(t, "/import", token2, "zipfile", "bad.zip", []byte("not a zip"))
		w = httptest.NewRecorder()
		h2.HandleImport(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("extract zip error status = %d", w.Code)
		}

		req = multipartFileRequest(t, "/import", token2, "zipfile", "tvtime.zip", newZip(t))
		nw := &nonFlusherWriter{header: make(http.Header)}
		h2.HandleImport(nw, req)
		if nw.code != http.StatusInternalServerError {
			t.Errorf("non-flusher status = %d", nw.code)
		}
	})

	t.Run("HandleImport TMDB enrichment", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, _, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		h.DataDir = t.TempDir()
		h.DB.UpsertShow(models.Show{ExternalID: 100, Name: "Good Show"})
		h.DB.UpsertShow(models.Show{ExternalID: 200, Name: "Fail Show"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "good", Name: "Good Movie", ReleaseDate: "2020-01-01"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "fail", Name: "Fail Movie"})
		h.DB.UpsertMovie(models.Movie{ExternalID: "broken", Name: "Broken Movie"})
		req := multipartFileRequest(t, "/import", token, "zipfile", "tvtime.zip", headerOnlyZip(t))
		w := httptest.NewRecorder()
		h.HandleImport(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "data:") {
			t.Errorf("import TMDB status=%d body=%s", w.Code, w.Body.String())
		}
	})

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

func headerOnlyZip(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	fw, _ := zw.Create("followed_tv_show.csv")
	fw.Write([]byte("tv_show_id,tv_show_name,active,archived,created_at\n"))
	zw.Close()
	return b.Bytes()
}

type nonFlusherWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *nonFlusherWriter) Header() http.Header { return w.header }
func (w *nonFlusherWriter) WriteHeader(status int) {
	if w.code == 0 {
		w.code = status
	}
}
func (w *nonFlusherWriter) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.body.Write(p)
}
