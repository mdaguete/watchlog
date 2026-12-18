package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/models"

	_ "modernc.org/sqlite"
)

func TestCollectionsCreated(t *testing.T) {
	db := newTestDB(t)

	tables := []string{
		"users", "shows", "movies", "user_shows", "episodes", "user_movies",
		"watch_stats", "show_progress", "upcoming_cache", "settings",
		"magic_links", "season_episodes", "episode_details", "api_keys",
		"invitations", "import_batches", "import_changes", "import_unmatched",
		"provider_cache", "_migrations",
	}
	for _, table := range tables {
		var count int
		db.conn.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count)
		if count != 1 {
			t.Errorf("table %q not found", table)
		}
	}

	collections := []string{
		"users", "shows", "movies", "user_shows", "episodes", "user_movies",
		"watch_stats", "show_progress", "upcoming_cache", "settings",
		"magic_links", "season_episodes", "episode_details", "api_keys",
		"invitations",
	}
	_ = collections
	for _, name := range []string{"users", "shows", "movies", "episodes", "user_movies", "settings", "import_changes"} {
		if _, err := db.app.FindCollectionByNameOrId(name); err != nil {
			t.Errorf("collection %q not found: %v", name, err)
		}
	}
}

func TestReopenPersists(t *testing.T) {
	f, _ := os.CreateTemp("", "watchlog-pb-reopen-*.db")
	f.Close()
	defer os.Remove(f.Name())
	defer os.RemoveAll(f.Name() + ".pb")

	db1, err := New(f.Name())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	uid, err := db1.CreateUser("alice", "h")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	sid, err := db1.UpsertShow(models.Show{ExternalID: 42, Name: "Show"})
	if err != nil {
		t.Fatalf("UpsertShow: %v", err)
	}
	token, err := db1.CreateAuthToken(uid)
	if err != nil {
		t.Fatalf("CreateAuthToken: %v", err)
	}
	db1.Close()

	db2, err := New(f.Name())
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db2.Close()
	if _, err := db2.GetUserByUsername("alice"); err != nil {
		t.Errorf("user lost after reopen: %v", err)
	}
	if got, err := db2.GetShow(sid); err != nil || got.Name != "Show" {
		t.Errorf("show lost after reopen: %+v %v", got, err)
	}
	if id, ok := db2.ValidateAuthToken(token); !ok || id != uid {
		t.Errorf("token invalid after reopen: id=%d ok=%v", id, ok)
	}
}

func TestNumericIDsAndPocketBaseRecords(t *testing.T) {
	db := newTestDB(t)

	hash, _ := auth.HashPassword("secret123")
	uid, err := db.CreateUser("alice", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if uid != 1 {
		t.Errorf("first user id = %d, want 1", uid)
	}
	rec, err := db.app.FindRecordById("users", "1")
	if err != nil {
		t.Fatalf("PocketBase user record not found by numeric id: %v", err)
	}
	if rec.GetString("username") != "alice" {
		t.Errorf("PB username = %q", rec.GetString("username"))
	}
	if !rec.ValidatePassword("secret123") {
		t.Error("PB record password validation failed for migrated bcrypt hash")
	}

	sid, err := db.UpsertShow(models.Show{ExternalID: 7, Name: "Test Show"})
	if err != nil {
		t.Fatalf("UpsertShow: %v", err)
	}
	if sid != 1 {
		t.Errorf("first show id = %d, want 1", sid)
	}
	srec, err := db.app.FindRecordById("shows", "1")
	if err != nil {
		t.Fatalf("PocketBase show record not found by numeric id: %v", err)
	}
	if srec.GetString("name") != "Test Show" {
		t.Errorf("PB show name = %q", srec.GetString("name"))
	}
}

func TestLegacyMigration(t *testing.T) {
	legacyPath := filepath.Join(t.TempDir(), "watchlog.db")
	oldDB, err := sql.Open("sqlite", legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	schema := `
CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, password_hash TEXT, lang TEXT DEFAULT 'es', email TEXT DEFAULT '', created_at DATETIME, theme TEXT DEFAULT 'system', blocked INTEGER DEFAULT 0, region TEXT DEFAULT '');
CREATE TABLE shows (id INTEGER PRIMARY KEY, external_id INTEGER, name TEXT, tmdb_id INTEGER DEFAULT 0, poster_url TEXT DEFAULT '', backdrop_url TEXT DEFAULT '', overview TEXT DEFAULT '', overview_en TEXT DEFAULT '', genres TEXT DEFAULT '', genres_en TEXT DEFAULT '', name_es TEXT DEFAULT '', name_en TEXT DEFAULT '', status TEXT DEFAULT '', total_seasons INTEGER DEFAULT 0, providers TEXT DEFAULT '');
CREATE TABLE user_shows (id INTEGER PRIMARY KEY, user_id INTEGER, show_id INTEGER, is_followed INTEGER DEFAULT 1, is_favorited INTEGER DEFAULT 0, is_archived INTEGER DEFAULT 0, episodes_seen INTEGER DEFAULT 0, followed_at DATETIME, updated_at DATETIME, snoozed_until DATETIME);
CREATE TABLE episodes (id INTEGER PRIMARY KEY, user_id INTEGER, external_id INTEGER, show_id INTEGER, season_number INTEGER, episode_number INTEGER, watched INTEGER DEFAULT 1, watched_at DATETIME, runtime INTEGER DEFAULT 0);
CREATE TABLE movies (id INTEGER PRIMARY KEY, external_id TEXT, name TEXT, tmdb_id INTEGER DEFAULT 0, poster_url TEXT DEFAULT '', overview TEXT DEFAULT '', overview_en TEXT DEFAULT '', genres TEXT DEFAULT '', genres_en TEXT DEFAULT '', name_es TEXT DEFAULT '', name_en TEXT DEFAULT '', runtime INTEGER DEFAULT 0, release_date TEXT DEFAULT '', providers TEXT DEFAULT '');
CREATE TABLE user_movies (id INTEGER PRIMARY KEY, user_id INTEGER, movie_id INTEGER, watched_at DATETIME);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT DEFAULT '');
CREATE TABLE api_keys (id INTEGER PRIMARY KEY, user_id INTEGER, key_hash TEXT, name TEXT, scopes TEXT DEFAULT 'read', created_at DATETIME, last_used_at DATETIME);
`
	if _, err := oldDB.Exec(schema); err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("oldpass")
	if _, err := oldDB.Exec(`INSERT INTO users (id, username, email, password_hash, lang, created_at, theme, blocked, region) VALUES (1, 'olduser', 'old@example.com', ?, 'es', '2024-01-02 03:04:05', 'dark', 0, 'US')`, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO shows (id, external_id, name, tmdb_id, status) VALUES (1, 99, 'Legacy Show', 5, 'Ended')`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO user_shows (id, user_id, show_id, is_followed, episodes_seen, followed_at, updated_at) VALUES (1, 1, 1, 1, 1, '2024-01-03 10:00:00', '2024-01-03 10:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO episodes (id, user_id, external_id, show_id, season_number, episode_number, watched, watched_at, runtime) VALUES (1, 1, 99, 1, 1, 1, 1, '2024-01-03 10:00:00', 45)`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO movies (id, external_id, name, tmdb_id, runtime) VALUES (1, 'tmdb-10', 'Legacy Movie', 10, 120)`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO user_movies (id, user_id, movie_id, watched_at) VALUES (1, 1, 1, '2024-02-04 12:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO settings (key, value) VALUES ('setup_complete', 'true')`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO api_keys (id, user_id, key_hash, name, scopes, created_at) VALUES (1, 1, 'wl_plaintext', 'legacy', 'read', '2024-01-01 00:00:00')`); err != nil {
		t.Fatal(err)
	}
	oldDB.Close()

	newPath := filepath.Join(t.TempDir(), "new.db")
	database, err := New(newPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer database.Close()
	migrated, err := database.MigrateLegacy(legacyPath)
	if err != nil {
		t.Fatalf("MigrateLegacy: %v", err)
	}
	if !migrated {
		t.Fatal("expected migration to run")
	}
	if again, _ := database.MigrateLegacy(legacyPath); again {
		t.Error("second MigrateLegacy should be a no-op")
	}

	user, err := database.GetUserByUsername("olduser")
	if err != nil {
		t.Fatalf("legacy user not imported: %v", err)
	}
	if user.ID != 1 || user.Email != "old@example.com" || user.CreatedAt.IsZero() {
		t.Errorf("unexpected imported user: %+v", user)
	}
	if !auth.CheckPassword(user.PasswordHash, "oldpass") {
		t.Error("legacy password hash not preserved")
	}
	token, err := database.CreateAuthToken(user.ID)
	if err != nil || token == "" {
		t.Fatalf("could not issue PB token for legacy user: %v", err)
	}
	if _, ok := database.ValidateAuthToken(token); !ok {
		t.Error("legacy user PB token invalid")
	}
	if r := database.GetUserRegion(1); r != "US" {
		t.Errorf("region = %q, want US", r)
	}
	if database.GetSetting("setup_complete") != "true" {
		t.Error("setting not imported")
	}
	if database.GetSetting("legacy_migrated") != "true" {
		t.Error("legacy_migrated marker missing")
	}
	shows, err := database.GetUserShowsSorted(1, "name")
	if err != nil || len(shows) != 1 || shows[0].Name != "Legacy Show" {
		t.Errorf("legacy user_shows not imported: %+v %v", shows, err)
	}
	eps, err := database.GetEpisodesByShow(1, 1)
	if err != nil || len(eps) != 1 || eps[0].SeasonNumber != 1 {
		t.Errorf("legacy episodes not imported: %+v %v", eps, err)
	}
	movies, err := database.GetUserMoviesSorted(1, "recent")
	if err != nil || len(movies) != 1 || movies[0].Name != "Legacy Movie" {
		t.Errorf("legacy movies not imported: %+v %v", movies, err)
	}
	if _, _, ok := database.ValidateAPIKey("wl_plaintext"); !ok {
		t.Error("legacy plaintext API key not hashed/imported")
	}
}
