package tmdb

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientErrorBranchesAndHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/tv":
			if r.URL.Query().Get("query") == "fail" {
				http.Error(w, "boom", 500)
				return
			}
			if r.URL.Query().Get("query") == "clean-fail" {
				http.Error(w, "boom", 500)
				return
			}
			if r.URL.Query().Get("query") == "Show (2020)" {
				// no results so FindTVByName strips the year and retries
				w.Write([]byte(`{"results":[]}`))
				return
			}
			w.Write([]byte(`{"results":[]}`))
		case "/search/movie":
			http.Error(w, "boom", 500)
		case "/find/123":
			w.Write([]byte(`{"tv_results":[]}`))
		case "/find/124":
			w.Write([]byte(`{"tv_results":[{"id":0}]}`))
		case "/tv/10":
			http.Error(w, "boom", 500)
		case "/tv/11":
			// no next_episode_to_air field
			w.Write([]byte(`{"id":11,"name":"Show"}`))
		case "/movie/20":
			http.Error(w, "boom", 500)
		case "/tv/10/season/1":
			http.Error(w, "boom", 500)
		case "/tv/10/watch/providers":
			http.Error(w, "boom", 500)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClientWithBaseURL("key", srv.URL)
	if _, err := c.SearchTVLang("fail", "es"); err == nil {
		t.Error("SearchTVLang should fail on 500")
	}
	if _, err := c.SearchMovieLang("fail", "es"); err == nil {
		t.Error("SearchMovieLang should fail on 500")
	}
	if _, err := c.SearchMovieYear("fail", "1999"); err == nil {
		t.Error("SearchMovieYear should fail on 500")
	}
	if _, err := c.GetTVShowLang(10, "es"); err == nil {
		t.Error("GetTVShowLang should fail on 500")
	}
	if _, err := c.GetMovieLang(20, "es"); err == nil {
		t.Error("GetMovieLang should fail on 500")
	}
	if _, err := c.GetSeasonLang(10, 1, "es"); err == nil {
		t.Error("GetSeasonLang should fail on 500")
	}
	if _, err := c.FindTVByName("fail"); err == nil {
		t.Error("FindTVByName should propagate search error")
	}
	if _, err := c.FindTVByName("Show (2020)"); err == nil {
		t.Error("FindTVByName should error when no results")
	}
	if id, ok := c.FindTMDBIDByTVDB(123); ok || id != 0 {
		t.Errorf("empty tv_results = %d %v, want 0 false", id, ok)
	}
	if id, ok := c.FindTMDBIDByTVDB(124); ok || id != 0 {
		t.Errorf("zero tv id = %d %v, want 0 false", id, ok)
	}
	if _, err := c.GetWatchProviders("tv", 10, "ES"); err == nil {
		t.Error("GetWatchProviders should fail on 500")
	}
	if up, err := c.GetNextEpisodeToAir(11); err != nil || up != nil {
		t.Errorf("GetNextEpisodeToAir nil = %+v %v", up, err)
	}
	if got := stripYearSuffix("Show (2020)"); got != "Show" {
		t.Errorf("stripYearSuffix = %q, want Show", got)
	}

	// Empty base URL falls back to the package default; use an unreachable
	// path to exercise the transport error branch without real network.
	c2 := &Client{apiKey: "k", httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, http.ErrHandlerTimeout
	})}}
	if _, err := c2.SearchTV("x"); err == nil {
		t.Error("SearchTV should propagate transport error")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
