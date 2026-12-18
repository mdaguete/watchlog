package pbapp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestPasswordDisabledAndAuthRefreshBlocked(t *testing.T) {
	app, _ := openTestApp(t)
	createUserRecord(t, app, "loginuser", "secret123")

	settingsCol, _ := app.FindCollectionByNameOrId("settings")
	set := func(key, value string) {
		rec := core.NewRecord(settingsCol)
		rec.Set("key", key)
		rec.Set("value", value)
		if err := app.SaveNoValidate(rec); err != nil {
			t.Fatal(err)
		}
	}
	set("auth_password", "disabled")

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

	status, _ := post("/api/collections/users/auth-with-password", map[string]any{
		"identity": "loginuser", "password": "secret123",
	}, "")
	if status == 200 {
		t.Error("password login should be disabled")
	}

	// Re-enable password login, authenticate, block user, then refresh token.
	rec, _ := app.FindFirstRecordByFilter("settings", "key = {:k}", dbx.Params{"k": "auth_password"})
	rec.Set("value", "enabled")
	if err := app.SaveNoValidate(rec); err != nil {
		t.Fatal(err)
	}
	status, auth := post("/api/collections/users/auth-with-password", map[string]any{
		"identity": "loginuser", "password": "secret123",
	}, "")
	if status != 200 {
		t.Fatalf("auth status=%d body=%v", status, auth)
	}
	token, _ := auth["token"].(string)
	userRec, _ := app.FindFirstRecordByFilter("users", "username = {:u}", dbx.Params{"u": "loginuser"})
	userRec.Set("blocked", true)
	if err := app.SaveNoValidate(userRec); err != nil {
		t.Fatal(err)
	}
	status, _ = post("/api/collections/users/auth-refresh", map[string]any{}, token)
	if status == 200 {
		t.Error("blocked user should not be able to refresh auth token")
	}
}

func TestUserCreateHookAutoIDAndEpisodeHookErrors(t *testing.T) {
	app, _ := openTestApp(t)
	usersCol, _ := app.FindCollectionByNameOrId("users")
	rec := core.NewRecord(usersCol)
	rec.Set("username", "hooked")
	rec.SetEmail("hooked@example.com")
	rec.SetPassword("secret123")
	rec.Id = ""
	if err := app.OnRecordCreate("users").Trigger(&core.RecordEvent{App: app, Record: rec}); err != nil {
		t.Fatalf("trigger user create hook: %v", err)
	}
	if rec.Id == "" {
		t.Error("user create hook should assign numeric id")
	}
	if rec.GetString("lang") != "es" || rec.GetString("theme") != "system" {
		t.Errorf("defaults not applied: lang=%q theme=%q", rec.GetString("lang"), rec.GetString("theme"))
	}

	// Empty IDs are no-ops.
	if err := onEpisodeCreated(app, "", ""); err != nil {
		t.Errorf("onEpisodeCreated empty: %v", err)
	}
	if err := onEpisodeDeleted(app, "", ""); err != nil {
		t.Errorf("onEpisodeDeleted empty: %v", err)
	}
	if err := syncStats(app, ""); err != nil {
		t.Errorf("syncStats empty: %v", err)
	}

	// Error paths when user_shows is missing.
	if _, err := app.NonconcurrentDB().NewQuery("DROP TABLE user_shows").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := onEpisodeCreated(app, "1", "1"); err == nil {
		t.Error("onEpisodeCreated should fail without user_shows")
	}
	if err := onEpisodeDeleted(app, "1", "1"); err == nil {
		t.Error("onEpisodeDeleted should fail without user_shows")
	}

	// Trigger the registered episode hooks directly to cover their error returns.
	epCol, _ := app.FindCollectionByNameOrId("episodes")
	epRec := core.NewRecord(epCol)
	epRec.Set("user_id", "1")
	epRec.Set("show_id", "1")
	if err := app.OnRecordAfterCreateSuccess("episodes").Trigger(&core.RecordEvent{App: app, Record: epRec}); err == nil {
		t.Error("episode create hook should propagate error")
	}
	if err := app.OnRecordAfterDeleteSuccess("episodes").Trigger(&core.RecordEvent{App: app, Record: epRec}); err == nil {
		t.Error("episode delete hook should propagate error")
	}
}

func TestSyncStatsErrorPathsAndMovieHooks(t *testing.T) {
	app, _ := openTestApp(t)
	user := createUserRecord(t, app, "stat", "secret123")

	// Query error: episodes table missing.
	app2, _ := openTestApp(t)
	if _, err := app2.NonconcurrentDB().NewQuery("DROP TABLE episodes").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := syncStats(app2, "1"); err == nil {
		t.Error("syncStats should fail when episodes table is missing")
	}

	// Insert error: watch_stats table missing but a watched episode exists.
	app3, _ := openTestApp(t)
	u3 := createUserRecord(t, app3, "stat3", "secret123")
	showsCol, _ := app3.FindCollectionByNameOrId("shows")
	show := core.NewRecord(showsCol)
	show.Id = "1"
	show.Set("external_id", 1)
	show.Set("name", "S")
	if err := app3.Save(show); err != nil {
		t.Fatal(err)
	}
	epCol, _ := app3.FindCollectionByNameOrId("episodes")
	ep := core.NewRecord(epCol)
	ep.Set("user_id", u3.Id)
	ep.Set("show_id", show.Id)
	ep.Set("external_id", 1)
	ep.Set("season_number", 1)
	ep.Set("episode_number", 1)
	ep.Set("watched", true)
	ep.Set("watched_at", "2024-03-15 20:00:00")
	if err := app3.Save(ep); err != nil {
		t.Fatal(err)
	}
	// Successful episode update hook path.
	ep.Set("watched_at", "2024-03-16 20:00:00")
	if err := app3.Save(ep); err != nil {
		t.Fatal(err)
	}
	if _, err := app3.NonconcurrentDB().NewQuery("DROP TABLE watch_stats").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := syncStats(app3, u3.Id); err == nil {
		t.Error("syncStats should fail when watch_stats table is missing")
	}
	// Episode update hook error branch.
	if err := app3.OnRecordAfterUpdateSuccess("episodes").Trigger(&core.RecordEvent{App: app3, Record: ep}); err == nil {
		t.Error("episode update hook should propagate syncStats error")
	}

	// Movie hooks create/update/delete, including syncStats error branches.
	moviesCol, _ := app.FindCollectionByNameOrId("movies")
	movie := core.NewRecord(moviesCol)
	movie.Id = "1"
	movie.Set("external_id", "tmdb-1")
	movie.Set("name", "Movie")
	movie.Set("runtime", 100)
	if err := app.Save(movie); err != nil {
		t.Fatal(err)
	}
	umCol, _ := app.FindCollectionByNameOrId("user_movies")
	um := core.NewRecord(umCol)
	um.Set("user_id", user.Id)
	um.Set("movie_id", movie.Id)
	if err := app.Save(um); err != nil {
		t.Fatal(err)
	}
	um.Set("watched_at", "2024-04-01 12:00:00")
	if err := app.Save(um); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(um); err != nil {
		t.Fatal(err)
	}

	// Trigger movie hook error branches by dropping watch_stats.
	app4, _ := openTestApp(t)
	u4 := createUserRecord(t, app4, "mh", "secret123")
	mCol, _ := app4.FindCollectionByNameOrId("movies")
	m := core.NewRecord(mCol)
	m.Id = "1"
	m.Set("external_id", "m1")
	m.Set("name", "M")
	m.Set("runtime", 90)
	if err := app4.Save(m); err != nil {
		t.Fatal(err)
	}
	umCol4, _ := app4.FindCollectionByNameOrId("user_movies")
	um4 := core.NewRecord(umCol4)
	um4.Set("user_id", u4.Id)
	um4.Set("movie_id", m.Id)
	um4.Set("watched_at", "2024-04-01 12:00:00")
	if err := app4.Save(um4); err != nil {
		t.Fatal(err)
	}
	if _, err := app4.NonconcurrentDB().NewQuery("DROP TABLE watch_stats").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := app4.OnRecordAfterCreateSuccess("user_movies").Trigger(&core.RecordEvent{App: app4, Record: um4}); err == nil {
		t.Error("user_movies create hook should propagate error")
	}
	if err := app4.OnRecordAfterUpdateSuccess("user_movies").Trigger(&core.RecordEvent{App: app4, Record: um4}); err == nil {
		t.Error("user_movies update hook should propagate error")
	}
	if err := app4.OnRecordAfterDeleteSuccess("user_movies").Trigger(&core.RecordEvent{App: app4, Record: um4}); err == nil {
		t.Error("user_movies delete hook should propagate error")
	}
}

func TestBootstrapMailSyncWarningAndOpenError(t *testing.T) {
	// Invalid SMTP setting is logged and ignored at startup.
	dir := t.TempDir()
	app, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	settingsCol, _ := app.FindCollectionByNameOrId("settings")
	rec := core.NewRecord(settingsCol)
	rec.Set("key", "smtp_url")
	rec.Set("value", "bad://url")
	if err := app.SaveNoValidate(rec); err != nil {
		t.Fatal(err)
	}
	if err := app.ClearBootstrap(); err != nil {
		t.Fatal(err)
	}
	app2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open with invalid smtp setting should still succeed: %v", err)
	}
	defer app2.ClearBootstrap()

	if _, err := Open("/nonexistent/dir/\x00bad"); err == nil {
		t.Error("Open with invalid path should fail")
	}
}

func TestBootstrapMigrationError(t *testing.T) {
	old := core.AppMigrations
	defer func() { core.AppMigrations = old }()
	core.AppMigrations.Register(func(txApp core.App) error {
		return errors.New("migration boom")
	}, nil, "9999999999_fail_test.go")
	app := New(t.TempDir())
	if err := Bootstrap(app); err == nil {
		t.Error("Bootstrap should fail when an app migration fails")
	}
}

func TestBackupExcludesFilesystemBackups(t *testing.T) {
	app, _ := openTestApp(t)
	fsys, err := app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	if err := fsys.Upload([]byte("old-backup"), "backups/old.zip"); err != nil {
		t.Fatal(err)
	}
	fsys.Close()

	if err := app.CreateBackup("hook-test.zip"); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(app.DataDir(), "backups", "hook-test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "storage/backups/") {
			t.Errorf("backup zip should exclude storage/backups, found %q", f.Name)
		}
	}
}
