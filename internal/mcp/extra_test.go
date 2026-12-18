package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/tmdb"
)

func newMCPTestDB(t *testing.T) (*db.DB, int64) {
	t.Helper()
	f, err := os.CreateTemp("", "wl-mcp-extra-*.db")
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
	uid, err := database.CreateUser("mcp", "h")
	if err != nil {
		t.Fatal(err)
	}
	return database, uid
}

func TestAllToolsScopeAndErrorBranches(t *testing.T) {
	database, uid := newMCPTestDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/tv":
			q := r.URL.Query().Get("query")
			if q == "err" {
				http.Error(w, "boom", 500)
				return
			}
			if q == "many" {
				var results []map[string]any
				for i := 1; i <= 6; i++ {
					results = append(results, map[string]any{
						"id": i, "name": "Show", "first_air_date": "",
						"overview": strings.Repeat("x", 120),
					})
				}
				json.NewEncoder(w).Encode(map[string]any{"results": results})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 10, "name": "Show", "first_air_date": "2020-01-01"}}})
		case "/search/movie":
			q := r.URL.Query().Get("query")
			if q == "err" {
				http.Error(w, "boom", 500)
				return
			}
			if q == "many" {
				var results []map[string]any
				for i := 1; i <= 6; i++ {
					results = append(results, map[string]any{
						"id": i, "title": "Movie", "release_date": "",
						"overview": strings.Repeat("y", 120),
					})
				}
				json.NewEncoder(w).Encode(map[string]any{"results": results})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 20, "title": "Movie", "release_date": "2020-01-01"}}})
		case "/tv/10":
			json.NewEncoder(w).Encode(map[string]any{"id": 10, "name": "Show"})
		case "/movie/20":
			json.NewEncoder(w).Encode(map[string]any{"id": 20, "title": "Movie", "runtime": 90, "genres": []map[string]any{{"name": "Action"}, {"name": "Drama"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := tmdb.NewClientWithBaseURL("key", srv.URL)
	s := &Server{db: database, tmdb: client}

	// Set up continue watching + new seasons data.
	show1, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Show1"})
	database.FollowShow(uid, show1)
	database.UpsertSeasonEpisodes(show1, 1, 2)
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: show1, SeasonNumber: 1, EpisodeNumber: 1, Name: "Ep1", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, show1, 1, 1)

	show2, _ := database.UpsertShow(models.Show{ExternalID: 2, Name: "Show2"})
	database.FollowShow(uid, show2)
	database.UpsertSeasonEpisodes(show2, 1, 1)
	database.UpsertSeasonEpisodes(show2, 2, 1)
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: show2, SeasonNumber: 1, EpisodeNumber: 1, Name: "S1E1", AirDate: "2020-01-01"})
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: show2, SeasonNumber: 2, EpisodeNumber: 1, Name: "S2E1", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, show2, 1, 1)

	readCtx := context.WithValue(context.WithValue(context.Background(), ctxUserID, uid), ctxScopes, "read,mark,write")
	noScopeCtx := context.WithValue(context.WithValue(context.Background(), ctxUserID, uid), ctxScopes, "")

	// Every tool should return a scope error without the required scope.
	scopeChecks := []func() (*mcp.CallToolResult, any, error){
		func() (*mcp.CallToolResult, any, error) {
			return s.toolGetContinueWatching(noScopeCtx, nil, emptyArgs{})
		},
		func() (*mcp.CallToolResult, any, error) { return s.toolGetShows(noScopeCtx, nil, emptyArgs{}) },
		func() (*mcp.CallToolResult, any, error) {
			return s.toolGetShow(noScopeCtx, nil, showIDArgs{ShowID: show1})
		},
		func() (*mcp.CallToolResult, any, error) { return s.toolGetMovies(noScopeCtx, nil, emptyArgs{}) },
		func() (*mcp.CallToolResult, any, error) { return s.toolGetStats(noScopeCtx, nil, emptyArgs{}) },
		func() (*mcp.CallToolResult, any, error) {
			return s.toolMarkEpisode(noScopeCtx, nil, markEpisodeArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolUnmarkEpisode(noScopeCtx, nil, markEpisodeArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolMarkSeason(noScopeCtx, nil, markSeasonArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolSnoozeShow(noScopeCtx, nil, showIDArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolSearchShows(noScopeCtx, nil, searchArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolAddShow(noScopeCtx, nil, addShowArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolSearchMovies(noScopeCtx, nil, searchArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolAddMovie(noScopeCtx, nil, addMovieArgs{})
		},
		func() (*mcp.CallToolResult, any, error) {
			return s.toolMarkMovieWatched(noScopeCtx, nil, movieIDArgs{})
		},
	}
	for i, fn := range scopeChecks {
		res, _, err := fn()
		if err != nil || res == nil || !res.IsError {
			t.Errorf("scope check %d: res=%v err=%v", i, res, err)
		}
	}

	if res, _, err := s.toolGetContinueWatching(readCtx, nil, emptyArgs{}); err != nil || res.IsError {
		t.Errorf("get_continue_watching: %v %v", res, err)
	}
	if res, _, err := s.toolGetShows(readCtx, nil, emptyArgs{}); err != nil || res.IsError {
		t.Errorf("get_shows: %v %v", res, err)
	}
	if res, _, err := s.toolGetShows(readCtx, nil, emptyArgs{}); err != nil {
		t.Fatal(err)
	} else if txt := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(txt, "Show1") {
		t.Errorf("get_shows content = %s", txt)
	}

	// Search error + many results (truncation / long overview / empty dates).
	if res, _, _ := s.toolSearchShows(readCtx, nil, searchArgs{Query: "err"}); !res.IsError {
		t.Error("search_shows err should be error")
	}
	if res, _, _ := s.toolSearchShows(readCtx, nil, searchArgs{Query: "many"}); res.IsError {
		t.Error("search_shows many should succeed")
	} else if txt := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(txt, "...") {
		t.Errorf("search_shows many missing ellipsis: %s", txt)
	}
	if res, _, _ := s.toolSearchMovies(readCtx, nil, searchArgs{Query: "err"}); !res.IsError {
		t.Error("search_movies err should be error")
	}
	if res, _, _ := s.toolSearchMovies(readCtx, nil, searchArgs{Query: "many"}); res.IsError {
		t.Error("search_movies many should succeed")
	} else if txt := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(txt, "...") {
		t.Errorf("search_movies many missing ellipsis: %s", txt)
	}
	if res, _, _ := s.toolAddMovie(readCtx, nil, addMovieArgs{TMDBID: 20}); res.IsError {
		t.Error("add_movie should succeed")
	}
	if res, _, _ := s.toolAddShow(readCtx, nil, addShowArgs{TMDBID: 10}); res.IsError {
		t.Error("add_show should succeed")
	}
}

func TestHandlerValidKeyAndMCPClient(t *testing.T) {
	database, uid := newMCPTestDB(t)
	if _, err := database.CreateAPIKey(uid, "wl_test_key", "test", "read,mark,write"); err != nil {
		t.Fatal(err)
	}
	s := New(database, tmdb.NewClient(""))
	h := s.Handler()

	// Invalid key with a real DB.
	req := httptest.NewRequest("POST", "/mcp", nil)
	req.Header.Set("Authorization", "Bearer wl_invalid")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("invalid key status = %d", w.Code)
	}

	// Valid key through the MCP streamable HTTP client (also triggers the
	// server initialized handler).
	srv := httptest.NewServer(h)
	defer srv.Close()
	httpClient := &http.Client{Transport: authRoundTripper{base: http.DefaultTransport, key: "wl_test_key"}}
	transport := &mcp.StreamableClientTransport{
		Endpoint:             srv.URL + "/mcp",
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	ctx := context.Background()
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("MCP connect: %v", err)
	}
	defer session.Close()
	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Errorf("ListTools: %v", err)
	}
}

type authRoundTripper struct {
	base http.RoundTripper
	key  string
}

func (a authRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+a.key)
	return a.base.RoundTrip(clone)
}
