package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func TestClientIPAndContinueWatching(t *testing.T) {
	h, _, _ := newTestHandler(t)
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	if got := h.clientIP(req); got != "10.0.0.1" {
		t.Errorf("clientIP remote = %q", got)
	}
	h.DB.SetSetting("trust_proxy", "true")
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	if got := h.clientIP(req); got != "1.2.3.4" {
		t.Errorf("clientIP xff = %q", got)
	}
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := h.clientIP(req); got != "1.2.3.4" {
		t.Errorf("clientIP xff single = %q", got)
	}
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "noport"
	if got := h.clientIP(req); got != "noport" {
		t.Errorf("clientIP noport = %q", got)
	}

	h2, _, token := newTestHandler(t)
	req = authedRequest("GET", "/api/continue-watching?page=1", token, nil)
	rec := httptest.NewRecorder()
	h2.APIContinueWatching(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIContinueWatching status = %d", rec.Code)
	}
}

func TestAPIMovieSnoozeAndKeys(t *testing.T) {
	h, userID, token := newTestHandler(t)
	showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
	h.DB.FollowShow(userID, showID)
	movieID, _ := h.DB.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie"})

	req := bearerRequest("POST", "/api/shows/1/snooze", token, nil)
	req.SetPathValue("id", itoa(showID))
	rec := httptest.NewRecorder()
	h.APISnoozeShow(rec, req)
	if rec.Code != 200 {
		t.Fatalf("snooze status = %d", rec.Code)
	}
	req = bearerRequest("POST", "/api/movies/1/watched", token, nil)
	req.SetPathValue("id", itoa(movieID))
	rec = httptest.NewRecorder()
	h.APIMarkMovieWatched(rec, req)
	if rec.Code != 200 || !h.DB.IsMovieWatched(userID, movieID) {
		t.Fatalf("mark movie status=%d watched=%v", rec.Code, h.DB.IsMovieWatched(userID, movieID))
	}
	req = bearerRequest("POST", "/api/movies/1/date", token, map[string]string{"datetime": "2024-05-05T10:30"})
	req.SetPathValue("id", itoa(movieID))
	rec = httptest.NewRecorder()
	h.APISetMovieDate(rec, req)
	if rec.Code != 200 {
		t.Fatalf("set movie date status = %d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("DELETE", "/api/movies/1/watched", token, nil)
	req.SetPathValue("id", itoa(movieID))
	rec = httptest.NewRecorder()
	h.APIUnmarkMovieWatched(rec, req)
	if rec.Code != 200 || h.DB.IsMovieWatched(userID, movieID) {
		t.Fatalf("unmark movie status=%d watched=%v", rec.Code, h.DB.IsMovieWatched(userID, movieID))
	}

	form := url.Values{"key_name": {"mykey"}, "scopes": {"read", "mark"}}
	req = httptest.NewRequest("POST", "/api/keys", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	h.APICreateKey(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "wl_") {
		t.Fatalf("create key status=%d body=%s", rec.Code, rec.Body.String())
	}
	var keyResp map[string]string
	decodeJSON(t, rec, &keyResp)
	if keyResp["key"] == "" {
		t.Fatal("empty API key")
	}
	keys, _ := h.DB.GetUserAPIKeys(userID)
	if len(keys) != 1 {
		t.Fatalf("keys = %d", len(keys))
	}
	req = bearerRequest("DELETE", "/api/keys/"+itoa(keys[0].ID), token, nil)
	req.SetPathValue("id", itoa(keys[0].ID))
	rec = httptest.NewRecorder()
	h.APIDeleteKey(rec, req)
	if rec.Code != 200 {
		t.Fatalf("delete key status = %d", rec.Code)
	}
}

func TestPagesAndHelpers(t *testing.T) {
	h, userID, token := newTestHandler(t)
	showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show", TMDBID: 5})
	h.DB.FollowShow(userID, showID)
	h.DB.MarkEpisodeWatched(userID, showID, 1, 1)
	movieID, _ := h.DB.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie", TMDBID: 6})
	h.DB.MarkMovieWatched(userID, movieID, time.Now())

	req := authedRequest("GET", "/movies/1", token, nil)
	req.SetPathValue("id", itoa(movieID))
	rec := httptest.NewRecorder()
	h.PageMovie(rec, req)
	if rec.Code != 200 {
		t.Errorf("PageMovie status = %d", rec.Code)
	}
	req = authedRequest("GET", "/timeline", token, nil)
	rec = httptest.NewRecorder()
	h.PageTimeline(rec, req)
	if rec.Code != 200 {
		t.Errorf("PageTimeline status = %d", rec.Code)
	}
	req = authedRequest("GET", "/api/timeline", token, nil)
	rec = httptest.NewRecorder()
	h.APITimelineItems(rec, req)
	if rec.Code != 200 {
		t.Errorf("APITimelineItems status = %d", rec.Code)
	}
	req = authedRequest("GET", "/import", token, nil)
	rec = httptest.NewRecorder()
	h.PageImport(rec, req)
	if rec.Code != 200 {
		t.Errorf("PageImport status = %d", rec.Code)
	}

	days := groupByDay([]db.TimelineItem{{Date: "2024-01-01"}, {Date: "2024-01-01"}, {Date: "2024-01-02"}})
	if len(days) != 2 || len(days[0].Items) != 2 {
		t.Errorf("groupByDay = %+v", days)
	}
	if got := extractGenreNames([]tmdb.Genre{{Name: "Drama"}, {Name: "Comedy"}}); got != "Drama, Comedy" {
		t.Errorf("extractGenreNames = %q", got)
	}
	if got := releaseYear("2020-05-05"); got != "2020" {
		t.Errorf("releaseYear = %q", got)
	}
	if got := releaseYear("x"); got != "" {
		t.Errorf("releaseYear short = %q", got)
	}

	// Setup page (step 2/3 for admin).
	h.DB.SetSetting("setup_complete", "true")
	req = authedRequest("GET", "/setup?step=3", token, nil)
	rec = httptest.NewRecorder()
	h.PageSetup(rec, req)
	if rec.Code != 200 {
		t.Errorf("PageSetup step3 status = %d", rec.Code)
	}
}

func TestTMDBHandlersWithFakeAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/search/tv":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 10, "name": "Fake Show", "first_air_date": "2020-01-01", "overview": "ov"}}})
		case r.URL.Path == "/search/movie":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 20, "title": "Fake Movie", "release_date": "2020-01-01", "overview": "ov"}}})
		case r.URL.Path == "/find/100":
			json.NewEncoder(w).Encode(map[string]any{"tv_results": []map[string]any{{"id": 10}}})
		case r.URL.Path == "/tv/10":
			json.NewEncoder(w).Encode(map[string]any{
				"id": 10, "name": "Fake Show", "overview": "es", "status": "Ended", "poster_path": "/p.jpg", "backdrop_path": "/b.jpg",
				"genres":              []map[string]any{{"name": "Drama"}},
				"seasons":             []map[string]any{{"season_number": 1, "episode_count": 1}},
				"next_episode_to_air": map[string]any{"season_number": 1, "episode_number": 2, "name": "Next", "air_date": "2099-01-01", "overview": "next"},
			})
		case r.URL.Path == "/tv/10/season/1":
			json.NewEncoder(w).Encode(map[string]any{"season_number": 1, "episodes": []map[string]any{{"season_number": 1, "episode_number": 1, "name": "Ep1", "air_date": "2020-01-01", "runtime": 45, "still_path": "/s.jpg"}}})
		case r.URL.Path == "/movie/20":
			json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Fake Movie", "overview": "m", "poster_path": "/mp.jpg", "release_date": "2020-01-01", "runtime": 100, "genres": []map[string]any{{"name": "Action"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	h, userID, token := newTestHandler(t)
	h.TMDB = tmdb.NewClientWithBaseURL("key", srv.URL)
	h.DB.SetSetting("setup_complete", "true")
	showID, _ := h.DB.UpsertShow(models.Show{ExternalID: 100, Name: "Fake Show"})
	h.DB.FollowShow(userID, showID)
	h.DB.UpsertSeasonEpisodes(showID, 1, 1)
	h.DB.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "Ep1", AirDate: "2020-01-01"})
	movieID, _ := h.DB.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Fake Movie"})

	// Fetch TMDB metadata for show/movie.
	req := bearerRequest("POST", "/api/shows/1/fetch-tmdb", token, nil)
	req.SetPathValue("id", itoa(showID))
	rec := httptest.NewRecorder()
	h.APIFetchTMDB(rec, req)
	if rec.Code != 200 {
		t.Fatalf("APIFetchTMDB status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("POST", "/api/shows/1/fetch-tmdb", token, nil)
	req.SetPathValue("id", itoa(showID))
	rec = httptest.NewRecorder()
	h.APIFetchTMDB(rec, req)
	if rec.Code != 200 {
		t.Fatalf("APIFetchTMDB existing status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("POST", "/api/tmdb/fetch-all", token, nil)
	rec = httptest.NewRecorder()
	h.APIFetchAllTMDB(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIFetchAllTMDB status=%d", rec.Code)
	}
	req = bearerRequest("POST", "/api/tmdb/refresh-upcoming", token, nil)
	rec = httptest.NewRecorder()
	h.APIRefreshUpcoming(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIRefreshUpcoming status=%d", rec.Code)
	}
	req = bearerRequest("POST", "/api/tmdb/refresh-all", token, nil)
	rec = httptest.NewRecorder()
	h.APIRefreshAllTMDB(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIRefreshAllTMDB status=%d", rec.Code)
	}
	req = bearerRequest("POST", "/api/tmdb/add-show", token, map[string]int{"tmdb_id": 10})
	rec = httptest.NewRecorder()
	h.APIAddShowFromTMDB(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIAddShowFromTMDB status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("POST", "/api/tmdb/add-movie", token, map[string]int{"tmdb_id": 20})
	rec = httptest.NewRecorder()
	h.APIAddMovieFromTMDB(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIAddMovieFromTMDB status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("GET", "/api/shows/1/rematch?q=Fake", token, nil)
	req.SetPathValue("id", itoa(showID))
	rec = httptest.NewRecorder()
	h.APIRematchSearch(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIRematchSearch status=%d", rec.Code)
	}
	req = bearerRequest("POST", "/api/shows/1/relink-tmdb", token, map[string]int{"tmdb_id": 10})
	req.SetPathValue("id", itoa(showID))
	rec = httptest.NewRecorder()
	h.APIRelinkTMDB(rec, req)
	if rec.Code != 200 {
		t.Errorf("APIRelinkTMDB status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Netflix history TMDB search + resolve.
	batchID, _ := h.DB.CreateImportBatch(userID, "netflix", "hist.csv", 1, 0, []string{"Fake Show"})
	h.DB.AddImportUnmatched(batchID, []db.UnmatchedEntry{{Kind: "series", NetflixName: "Fake Show", Season: 1, NetflixEp: "Ep1", WatchedDate: "2020-01-02"}})
	req = bearerRequest("GET", "/api/import/history/1/tmdb?name=Fake%20Show&kind=series", token, nil)
	req.SetPathValue("id", itoa(batchID))
	rec = httptest.NewRecorder()
	h.APIHistoryTMDBSearch(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Fake Show") {
		t.Errorf("history tmdb search status=%d body=%s", rec.Code, rec.Body.String())
	}
	req = bearerRequest("POST", "/api/import/history/1/resolve", token, map[string]any{"name": "Fake Show", "kind": "series", "tmdb_id": 10})
	req.SetPathValue("id", itoa(batchID))
	rec = httptest.NewRecorder()
	h.APIHistoryResolve(rec, req)
	if rec.Code != 200 {
		t.Errorf("history resolve status=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = movieID
}

func TestHandleImportTVTimeSSE(t *testing.T) {
	h, userID, token := newTestHandler(t)
	h.DB.SetSetting("setup_complete", "true")
	_ = userID
	req := multipartFileRequest(t, "/import", token, "zipfile", "tvtime.zip", newZip(t))
	req.Header.Del("Authorization")
	req.AddCookie(&http.Cookie{Name: "watchlog_session", Value: token})
	rec := httptest.NewRecorder()
	h.HandleImport(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "data:") {
		t.Errorf("HandleImport status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func newZip(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	fw, _ := zw.Create("followed_tv_show.csv")
	fw.Write([]byte("tv_show_id,tv_show_name,active,archived,created_at\n1,Zip Show,1,0,2024-01-01 00:00:00\n"))
	zw.Close()
	return b.Bytes()
}
