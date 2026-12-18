package pbapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func openTestApp(t *testing.T) (core.App, string) {
	t.Helper()
	app, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = app.ClearBootstrap() })
	return app, ""
}

func createUserRecord(t *testing.T, app core.App, username, password string) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("username", username)
	rec.SetEmail(username + "@example.com")
	rec.SetPassword(password)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save user %s: %v", username, err)
	}
	return rec
}

func TestCollectionNames(t *testing.T) {
	names := CollectionNames()
	if len(names) == 0 || names[0] != "users" {
		t.Errorf("CollectionNames = %v", names)
	}
}

func TestNativeRulesInstalled(t *testing.T) {
	app, _ := openTestApp(t)

	cases := []struct {
		collection string
		field      string
		want       string
	}{
		{"shows", "listRule", "@request.auth.id != ''"},
		{"shows", "viewRule", "@request.auth.id != ''"},
		{"user_shows", "listRule", "user_id = @request.auth.id"},
		{"user_shows", "createRule", "user_id = @request.auth.id"},
		{"episodes", "deleteRule", "user_id = @request.auth.id"},
		{"user_movies", "updateRule", "user_id = @request.auth.id"},
		{"users", "createRule", ""},
	}
	for _, tc := range cases {
		col, err := app.FindCollectionByNameOrId(tc.collection)
		if err != nil {
			t.Fatalf("collection %s: %v", tc.collection, err)
		}
		var got *string
		switch tc.field {
		case "listRule":
			got = col.ListRule
		case "viewRule":
			got = col.ViewRule
		case "createRule":
			got = col.CreateRule
		case "updateRule":
			got = col.UpdateRule
		case "deleteRule":
			got = col.DeleteRule
		}
		if got == nil {
			t.Errorf("%s.%s is nil, want %q", tc.collection, tc.field, tc.want)
			continue
		}
		if *got != tc.want {
			t.Errorf("%s.%s = %q, want %q", tc.collection, tc.field, *got, tc.want)
		}
	}
	// Superuser-only collections stay locked.
	for _, name := range []string{"settings", "invitations", "magic_links"} {
		col, _ := app.FindCollectionByNameOrId(name)
		if col.ListRule != nil {
			t.Errorf("%s should be superuser-only, got listRule %q", name, *col.ListRule)
		}
	}
}

func TestEpisodeHooksUpdateCountersArchiveAndStats(t *testing.T) {
	app, _ := openTestApp(t)
	user := createUserRecord(t, app, "alice", "secret123")

	showsCol, _ := app.FindCollectionByNameOrId("shows")
	show := core.NewRecord(showsCol)
	show.Id = "1"
	show.Set("external_id", 100)
	show.Set("name", "Hook Show")
	show.Set("status", "Ended")
	if err := app.Save(show); err != nil {
		t.Fatalf("save show: %v", err)
	}

	seasonsCol, _ := app.FindCollectionByNameOrId("season_episodes")
	season := core.NewRecord(seasonsCol)
	season.Set("show_id", show.Id)
	season.Set("season_number", 1)
	season.Set("episode_count", 1)
	if err := app.Save(season); err != nil {
		t.Fatalf("save season: %v", err)
	}

	usCol, _ := app.FindCollectionByNameOrId("user_shows")
	us := core.NewRecord(usCol)
	us.Set("user_id", user.Id)
	us.Set("show_id", show.Id)
	us.Set("is_followed", true)
	us.Set("episodes_seen", 0)
	if err := app.Save(us); err != nil {
		t.Fatalf("save user_show: %v", err)
	}

	epCol, _ := app.FindCollectionByNameOrId("episodes")
	ep := core.NewRecord(epCol)
	ep.Set("user_id", user.Id)
	ep.Set("show_id", show.Id)
	ep.Set("external_id", 100)
	ep.Set("season_number", 1)
	ep.Set("episode_number", 1)
	ep.Set("watched", true)
	ep.Set("watched_at", "2024-03-15 20:00:00")
	ep.Set("runtime", 45)
	if err := app.Save(ep); err != nil {
		t.Fatalf("save episode: %v", err)
	}

	gotUS, err := app.FindFirstRecordByFilter("user_shows", "user_id = {:u} && show_id = {:s}", dbx.Params{"u": user.Id, "s": show.Id})
	if err != nil {
		t.Fatalf("reload user_show: %v", err)
	}
	if gotUS.GetInt("episodes_seen") != 1 {
		t.Errorf("episodes_seen = %d, want 1", gotUS.GetInt("episodes_seen"))
	}
	if !gotUS.GetBool("is_archived") {
		t.Error("ended show fully watched should be auto-archived")
	}
	var statsCount int
	_ = app.NonconcurrentDB().NewQuery("SELECT COALESCE(SUM(count),0) FROM watch_stats WHERE user_id = {:u} AND period = 'month-2024-03'").
		Bind(dbx.Params{"u": user.Id}).Row(&statsCount)
	if statsCount != 1 {
		t.Errorf("watch_stats count = %d, want 1", statsCount)
	}

	if err := app.Delete(ep); err != nil {
		t.Fatalf("delete episode: %v", err)
	}
	gotUS, _ = app.FindFirstRecordByFilter("user_shows", "user_id = {:u} && show_id = {:s}", dbx.Params{"u": user.Id, "s": show.Id})
	if gotUS.GetInt("episodes_seen") != 0 {
		t.Errorf("episodes_seen after delete = %d, want 0", gotUS.GetInt("episodes_seen"))
	}
	if gotUS.GetBool("is_archived") {
		t.Error("ended show with unwatched episode should be auto-unarchived")
	}
}

func TestUserMovieHooksSyncStats(t *testing.T) {
	app, _ := openTestApp(t)
	user := createUserRecord(t, app, "bob", "secret123")

	moviesCol, _ := app.FindCollectionByNameOrId("movies")
	movie := core.NewRecord(moviesCol)
	movie.Id = "1"
	movie.Set("external_id", "tmdb-1")
	movie.Set("name", "Hook Movie")
	movie.Set("runtime", 120)
	if err := app.Save(movie); err != nil {
		t.Fatalf("save movie: %v", err)
	}
	umCol, _ := app.FindCollectionByNameOrId("user_movies")
	um := core.NewRecord(umCol)
	um.Set("user_id", user.Id)
	um.Set("movie_id", movie.Id)
	um.Set("watched_at", "2024-04-01 12:00:00")
	if err := app.Save(um); err != nil {
		t.Fatalf("save user_movie: %v", err)
	}
	var count, runtime int
	_ = app.NonconcurrentDB().NewQuery("SELECT COALESCE(SUM(count),0), COALESCE(SUM(runtime),0) FROM watch_stats WHERE user_id = {:u} AND period = 'month-2024-04'").
		Bind(dbx.Params{"u": user.Id}).Row(&count, &runtime)
	if count != 1 || runtime != 120 {
		t.Errorf("movie stats count=%d runtime=%d, want 1/120", count, runtime)
	}
}

func TestStartupMigratesMailSettingsToPocketBase(t *testing.T) {
	dir := t.TempDir()
	app, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	settingsCol, _ := app.FindCollectionByNameOrId("settings")
	set := func(key, value string) {
		rec := core.NewRecord(settingsCol)
		rec.Set("key", key)
		rec.Set("value", value)
		if err := app.Save(rec); err != nil {
			t.Fatalf("save setting %s: %v", key, err)
		}
	}
	set("smtp_url", "smtps://user:secret@smtp.example.com:465/watchlog@example.com")
	set("watchlog_url", "https://watch.example.com/")
	if err := app.ClearBootstrap(); err != nil {
		t.Fatal(err)
	}

	app2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer app2.ClearBootstrap()
	s := app2.Settings()
	if !s.SMTP.Enabled || s.SMTP.Host != "smtp.example.com" || s.SMTP.Port != 465 ||
		s.SMTP.Username != "user" || s.SMTP.Password != "secret" || !s.SMTP.TLS {
		t.Errorf("startup did not migrate SMTP settings: %+v", s.SMTP)
	}
	if s.Meta.SenderAddress != "watchlog@example.com" || s.Meta.AppURL != "https://watch.example.com" {
		t.Errorf("startup did not migrate meta settings: %+v", s.Meta)
	}
}

func TestNativeViewCollections(t *testing.T) {
	app, _ := openTestApp(t)
	user := createUserRecord(t, app, "viewer", "secret123")

	showsCol, _ := app.FindCollectionByNameOrId("shows")
	show := core.NewRecord(showsCol)
	show.Id = "1"
	show.Set("external_id", 77)
	show.Set("name", "View Show")
	if err := app.Save(show); err != nil {
		t.Fatal(err)
	}
	usCol, _ := app.FindCollectionByNameOrId("user_shows")
	us := core.NewRecord(usCol)
	us.Set("user_id", user.Id)
	us.Set("show_id", show.Id)
	us.Set("is_followed", true)
	if err := app.Save(us); err != nil {
		t.Fatal(err)
	}
	epCol, _ := app.FindCollectionByNameOrId("episodes")
	ep := core.NewRecord(epCol)
	ep.Set("user_id", user.Id)
	ep.Set("show_id", show.Id)
	ep.Set("external_id", 77)
	ep.Set("season_number", 2)
	ep.Set("episode_number", 3)
	ep.Set("watched", true)
	ep.Set("watched_at", "2024-06-05 20:00:00")
	ep.Set("runtime", 42)
	if err := app.Save(ep); err != nil {
		t.Fatal(err)
	}

	stats, err := app.FindFirstRecordByFilter("dashboard_stats", "user_id = {:u}", dbx.Params{"u": user.Id})
	if err != nil {
		t.Fatalf("dashboard_stats view query: %v", err)
	}
	if stats.GetInt("total_shows") != 1 || stats.GetInt("followed_shows") != 1 || stats.GetInt("total_episodes") != 1 || stats.GetInt("total_runtime") != 42 {
		t.Errorf("unexpected dashboard_stats: %+v", stats.FieldsData())
	}
	tl, err := app.FindRecordsByFilter("timeline_items", "user_id = {:u}", "-date", 10, 0, dbx.Params{"u": user.Id})
	if err != nil {
		t.Fatalf("timeline_items view query: %v", err)
	}
	if len(tl) != 1 || tl[0].GetString("type") != "episode" || tl[0].GetString("date") != "2024-06-05" {
		t.Errorf("unexpected timeline_items: %d records", len(tl))
	}
	if col, _ := app.FindCollectionByNameOrId("timeline_items"); col == nil || col.ListRule == nil || *col.ListRule != "user_id = @request.auth.id" {
		t.Error("timeline_items should have owner-only list rule")
	}
}

func TestNativePasswordResetFlow(t *testing.T) {
	app, _ := openTestApp(t)
	createUserRecord(t, app, "resetme", "oldpassword")

	col, _ := app.FindCollectionByNameOrId("users")
	if col.ResetPasswordTemplate.Body == "" || !strings.Contains(col.ResetPasswordTemplate.Body, "/#/reset-password?token=") {
		t.Errorf("reset template does not point to SPA: %q", col.ResetPasswordTemplate.Body)
	}

	tokenCh := make(chan string, 1)
	app.OnMailerRecordPasswordResetSend().BindFunc(func(e *core.MailerRecordEvent) error {
		if e.Meta != nil {
			if tok, _ := e.Meta["token"].(string); tok != "" {
				tokenCh <- tok
			}
		}
		return nil // intercept email sending
	})

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	post := func(path string, body any) int {
		b, _ := json.Marshal(body)
		res, err := http.Post(srv.URL+path, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := post("/api/collections/users/request-password-reset", map[string]any{"email": "resetme@example.com"}); code != 204 {
		t.Fatalf("request-password-reset status = %d, want 204", code)
	}
	var resetToken string
	select {
	case resetToken = <-tokenCh:
	case <-time.After(3 * time.Second):
		t.Fatal("password reset email hook did not provide a token")
	}
	if code := post("/api/collections/users/confirm-password-reset", map[string]any{
		"token": resetToken, "password": "newpassword123", "passwordConfirm": "newpassword123",
	}); code != 204 {
		t.Fatalf("confirm-password-reset status = %d, want 204", code)
	}
	if code := post("/api/collections/users/auth-with-password", map[string]any{
		"identity": "resetme", "password": "newpassword123",
	}); code != 200 {
		t.Fatalf("auth with new password status = %d, want 200", code)
	}
}

func TestNativeAuthAPIAndCollectionRules(t *testing.T) {
	app, _ := openTestApp(t)
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	post := func(path string, body any, token string) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", srv.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	get := func(path, token string) (int, map[string]any) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	// Public user creation is allowed when registration is enabled (default).
	status, created := post("/api/collections/users/records", map[string]any{
		"username": "carol", "email": "carol@example.com",
		"password": "secret123", "passwordConfirm": "secret123",
	}, "")
	if status != 200 {
		t.Fatalf("PB user create status=%d body=%v", status, created)
	}

	// Native auth-with-password using username identity.
	status, auth := post("/api/collections/users/auth-with-password", map[string]any{
		"identity": "carol", "password": "secret123",
	}, "")
	if status != 200 || auth["token"] == nil {
		t.Fatalf("auth status=%d body=%v", status, auth)
	}
	token, _ := auth["token"].(string)

	// Authenticated users can list shows (authReadRules); anonymous gets no rows.
	showsCol, _ := app.FindCollectionByNameOrId("shows")
	show := core.NewRecord(showsCol)
	show.Id = "1"
	show.Set("external_id", 1)
	show.Set("name", "Visible Show")
	if err := app.Save(show); err != nil {
		t.Fatal(err)
	}
	code, body := get("/api/collections/shows/records", token)
	if code != 200 || int(body["totalItems"].(float64)) != 1 {
		t.Errorf("shows list with token = %d totalItems=%v, want 200/1", code, body["totalItems"])
	}
	code, body = get("/api/collections/shows/records", "")
	if code != 200 || int(body["totalItems"].(float64)) != 0 {
		t.Errorf("shows list anonymous = %d totalItems=%v, want 200/0", code, body["totalItems"])
	}

	// Blocked users cannot authenticate.
	rec, _ := app.FindFirstRecordByFilter("users", "username = {:u}", dbx.Params{"u": "carol"})
	rec.Set("blocked", true)
	if err := app.SaveNoValidate(rec); err != nil {
		t.Fatal(err)
	}
	status, _ = post("/api/collections/users/auth-with-password", map[string]any{
		"identity": "carol", "password": "secret123",
	}, "")
	if status == 200 {
		t.Error("blocked user authenticated through PB API")
	}

	// Registration disabled is enforced by the hook.
	settingsCol, _ := app.FindCollectionByNameOrId("settings")
	s := core.NewRecord(settingsCol)
	s.Set("key", "auth_registration")
	s.Set("value", "disabled")
	if err := app.SaveNoValidate(s); err != nil {
		t.Fatal(err)
	}
	status, _ = post("/api/collections/users/records", map[string]any{
		"username": "dave", "email": "dave@example.com",
		"password": "secret123", "passwordConfirm": "secret123",
	}, "")
	if status == 200 {
		t.Error("registration succeeded while auth_registration=disabled")
	}
}
