package tmdb

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientMethods(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "key" {
			http.Error(w, "no key", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/search/tv":
			if r.URL.Query().Get("query") == "empty" {
				json.NewEncoder(w).Encode(SearchResponse[ShowResult]{Results: nil})
				return
			}
			json.NewEncoder(w).Encode(SearchResponse[ShowResult]{Results: []ShowResult{{ID: 10, Name: "Show", PosterPath: "/p.jpg"}}})
		case r.URL.Path == "/search/movie":
			if r.URL.Query().Get("primary_release_year") == "1999" {
				json.NewEncoder(w).Encode(SearchResponse[MovieResult]{Results: []MovieResult{{ID: 20, Title: "Movie", ReleaseDate: "1999-01-01"}}})
				return
			}
			if r.URL.Query().Get("query") == "empty" {
				json.NewEncoder(w).Encode(SearchResponse[MovieResult]{Results: nil})
				return
			}
			json.NewEncoder(w).Encode(SearchResponse[MovieResult]{Results: []MovieResult{{ID: 21, Title: "Movie2", ReleaseDate: "2001-01-01"}}})
		case r.URL.Path == "/find/123":
			json.NewEncoder(w).Encode(map[string]any{"tv_results": []ShowResult{{ID: 10, Name: "Show"}}})
		case r.URL.Path == "/tv/10":
			if r.URL.Query().Get("language") == "en-US" {
				json.NewEncoder(w).Encode(ShowResult{ID: 10, Name: "Show EN", Overview: "en", Genres: []Genre{{Name: "Drama"}}, Status: "Ended"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"id": 10, "name": "Show", "overview": "es", "status": "Returning Series",
				"poster_path": "/p.jpg", "backdrop_path": "/b.jpg",
				"genres":  []Genre{{Name: "Drama"}},
				"seasons": []Season{{SeasonNumber: 1, EpisodeCount: 8}},
				"next_episode_to_air": map[string]any{
					"episode_number": 2, "season_number": 1, "name": "Ep2", "air_date": "2026-01-01", "overview": "next",
				},
			})
		case r.URL.Path == "/tv/10/season/1":
			json.NewEncoder(w).Encode(SeasonDetail{SeasonNumber: 1, Episodes: []Episode{{EpisodeNumber: 1, SeasonNumber: 1, Name: "Ep1", AirDate: "2026-01-01", StillPath: "/s.jpg"}}})
		case r.URL.Path == "/movie/20":
			json.NewEncoder(w).Encode(MovieResult{ID: 20, Title: "Movie", Runtime: 100, Genres: []Genre{{Name: "Action"}}, ReleaseDate: "1999-01-01"})
		case r.URL.Path == "/tv/10/watch/providers":
			json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{
				"ES": map[string]any{
					"flatrate": []map[string]any{{"provider_name": "Netflix", "logo_path": "/nf.png", "display_priority": 2}, {"provider_name": "Netflix", "display_priority": 2}},
					"free":     []map[string]any{{"provider_name": "RTVE", "display_priority": 1}},
					"ads":      []map[string]any{{"provider_name": "", "display_priority": 3}},
				},
			}})
		case r.URL.Path == "/movie/20/watch/providers":
			json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := baseURL
	baseURL = srv.URL
	defer func() { baseURL = old }()

	c := NewClient("key")
	if !c.Enabled() {
		t.Error("Enabled should be true")
	}
	if NewClient("").Enabled() {
		t.Error("empty client should be disabled")
	}

	shows, err := c.SearchTV("q")
	if err != nil || len(shows) != 1 || shows[0].ID != 10 {
		t.Fatalf("SearchTV = %+v, %v", shows, err)
	}
	if shows, err := c.SearchTVLang("empty", "en-US"); err != nil || len(shows) != 0 {
		t.Errorf("SearchTVLang empty = %v, %v", shows, err)
	}
	if movies, err := c.SearchMovie("q"); err != nil || len(movies) != 1 || movies[0].ID != 21 {
		t.Errorf("SearchMovie = %+v, %v", movies, err)
	}
	if movies, err := c.SearchMovieYear("Movie", "1999"); err != nil || len(movies) != 1 || movies[0].ID != 20 {
		t.Errorf("SearchMovieYear = %+v, %v", movies, err)
	}
	if id, ok := c.ResolveMovieID("Movie", "1999"); !ok || id != 20 {
		t.Errorf("ResolveMovieID year = %d %v", id, ok)
	}
	if id, ok := c.ResolveMovieID("Movie", ""); !ok || id != 21 {
		t.Errorf("ResolveMovieID fallback = %d %v", id, ok)
	}
	if _, ok := c.ResolveMovieID("empty", ""); ok {
		t.Error("ResolveMovieID should fail for no results")
	}

	if id, ok := c.FindTMDBIDByTVDB(123); !ok || id != 10 {
		t.Errorf("FindTMDBIDByTVDB = %d %v", id, ok)
	}
	if _, ok := c.FindTMDBIDByTVDB(999); ok {
		t.Error("FindTMDBIDByTVDB should fail for 404")
	}
	if show, err := c.GetTVShow(10); err != nil || show.Name != "Show" {
		t.Errorf("GetTVShow = %+v %v", show, err)
	}
	if show, err := c.GetTVShowLang(10, "en-US"); err != nil || show.Name != "Show EN" {
		t.Errorf("GetTVShowLang = %+v %v", show, err)
	}
	if show, err := c.ResolveTV(123, "x"); err != nil || show.Name != "Show" {
		t.Errorf("ResolveTV = %+v %v", show, err)
	}
	if show, err := c.ResolveTV(0, "Show"); err != nil || show.Name != "Show" {
		t.Errorf("ResolveTV name = %+v %v", show, err)
	}
	if show, err := c.FindTVByName("Show"); err != nil || show.Name != "Show" {
		t.Errorf("FindTVByName = %+v %v", show, err)
	}
	if _, err := c.FindTVByName("empty"); err == nil {
		t.Error("FindTVByName should fail for no results")
	}
	if _, err := c.FindTVByName("Show (2020)"); err != nil {
		t.Errorf("FindTVByName strip year: %v", err)
	}

	if movie, err := c.GetMovie(20); err != nil || movie.Title != "Movie" {
		t.Errorf("GetMovie = %+v %v", movie, err)
	}
	if movie, err := c.GetMovieLang(20, "en-US"); err != nil || movie.Title != "Movie" {
		t.Errorf("GetMovieLang = %+v %v", movie, err)
	}
	if season, err := c.GetSeason(10, 1); err != nil || len(season.Episodes) != 1 {
		t.Errorf("GetSeason = %+v %v", season, err)
	}
	if season, err := c.GetSeasonLang(10, 1, "en-US"); err != nil || len(season.Episodes) != 1 {
		t.Errorf("GetSeasonLang = %+v %v", season, err)
	}

	provs, err := c.GetWatchProviders("tv", 10, "ES")
	if err != nil || len(provs) != 2 || provs[0].Name != "RTVE" || provs[1].Name != "Netflix" {
		t.Errorf("GetWatchProviders = %+v %v", provs, err)
	}
	if provs, err := c.GetWatchProviders("tv", 10, "US"); err != nil || provs != nil {
		t.Errorf("GetWatchProviders unknown region = %+v %v", provs, err)
	}
	if _, err := c.GetWatchProviders("bad", 10, "ES"); err == nil {
		t.Error("GetWatchProviders invalid media type should fail")
	}
	if provs, err := c.GetWatchProviders("movie", 20, ""); err != nil || len(provs) != 0 {
		t.Errorf("GetWatchProviders empty = %+v %v", provs, err)
	}

	up, err := c.GetNextEpisodeToAir(10)
	if err != nil || up == nil || up.EpisodeName != "Ep2" || up.Season != 1 || up.Episode != 2 {
		t.Errorf("GetNextEpisodeToAir = %+v %v", up, err)
	}
	if up, err := c.GetNextEpisodeToAir(999); err == nil || up != nil {
		t.Errorf("GetNextEpisodeToAir 404 = %+v %v", up, err)
	}

	if got := PosterURL("/p.jpg", ""); !strings.HasSuffix(got, "/w342/p.jpg") {
		t.Errorf("PosterURL = %q", got)
	}
	if got := PosterURL("", "w342"); got != "" {
		t.Errorf("PosterURL empty = %q", got)
	}
	if got := BackdropURL("/b.jpg", ""); !strings.HasSuffix(got, "/w780/b.jpg") {
		t.Errorf("BackdropURL = %q", got)
	}
	if got := BackdropURL("", ""); got != "" {
		t.Errorf("BackdropURL empty = %q", got)
	}
	if got := stripYearSuffix("Short"); got != "Short" {
		t.Errorf("stripYearSuffix short = %q", got)
	}
	if got := stripYearSuffix("Show (abcd)"); got != "Show (abcd)" {
		t.Errorf("stripYearSuffix non-year = %q", got)
	}
}
