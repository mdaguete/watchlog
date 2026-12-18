package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/mdaguete/watchlog/internal/tmdb"
)

// execTestSQL runs a raw SQL statement against the test database.
func execTestSQL(t *testing.T, h *Handler, sql string) {
	t.Helper()
	if _, err := h.DB.App().NonconcurrentDB().NewQuery(sql).Execute(); err != nil {
		t.Fatalf("exec SQL %q: %v", sql, err)
	}
}

// abortWrites installs a SQLite trigger that aborts the given write operation
// on table, used to exercise database error branches.
func abortWrites(t *testing.T, h *Handler, table, event string) {
	t.Helper()
	name := fmt.Sprintf("abort_%s_%s", table, strings.ToLower(event))
	execTestSQL(t, h, fmt.Sprintf(
		"CREATE TRIGGER %s BEFORE %s ON %s BEGIN SELECT RAISE(ABORT, 'forced'); END",
		name, event, table))
}

// breakBackups replaces the PocketBase backups directory with a regular file
// so CreateBackup fails.
func breakBackups(t *testing.T, h *Handler) {
	t.Helper()
	dir := filepath.Join(h.DB.App().DataDir(), "backups")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("remove backups dir: %v", err)
	}
	if err := os.WriteFile(dir, []byte("blocked"), 0644); err != nil {
		t.Fatalf("block backups dir: %v", err)
	}
}

func configureSMTP(h *Handler) {
	h.DB.SetSetting("smtp_url", "smtp://user:pass@localhost:2525/watchlog@example.com")
	h.DB.SetSetting("watchlog_url", "https://watch.example.com")
}

// bindMailer intercepts PocketBase mail sends. It returns a pointer to the
// number of messages attempted.
func bindMailer(t *testing.T, h *Handler, sendErr error) *int {
	t.Helper()
	count := new(int)
	h.DB.App().OnMailerSend().BindFunc(func(e *core.MailerEvent) error {
		*count++
		return sendErr
	})
	return count
}

// newCoverageTMDBServer returns a fake TMDB API covering the branches used by
// the handler tests. It never touches the network.
func newCoverageTMDBServer(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	tv11Calls := 0

	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	show := func(id int, name string) map[string]any {
		return map[string]any{
			"id": id, "name": name, "overview": "es", "overview_en": "en",
			"status": "Ended", "poster_path": "/p.jpg", "backdrop_path": "/b.jpg",
			"genres":  []map[string]any{{"name": "Drama"}},
			"seasons": []map[string]any{{"season_number": 0, "episode_count": 5}, {"season_number": 1, "episode_count": 1}},
			"next_episode_to_air": map[string]any{
				"season_number": 1, "episode_number": 2, "name": "Next",
				"air_date": "2099-01-01", "overview": "next",
			},
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/tv":
			q := r.URL.Query().Get("query")
			var results []map[string]any
			switch q {
			case "Fail Show", "Fail":
				results = []map[string]any{}
			case "Many":
				for i := 0; i < 15; i++ {
					id := 100 + i
					results = append(results, map[string]any{
						"id": id, "name": fmt.Sprintf("Show %d", id),
						"first_air_date": "2020-01-01", "overview": strings.Repeat("x", 300),
						"poster_path": "/p.jpg",
					})
				}
			default:
				results = []map[string]any{{
					"id": 10, "name": "Fake Show", "first_air_date": "2020-01-01",
					"overview": strings.Repeat("x", 300), "poster_path": "/p.jpg",
				}}
			}
			writeJSON(w, map[string]any{"results": results})

		case "/search/movie":
			q := r.URL.Query().Get("query")
			var results []map[string]any
			switch q {
			case "Fail Movie":
				results = []map[string]any{}
			case "Broken Movie":
				results = []map[string]any{{
					"id": 999, "title": "Broken", "release_date": "2020-01-01", "overview": "o",
				}}
			case "NoYear Movie":
				results = []map[string]any{{
					"id": 22, "title": "NoYear", "release_date": "",
					"overview": strings.Repeat("y", 300),
				}}
			case "Many":
				for i := 0; i < 15; i++ {
					id := 200 + i
					results = append(results, map[string]any{
						"id": id, "title": fmt.Sprintf("Movie %d", id),
						"release_date": "2020-01-01", "overview": strings.Repeat("z", 300),
						"poster_path": "/mp.jpg",
					})
				}
			default:
				results = []map[string]any{{
					"id": 20, "title": "Fake Movie", "release_date": "2020-01-01",
					"overview": strings.Repeat("z", 300), "poster_path": "/mp.jpg",
				}}
			}
			writeJSON(w, map[string]any{"results": results})

		case "/find/100":
			writeJSON(w, map[string]any{"tv_results": []map[string]any{{"id": 10}}})
		case "/find/200":
			writeJSON(w, map[string]any{"tv_results": []map[string]any{}})

		case "/tv/10":
			writeJSON(w, show(10, "Fake Show"))
		case "/tv/11":
			mu.Lock()
			tv11Calls++
			n := tv11Calls
			mu.Unlock()
			if n > 1 {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			writeJSON(w, show(11, "Fake Show 11"))
		case "/tv/10/season/1":
			writeJSON(w, map[string]any{
				"season_number": 1,
				"episodes": []map[string]any{{
					"season_number": 1, "episode_number": 1, "name": "Ep1",
					"air_date": "2020-01-01", "runtime": 45, "still_path": "/s.jpg",
				}},
			})
		case "/tv/10/watch/providers":
			writeJSON(w, map[string]any{"results": map[string]any{
				"ES": map[string]any{"flatrate": []map[string]any{{"provider_name": "Netflix", "logo_path": "/n.png", "display_priority": 1}}},
				"US": map[string]any{"flatrate": []map[string]any{{"provider_name": "Hulu", "logo_path": "/h.png", "display_priority": 2}}},
			}})

		case "/movie/20":
			writeJSON(w, map[string]any{
				"id": 20, "title": "Fake Movie", "overview": "m", "poster_path": "/mp.jpg",
				"release_date": "2020-01-01", "runtime": 100,
				"genres": []map[string]any{{"name": "Action"}},
			})
		case "/movie/20/watch/providers":
			writeJSON(w, map[string]any{"results": map[string]any{
				"ES": map[string]any{"flatrate": []map[string]any{{"provider_name": "Netflix", "logo_path": "/n.png", "display_priority": 1}}},
				"US": map[string]any{"flatrate": []map[string]any{{"provider_name": "Hulu", "logo_path": "/h.png", "display_priority": 2}}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setFakeTMDB(t *testing.T, h *Handler, srv *httptest.Server) {
	t.Helper()
	h.TMDB = tmdb.NewClientWithBaseURL("key", srv.URL)
}
