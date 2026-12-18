package worker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func newWorkerDB(t *testing.T) (*db.DB, int64) {
	t.Helper()
	f, err := os.CreateTemp("", "wl-worker-extra-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })
	database, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	uid, err := database.CreateUser("worker", "h")
	if err != nil {
		t.Fatal(err)
	}
	return database, uid
}

func TestWorkerErrorAndCorrectionPaths(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/tv/10":
			if r.URL.Query().Get("language") == "en-US" {
				json.NewEncoder(w).Encode(map[string]any{"id": 10, "name": "Show EN", "overview": "en", "genres": []map[string]any{{"name": "Drama"}}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"id": 10, "name": "Show", "overview": "es", "status": "Returning Series",
				"seasons": []map[string]any{
					{"season_number": 0, "episode_count": 1},
					{"season_number": 1, "episode_count": 1},
					{"season_number": 2, "episode_count": 1},
				},
			})
		case "/tv/10/season/1":
			if r.URL.Query().Get("language") == "en-US" {
				json.NewEncoder(w).Encode(map[string]any{"season_number": 1, "episodes": []map[string]any{
					{"season_number": 1, "episode_number": 1, "name": "Ep1 EN", "overview": "en"},
				}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"season_number": 1, "episodes": []map[string]any{
				{"season_number": 1, "episode_number": 1, "name": "Ep1", "overview": "es", "air_date": "2020-01-01", "runtime": 45, "still_path": "/s.jpg"},
			}})
		case "/tv/10/season/2":
			http.NotFound(w, r)
		case "/find/100":
			json.NewEncoder(w).Encode(map[string]any{"tv_results": []map[string]any{{"id": 10}}})
		case "/tv/12":
			json.NewEncoder(w).Encode(map[string]any{"id": 12, "name": "Past", "next_episode_to_air": map[string]any{
				"season_number": 1, "episode_number": 1, "name": "Old", "air_date": "2000-01-01",
			}})
		case "/search/movie":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 21, "title": "Movie Fixed", "release_date": "2020-01-01"}}})
		case "/movie/20":
			if r.URL.Query().Get("language") == "en-US" {
				json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Movie EN", "overview": "en", "genres": []map[string]any{{"name": "Action"}}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Movie Wrong", "overview": "m", "release_date": "2021-01-01", "runtime": 100, "genres": []map[string]any{{"name": "Action"}}})
		case "/movie/21":
			if r.URL.Query().Get("language") == "en-US" {
				json.NewEncoder(w).Encode(map[string]any{"id": 21, "title": "Movie Fixed EN", "overview": "en", "genres": []map[string]any{{"name": "Action"}}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"id": 21, "title": "Movie Fixed", "overview": "m", "release_date": "2020-01-01", "runtime": 100, "genres": []map[string]any{{"name": "Action"}}})
		case "/tv/10/watch/providers", "/movie/20/watch/providers":
			json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{"ES": map[string]any{"flatrate": []map[string]any{{"provider_name": "Netflix", "logo_path": "/n.png"}}}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := tmdb.NewClientWithBaseURL("key", srv.URL)

	database, uid := newWorkerDB(t)
	// Error on provider cache fetch.
	CacheProviders(database, client, "tv", 999, "ES")
	if got := releaseYear("12"); got != "" {
		t.Errorf("releaseYear short = %q", got)
	}
	if got := releaseYear("2024-01-01"); got != "2024" {
		t.Errorf("releaseYear = %q", got)
	}

	if err := RefreshShowByTMDB(database, nil, 1, 10); err == nil {
		t.Error("nil client should error")
	}
	if err := RefreshShowByTMDB(database, tmdb.NewClient(""), 1, 10); err == nil {
		t.Error("disabled client should error")
	}
	if err := RefreshShowByTMDB(database, client, 1, 404); err == nil {
		t.Error("TMDB 404 should error")
	}

	showID, _ := database.UpsertShow(models.Show{ExternalID: 100, Name: "Show", TMDBID: 999, Status: "Returning Series"})
	if err := RefreshShowByTMDB(database, client, showID, 10); err != nil {
		t.Fatalf("RefreshShowByTMDB: %v", err)
	}
	if seasons, _ := database.GetSeasonEpisodes(showID); seasons[1] != 1 || seasons[2] != 1 {
		t.Errorf("seasons = %+v", seasons)
	}
	details, _ := database.GetEpisodeDetails(showID)
	if len(details) != 1 || details[0].NameEN != "Ep1 EN" {
		t.Errorf("details = %+v", details)
	}

	// RunTMDBRefresh: disabled, tvdb correction, show error, movie error/correction.
	if s, m := RunTMDBRefresh(database, nil); s != 0 || m != 0 {
		t.Errorf("RunTMDBRefresh nil = %d %d", s, m)
	}
	if s, m := RunTMDBRefresh(database, tmdb.NewClient("")); s != 0 || m != 0 {
		t.Errorf("RunTMDBRefresh disabled = %d %d", s, m)
	}
	// The show has ExternalID 100 and stored TMDBID 999, so refresh corrects it to 10.
	_, _ = database.UpsertShow(models.Show{ExternalID: 404, Name: "Missing", TMDBID: 404, Status: "Ended"})
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie", TMDBID: 20, ReleaseDate: "2020-01-01"})
	_, _ = database.UpsertMovie(models.Movie{ExternalID: "m2", Name: "Movie Missing", TMDBID: 404, ReleaseDate: "2020-01-01"})
	s, m := RunTMDBRefresh(database, client)
	if s < 1 || m < 1 {
		t.Errorf("RunTMDBRefresh = %d/%d, want >=1 each", s, m)
	}
	if got, _ := database.GetMovie(movieID); got.TMDBID != 21 || got.NameEN != "Movie Fixed EN" {
		t.Errorf("movie not corrected: %+v", got)
	}

	// Upcoming refresh: error, past, and future entries.
	_, _ = database.UpsertShow(models.Show{ExternalID: 404, Name: "Upcoming Missing", TMDBID: 404, Status: "Returning Series"})
	_, _ = database.UpsertShow(models.Show{ExternalID: 12, Name: "Upcoming Past", TMDBID: 12, Status: "Returning Series"})
	upcomingShow, _ := database.UpsertShow(models.Show{ExternalID: 10, Name: "Show", TMDBID: 10, Status: "Returning Series"})
	database.FollowShow(uid, upcomingShow)
	RefreshUpcomingCache(database, client)
	if isDatePast("not-a-date") {
		t.Error("invalid date should not be past")
	}
	if !isDatePast("2000-01-01") {
		t.Error("2000-01-01 should be past")
	}

	// DB query error branch in RefreshUpcomingCache.
	brokenDB, _ := newWorkerDB(t)
	if _, err := brokenDB.App().NonconcurrentDB().NewQuery("DROP TABLE shows").Execute(); err != nil {
		t.Fatalf("drop shows: %v", err)
	}
	RefreshUpcomingCache(brokenDB, client)
}

func TestStartUpcomingRefresherDisabledClient(t *testing.T) {
	database, _ := newWorkerDB(t)
	StartUpcomingRefresher(t.Context(), database, tmdb.NewClient(""))
}
