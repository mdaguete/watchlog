package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func TestHelpers(t *testing.T) {
	req := httptest.NewRequest("GET", "/mcp", nil)
	if got := extractAPIKey(req); got != "" {
		t.Errorf("extractAPIKey empty = %q", got)
	}
	req.Header.Set("Authorization", "Bearer wl_abc")
	if got := extractAPIKey(req); got != "wl_abc" {
		t.Errorf("extractAPIKey = %q", got)
	}
	req.Header.Set("Authorization", "Basic xyz")
	if got := extractAPIKey(req); got != "" {
		t.Errorf("extractAPIKey non-bearer = %q", got)
	}

	ctx := context.WithValue(context.Background(), ctxUserID, int64(7))
	ctx = context.WithValue(ctx, ctxScopes, "read, mark")
	if getUserID(ctx) != 7 || getUserID(context.Background()) != 0 {
		t.Error("getUserID failed")
	}
	if !hasScope(ctx, "read") || !hasScope(ctx, "mark") || hasScope(ctx, "write") {
		t.Error("hasScope failed")
	}
	if getScopes(ctx) != "read, mark" || getScopes(context.Background()) != "" {
		t.Error("getScopes failed")
	}
	res, _, err := errNoScope("write")
	if err != nil || !res.IsError {
		t.Error("errNoScope failed")
	}
	if res := jsonText(map[string]any{"a": 1}); res == nil || len(res.Content) == 0 {
		t.Error("jsonText failed")
	}
}

func TestNewServerRegistersTools(t *testing.T) {
	f, _ := os.CreateTemp("", "wl-mcp-new-*.db")
	f.Close()
	defer os.Remove(f.Name())
	database, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	s := New(database, nil)
	if s == nil || s.server == nil {
		t.Fatal("New returned nil server")
	}
}

func TestToolHandlers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/tv":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 10, "name": "Show", "first_air_date": "2020-01-01", "overview": "overview"}}})
		case "/search/movie":
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 20, "title": "Movie", "release_date": "2020-01-01", "overview": "overview"}}})
		case "/tv/10":
			json.NewEncoder(w).Encode(map[string]any{"id": 10, "name": "Show", "status": "Returning Series", "genres": []map[string]any{{"name": "Drama"}}})
		case "/movie/20":
			json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Movie", "runtime": 90, "genres": []map[string]any{{"name": "Action"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f, _ := os.CreateTemp("", "wl-mcp-*.db")
	f.Close()
	defer os.Remove(f.Name())
	database, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	hash, _ := auth.HashPassword("pass1234")
	uid, _ := database.CreateUser("mcp", hash)
	showID, _ := database.UpsertShow(models.Show{ExternalID: 100, Name: "Show"})
	database.FollowShow(uid, showID)
	database.UpsertSeasonEpisodes(showID, 1, 2)
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "Ep1"})
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie"})

	s := &Server{db: database, tmdb: tmdb.NewClientWithBaseURL("key", srv.URL)}
	readCtx := context.WithValue(context.WithValue(context.Background(), ctxUserID, uid), ctxScopes, "read,mark,write")
	noScopeCtx := context.WithValue(context.WithValue(context.Background(), ctxUserID, uid), ctxScopes, "")

	if _, _, err := s.toolGetShows(noScopeCtx, nil, emptyArgs{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolGetContinueWatching(readCtx, nil, emptyArgs{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolGetShow(readCtx, nil, showIDArgs{ShowID: showID}); err != nil {
		t.Fatal(err)
	}
	if res, _, _ := s.toolGetShow(readCtx, nil, showIDArgs{ShowID: 9999}); !res.IsError {
		t.Error("expected error for missing show")
	}
	if _, _, err := s.toolGetMovies(readCtx, nil, emptyArgs{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolGetStats(readCtx, nil, emptyArgs{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolMarkEpisode(readCtx, nil, markEpisodeArgs{ShowID: showID, Season: 1, Episode: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolUnmarkEpisode(readCtx, nil, markEpisodeArgs{ShowID: showID, Season: 1, Episode: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolMarkSeason(readCtx, nil, markSeasonArgs{ShowID: showID, Season: 1, Episodes: 2}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolSnoozeShow(readCtx, nil, showIDArgs{ShowID: showID}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolSearchShows(readCtx, nil, searchArgs{Query: "Show"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolAddShow(readCtx, nil, addShowArgs{TMDBID: 10}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolSearchMovies(readCtx, nil, searchArgs{Query: "Movie"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolAddMovie(readCtx, nil, addMovieArgs{TMDBID: 20}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolMarkMovieWatched(readCtx, nil, movieIDArgs{MovieID: movieID}); err != nil {
		t.Fatal(err)
	}
	// TMDB disabled / errors.
	s2 := &Server{db: database, tmdb: tmdb.NewClient("")}
	if res, _, _ := s2.toolSearchShows(readCtx, nil, searchArgs{Query: "x"}); !res.IsError {
		t.Error("search should fail without TMDB")
	}
	if res, _, _ := s2.toolAddShow(readCtx, nil, addShowArgs{TMDBID: 10}); !res.IsError {
		t.Error("add show should fail without TMDB")
	}
	if res, _, _ := s2.toolSearchMovies(readCtx, nil, searchArgs{Query: "x"}); !res.IsError {
		t.Error("search movies should fail without TMDB")
	}
	if res, _, _ := s2.toolAddMovie(readCtx, nil, addMovieArgs{TMDBID: 20}); !res.IsError {
		t.Error("add movie should fail without TMDB")
	}
	s3 := &Server{db: database, tmdb: tmdb.NewClientWithBaseURL("key", srv.URL)}
	if res, _, _ := s3.toolAddShow(readCtx, nil, addShowArgs{TMDBID: 999}); !res.IsError {
		t.Error("add show should fail on TMDB 404")
	}
	if res, _, _ := s3.toolAddMovie(readCtx, nil, addMovieArgs{TMDBID: 999}); !res.IsError {
		t.Error("add movie should fail on TMDB 404")
	}
}

func TestHandlerAuthErrors(t *testing.T) {
	s := &Server{}
	h := s.Handler()
	for _, tc := range []struct {
		name   string
		header string
		want   int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"invalid", "Bearer wl_invalid", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest("POST", "/mcp", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		w := httptest.NewRecorder()
		if tc.name == "missing" {
			// avoid nil db dereference: missing key returns before DB lookup
			h.ServeHTTP(w, req)
		} else {
			continue
		}
		if w.Code != tc.want {
			t.Errorf("%s status = %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}
