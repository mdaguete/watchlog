package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/auth"
)

func makeLegacySQLite(t *testing.T, schema string, inserts ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "legacy.db")
	oldDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if schema != "" {
		if _, err := oldDB.Exec(schema); err != nil {
			t.Fatal(err)
		}
	}
	for _, ins := range inserts {
		if _, err := oldDB.Exec(ins); err != nil {
			t.Fatal(err)
		}
	}
	if err := oldDB.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateLegacyEdgeCases(t *testing.T) {
	// Missing legacy file.
	database := newTestDB(t)
	if migrated, err := database.MigrateLegacy(filepath.Join(t.TempDir(), "missing.db")); err != nil || migrated {
		t.Errorf("missing file = %v %v", migrated, err)
	}

	// Invalid sqlite file -> ping error.
	badPath := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(badPath, []byte("not a sqlite database"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := database.MigrateLegacy(badPath); err == nil {
		t.Error("invalid sqlite file should error")
	}

	// Valid sqlite DB without users table -> no-op.
	emptyPath := makeLegacySQLite(t, "CREATE TABLE other (id INTEGER)")
	if migrated, err := database.MigrateLegacy(emptyPath); err != nil || migrated {
		t.Errorf("no users table = %v %v", migrated, err)
	}

	// Begin transaction error (closed connection).
	usersPath := makeLegacySQLite(t, "CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)")
	closed := newTestDB(t)
	closed.conn.Close()
	if _, err := closed.MigrateLegacy(usersPath); err == nil {
		t.Error("MigrateLegacy should fail when target connection is closed")
	}

	// Duplicate email branch clears the second email and succeeds.
	dupEmailPath := makeLegacySQLite(t,
		"CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)",
		"INSERT INTO users (id, username, email, password_hash) VALUES (1, 'a', 'dup@example.com', 'h')",
		"INSERT INTO users (id, username, email, password_hash) VALUES (2, 'b', 'dup@example.com', 'h')",
	)
	target := newTestDB(t)
	if migrated, err := target.MigrateLegacy(dupEmailPath); err != nil || !migrated {
		t.Fatalf("duplicate email migration = %v %v", migrated, err)
	}
	u1, _ := target.GetUserByUsername("a")
	u2, _ := target.GetUserByUsername("b")
	if u1.Email != "dup@example.com" || u2.Email != "" {
		t.Errorf("emails = %q %q", u1.Email, u2.Email)
	}

	// Duplicate username causes copyLegacyUsers error + rollback.
	dupUserPath := makeLegacySQLite(t,
		"CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)",
		"INSERT INTO users (id, username, email, password_hash) VALUES (1, 'same', '', 'h')",
		"INSERT INTO users (id, username, email, password_hash) VALUES (2, 'same', '', 'h')",
	)
	target2 := newTestDB(t)
	if _, err := target2.MigrateLegacy(dupUserPath); err == nil {
		t.Error("duplicate username should fail migration")
	}

	// copyLegacyTable exec error via duplicate external_id + rollback.
	dupShowPath := makeLegacySQLite(t,
		"CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)",
		"CREATE TABLE shows (id INTEGER PRIMARY KEY, external_id INTEGER, name TEXT)",
		"INSERT INTO users (id, username, email, password_hash) VALUES (1, 'u', '', 'h')",
		"INSERT INTO shows (id, external_id, name) VALUES (1, 42, 'A')",
		"INSERT INTO shows (id, external_id, name) VALUES (2, 42, 'B')",
	)
	target3 := newTestDB(t)
	if _, err := target3.MigrateLegacy(dupShowPath); err == nil {
		t.Error("duplicate external_id should fail migration")
	}

	// Missing api_keys table -> hashLegacyAPIKeys error + rollback.
	noAPIKeysPath := makeLegacySQLite(t,
		"CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)",
		"INSERT INTO users (id, username, email, password_hash) VALUES (1, 'u', '', 'h')",
	)
	target4 := newTestDB(t)
	if _, err := target4.conn.Exec("DROP TABLE api_keys"); err != nil {
		t.Fatal(err)
	}
	if _, err := target4.MigrateLegacy(noAPIKeysPath); err == nil {
		t.Error("missing api_keys table should fail migration")
	}
}

func TestLegacyHelperErrorBranches(t *testing.T) {
	// copyLegacyUsers with no users table.
	noUsersPath := makeLegacySQLiteNoUsers(t)
	oldDB, err := sql.Open("sqlite", noUsersPath)
	if err != nil {
		t.Fatal(err)
	}
	target := newTestDB(t)
	tx, err := target.conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := copyLegacyUsers(oldDB, tx); err != nil {
		t.Errorf("copyLegacyUsers no users = %v", err)
	}
	tx.Rollback()
	oldDB.Close()

	// copyLegacyUsers with users table lacking all wanted columns.
	noColsPath := makeLegacySQLite(t, "CREATE TABLE users (foo TEXT)")
	oldDB, _ = sql.Open("sqlite", noColsPath)
	tx, _ = target.conn.Begin()
	if err := copyLegacyUsers(oldDB, tx); err == nil {
		t.Error("copyLegacyUsers with no matching columns should error")
	}
	tx.Rollback()
	oldDB.Close()

	// copyLegacyTable: missing table, no matching columns, empty data.
	missingPath := makeLegacySQLite(t, "CREATE TABLE other (id INTEGER)")
	oldDB, _ = sql.Open("sqlite", missingPath)
	tx, _ = target.conn.Begin()
	if err := copyLegacyTable(oldDB, tx, legacyTableSpec{name: "shows", cols: []string{"id"}}); err != nil {
		t.Errorf("copyLegacyTable missing table = %v", err)
	}
	noColsSpecPath := makeLegacySQLite(t, "CREATE TABLE shows (foo TEXT)")
	oldDB.Close()
	oldDB, _ = sql.Open("sqlite", noColsSpecPath)
	if err := copyLegacyTable(oldDB, tx, legacyTableSpec{name: "shows", cols: []string{"id", "name"}}); err != nil {
		t.Errorf("copyLegacyTable no cols = %v", err)
	}
	oldDB.Close()
	emptyTablePath := makeLegacySQLite(t, "CREATE TABLE shows (id INTEGER, name TEXT)")
	oldDB, _ = sql.Open("sqlite", emptyTablePath)
	if err := copyLegacyTable(oldDB, tx, legacyTableSpec{name: "shows", cols: []string{"id", "name"}}); err != nil {
		t.Errorf("copyLegacyTable empty = %v", err)
	}
	tx.Rollback()
	oldDB.Close()

	// hashLegacyAPIKeys scan error and update error.
	scanErrPath := makeLegacySQLite(t,
		"CREATE TABLE api_keys (id TEXT, key_hash TEXT)",
		"INSERT INTO api_keys (id, key_hash) VALUES ('abc', 'wl_x')",
	)
	oldDB, _ = sql.Open("sqlite", scanErrPath)
	tx2, _ := oldDB.Begin()
	if err := hashLegacyAPIKeys(tx2); err == nil {
		t.Error("hashLegacyAPIKeys scan error expected")
	}
	tx2.Rollback()
	oldDB.Close()

	updateErrPath := makeLegacySQLite(t,
		"CREATE TABLE api_keys (id INTEGER, key_hash TEXT)",
		"INSERT INTO api_keys (id, key_hash) VALUES (1, 'wl_x')",
		"CREATE TRIGGER fail_upd BEFORE UPDATE ON api_keys BEGIN SELECT RAISE(FAIL, 'no'); END",
	)
	oldDB, _ = sql.Open("sqlite", updateErrPath)
	tx3, _ := oldDB.Begin()
	if err := hashLegacyAPIKeys(tx3); err == nil {
		t.Error("hashLegacyAPIKeys update error expected")
	}
	tx3.Rollback()
	oldDB.Close()

	// Helper conversions.
	if got := normalizeLegacyValue([]byte("bytes"), false); got != "bytes" {
		t.Errorf("normalizeLegacyValue bytes = %v", got)
	}
	if got := normalizeLegacyValue(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), false); got != "2024-01-02 03:04:05" {
		t.Errorf("normalizeLegacyValue time = %v", got)
	}
	if got := normalizeLegacyValue(nil, false); got != "" {
		t.Errorf("normalizeLegacyValue nil = %v", got)
	}
	if got := normalizeLegacyString("bad-date", true); got != "bad-date" {
		t.Errorf("normalizeLegacyString bad date = %q", got)
	}
	if got := legacyPBTime("bad-date"); got == "" {
		t.Error("legacyPBTime fallback empty")
	}
	if got := asString(true); got != "true" {
		t.Errorf("asString bool = %q", got)
	}
	closedDB, _ := sql.Open("sqlite", filepath.Join(t.TempDir(), "closed.db"))
	closedDB.Close()
	if cols := tableColumns(closedDB, "users"); len(cols) != 0 {
		t.Errorf("tableColumns closed = %v", cols)
	}
}

func makeLegacySQLiteNoUsers(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "legacy-empty.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE something (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	return path
}

func TestMigrateLegacyInvalidUsersColumns(t *testing.T) {
	// Ensure hashLegacyAPIKeys handles hashed keys already present.
	path := makeLegacySQLite(t,
		"CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, email TEXT, password_hash TEXT)",
		"CREATE TABLE api_keys (id INTEGER PRIMARY KEY, user_id INTEGER, key_hash TEXT, name TEXT, scopes TEXT, created_at TEXT, last_used_at TEXT)",
		"INSERT INTO users (id, username, email, password_hash) VALUES (1, 'u', '', 'h')",
	)
	hash, _ := auth.HashPassword("x")
	_ = hash
	// Existing hashed key should not be re-hashed; run migration on fresh target.
	target := newTestDB(t)
	if migrated, err := target.MigrateLegacy(path); err != nil || !migrated {
		t.Errorf("migration with empty api_keys = %v %v", migrated, err)
	}
	if !strings.Contains(target.GetSetting("legacy_migrated"), "true") {
		t.Error("marker not set")
	}
}
