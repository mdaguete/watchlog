package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func TestWorkerRefreshFlows(t *testing.T) {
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
				"poster_path": "/p.jpg", "backdrop_path": "/b.jpg",
				"genres":              []map[string]any{{"name": "Drama"}},
				"seasons":             []map[string]any{{"season_number": 1, "episode_count": 1}},
				"next_episode_to_air": map[string]any{"season_number": 1, "episode_number": 2, "name": "Ep2", "air_date": "2099-01-01", "overview": "next"},
			})
		case "/tv/10/season/1":
			json.NewEncoder(w).Encode(map[string]any{"season_number": 1, "episodes": []map[string]any{
				{"season_number": 1, "episode_number": 1, "name": "Ep1", "overview": "o", "air_date": "2020-01-01", "runtime": 45, "still_path": "/s.jpg"},
			}})
		case "/tv/11":
			json.NewEncoder(w).Encode(map[string]any{"id": 11, "name": "Show2", "next_episode_to_air": nil})
		case "/movie/20":
			json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Movie", "overview": "m", "poster_path": "/mp.jpg", "release_date": "2020-01-01", "runtime": 100, "genres": []map[string]any{{"name": "Action"}}})
		case "/tv/10/watch/providers", "/movie/20/watch/providers":
			json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{"ES": map[string]any{"flatrate": []map[string]any{{"provider_name": "Netflix", "logo_path": "/n.png"}}}}})
		case "/find/100":
			json.NewEncoder(w).Encode(map[string]any{"tv_results": []map[string]any{{"id": 10}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := tmdb.NewClientWithBaseURL("key", srv.URL)

	f, _ := os.CreateTemp("", "wl-worker-*.db")
	f.Close()
	defer os.Remove(f.Name())
	database, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	hash, _ := auth.HashPassword("pass1234")
	uid, _ := database.CreateUser("worker", hash)

	showID, _ := database.UpsertShow(models.Show{ExternalID: 100, Name: "Show", TMDBID: 10, Status: "Returning Series"})
	database.FollowShow(uid, showID)
	show2ID, _ := database.UpsertShow(models.Show{ExternalID: 11, Name: "Show2", TMDBID: 11, Status: "Ended"})
	database.FollowShow(uid, show2ID)
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie", TMDBID: 20, ReleaseDate: "2020-01-01"})

	RefreshUpcomingCache(database, client)
	cached, err := database.GetUpcomingCacheForUser(uid)
	if err != nil || len(cached) == 0 {
		t.Errorf("upcoming cache = %+v, %v", cached, err)
	}

	if err := RefreshShowByTMDB(database, client, showID, 10); err != nil {
		t.Fatalf("RefreshShowByTMDB: %v", err)
	}
	show, _ := database.GetShow(showID)
	if show.TMDBID != 10 || show.PosterURL == "" || show.NameEN != "Show EN" {
		t.Errorf("show not refreshed: %+v", show)
	}
	if details, _ := database.GetEpisodeDetails(showID); len(details) != 1 {
		t.Errorf("episode details = %d", len(details))
	}
	if seasons, _ := database.GetSeasonEpisodes(showID); seasons[1] != 1 {
		t.Errorf("season episodes = %+v", seasons)
	}

	CacheProviders(database, client, "tv", 10, "ES")
	if provs, _, ok := database.GetProviderCache("tv", 10, "ES"); !ok || len(provs) != 1 || provs[0].Name != "Netflix" {
		t.Errorf("provider cache = %+v ok=%v", provs, ok)
	}
	CacheProviders(database, nil, "tv", 10, "ES") // disabled/no-op
	CacheProviders(database, client, "bad", 0, "ES")

	showsUpdated, moviesUpdated := RunTMDBRefresh(database, client)
	if showsUpdated == 0 || moviesUpdated == 0 {
		t.Errorf("RunTMDBRefresh = %d/%d", showsUpdated, moviesUpdated)
	}
	_ = movieID

	// StartUpcomingRefresher disabled without client, and stops on canceled ctx.
	StartUpcomingRefresher(context.Background(), database, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	StartUpcomingRefresher(ctx, database, client)
	time.Sleep(20 * time.Millisecond)
}
