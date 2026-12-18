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

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func TestAPIKeys(t *testing.T) {
	h, userID, token := newTestHandler(t)

	form := url.Values{"key_name": {"mykey"}, "scopes": {"read", "mark"}}
	req := httptest.NewRequest("POST", "/api/keys", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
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

func newZip(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	fw, _ := zw.Create("followed_tv_show.csv")
	fw.Write([]byte("tv_show_id,tv_show_name,active,archived,created_at\n1,Zip Show,1,0,2024-01-01 00:00:00\n"))
	zw.Close()
	return b.Bytes()
}
