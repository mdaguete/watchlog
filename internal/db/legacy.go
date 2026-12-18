package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	_ "modernc.org/sqlite"
)

// legacyTimeLayout is PocketBase's canonical datetime layout (UTC).
const legacyTimeLayout = "2006-01-02 15:04:05.000Z"

// MigrateLegacy imports an existing legacy watchlog.db SQLite database into
// PocketBase collections. It is idempotent: a marker setting is written after
// a successful import. Returns true if data was imported.
func (db *DB) MigrateLegacy(legacyPath string) (bool, error) {
	if db.GetSetting("legacy_migrated") == "true" {
		return false, nil
	}
	if _, err := os.Stat(legacyPath); err != nil {
		return false, nil
	}
	oldDB, err := sql.Open("sqlite", legacyPath+"?mode=ro")
	if err != nil {
		return false, fmt.Errorf("open legacy db: %w", err)
	}
	defer oldDB.Close()
	if err := oldDB.Ping(); err != nil {
		return false, fmt.Errorf("ping legacy db: %w", err)
	}
	if !tableExists(oldDB, "users") {
		return false, nil
	}
	log.Printf("LEGACY: importing %s into PocketBase collections...", legacyPath)

	tx, err := db.conn.Begin()
	if err != nil {
		return false, err
	}
	rollback := func(err error) (bool, error) {
		tx.Rollback()
		return false, err
	}

	if err := copyLegacyUsers(oldDB, tx); err != nil {
		return rollback(fmt.Errorf("users: %w", err))
	}

	specs := []legacyTableSpec{
		{
			name: "shows",
			cols: []string{"id", "external_id", "name", "name_es", "name_en", "tmdb_id", "poster_url", "backdrop_url", "overview", "overview_en", "genres", "genres_en", "status", "total_seasons", "providers"},
		},
		{
			name:     "user_shows",
			cols:     []string{"id", "user_id", "show_id", "is_followed", "is_favorited", "is_archived", "episodes_seen", "followed_at", "updated_at", "snoozed_until"},
			dateCols: []string{"followed_at", "updated_at", "snoozed_until"},
		},
		{
			name:     "episodes",
			cols:     []string{"id", "user_id", "external_id", "show_id", "season_number", "episode_number", "watched", "watched_at", "runtime"},
			dateCols: []string{"watched_at"},
		},
		{
			name: "movies",
			cols: []string{"id", "external_id", "name", "name_es", "name_en", "tmdb_id", "poster_url", "overview", "overview_en", "genres", "genres_en", "runtime", "release_date", "providers"},
		},
		{
			name:     "user_movies",
			cols:     []string{"id", "user_id", "movie_id", "watched_at"},
			dateCols: []string{"watched_at"},
		},
		{
			name: "watch_stats",
			cols: []string{"id", "user_id", "period", "count", "runtime"},
		},
		{
			name:     "show_progress",
			cols:     []string{"id", "user_id", "show_id", "show_name", "last_season_number", "last_episode_number", "last_episode_id", "updated_at"},
			dateCols: []string{"updated_at"},
		},
		{
			name:     "upcoming_cache",
			cols:     []string{"show_id", "show_name", "poster_url", "episode_name", "season_number", "episode_number", "air_date", "overview", "fetched_at"},
			dateCols: []string{"fetched_at"},
			noOldID:  true,
		},
		{
			name:    "settings",
			cols:    []string{"key", "value"},
			noOldID: true,
		},
		{
			name:     "magic_links",
			cols:     []string{"token", "user_id", "purpose", "expires_at"},
			dateCols: []string{"expires_at"},
			noOldID:  true,
		},
		{
			name:    "season_episodes",
			cols:    []string{"show_id", "season_number", "episode_count"},
			noOldID: true,
		},
		{
			name:    "episode_details",
			cols:    []string{"show_id", "season_number", "episode_number", "name", "name_en", "overview", "overview_en", "air_date", "runtime", "still_url"},
			noOldID: true,
		},
		{
			name:     "api_keys",
			cols:     []string{"id", "user_id", "key_hash", "name", "scopes", "created_at", "last_used_at"},
			dateCols: []string{"created_at", "last_used_at"},
		},
		{
			name:     "invitations",
			cols:     []string{"id", "email", "token", "created_at", "expires_at", "accepted_at"},
			dateCols: []string{"created_at", "expires_at", "accepted_at"},
		},
		{
			name:     "import_batches",
			cols:     []string{"id", "user_id", "source", "filename", "status", "entries", "series_matched", "unmatched_series", "created_at", "applied_at"},
			dateCols: []string{"created_at", "applied_at"},
		},
		{
			name: "import_changes",
			cols: []string{"id", "batch_id", "type", "target_id", "title", "season", "episode", "netflix_title", "current_date", "new_date", "selected", "applied"},
		},
		{
			name: "import_unmatched",
			cols: []string{"id", "batch_id", "kind", "netflix_name", "season", "netflix_episode", "watched_date", "resolved"},
		},
		{
			name:     "provider_cache",
			cols:     []string{"media_type", "tmdb_id", "region", "providers", "fetched_at"},
			dateCols: []string{"fetched_at"},
			noOldID:  true,
		},
	}

	for _, spec := range specs {
		if err := copyLegacyTable(oldDB, tx, spec); err != nil {
			return rollback(fmt.Errorf("%s: %w", spec.name, err))
		}
	}

	if err := hashLegacyAPIKeys(tx); err != nil {
		return rollback(fmt.Errorf("api_keys hashing: %w", err))
	}

	if _, err := tx.Exec(`INSERT INTO settings (id, key, value) VALUES ((SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM settings), 'legacy_migrated', 'true')
		ON CONFLICT(key) DO UPDATE SET value = 'true'`); err != nil {
		return rollback(fmt.Errorf("marker: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	log.Printf("LEGACY: import complete")
	return true, nil
}

// hashLegacyAPIKeys replaces any plaintext API keys (pre-v11 style, prefixed
// with "wl_") with their SHA-256 hash. Idempotent.
func hashLegacyAPIKeys(tx *sql.Tx) error {
	rows, err := tx.Query("SELECT id, key_hash FROM api_keys WHERE key_hash LIKE 'wl\\_%' ESCAPE '\\'")
	if err != nil {
		return err
	}
	type item struct {
		id  int64
		key string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.key); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec("UPDATE api_keys SET key_hash = ? WHERE id = ?", HashAPIKey(it.key), it.id); err != nil {
			return err
		}
	}
	return nil
}

type legacyTableSpec struct {
	name     string
	cols     []string
	dateCols []string
	noOldID  bool
}

func copyLegacyUsers(oldDB *sql.DB, tx *sql.Tx) error {
	if !tableExists(oldDB, "users") {
		return nil
	}
	avail := tableColumns(oldDB, "users")
	want := []string{"id", "username", "email", "password_hash", "lang", "created_at", "region", "theme", "blocked"}
	cols := intersectCols(want, avail)
	rows, err := oldDB.Query("SELECT " + strings.Join(cols, ", ") + " FROM users ORDER BY id")
	if err != nil {
		return err
	}
	type userRow struct {
		id, username, email, passwordHash, lang, created, region, theme string
		blocked                                                         int
	}
	var users []userRow
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			rows.Close()
			return err
		}
		m := map[string]any{}
		for i, c := range cols {
			m[c] = vals[i]
		}
		u := userRow{
			id:           asString(m["id"]),
			username:     asString(m["username"]),
			email:        asString(m["email"]),
			passwordHash: asString(m["password_hash"]),
			lang:         asString(m["lang"]),
			created:      asString(m["created_at"]),
			region:       asString(m["region"]),
			theme:        asString(m["theme"]),
			blocked:      asInt(m["blocked"]),
		}
		if u.lang == "" {
			u.lang = "es"
		}
		if u.theme == "" {
			u.theme = "system"
		}
		users = append(users, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	stmt, err := tx.Prepare(`INSERT INTO users (id, password, tokenKey, email, emailVisibility, verified, name, avatar, created, updated, username, lang, region, theme, blocked)
		VALUES (?, ?, ?, ?, 0, 0, ?, '', ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	seenEmails := map[string]bool{}
	for _, u := range users {
		created := legacyPBTime(u.created)
		tokenKey := security.RandomString(50)
		email := u.email
		if email != "" {
			key := strings.ToLower(email)
			if seenEmails[key] {
				log.Printf("LEGACY: duplicate email %q for user %q cleared (PocketBase email is unique)", email, u.username)
				email = ""
			} else {
				seenEmails[key] = true
			}
		}
		if _, err := stmt.Exec(u.id, u.passwordHash, tokenKey, email, u.username, created, created, u.username, u.lang, u.region, u.theme, u.blocked); err != nil {
			return err
		}
	}
	return nil
}

func copyLegacyTable(oldDB *sql.DB, tx *sql.Tx, spec legacyTableSpec) error {
	if !tableExists(oldDB, spec.name) {
		return nil
	}
	avail := tableColumns(oldDB, spec.name)
	cols := intersectCols(spec.cols, avail)
	if len(cols) == 0 {
		return nil
	}
	dateSet := map[string]bool{}
	for _, c := range spec.dateCols {
		dateSet[c] = true
	}
	rows, err := oldDB.Query("SELECT " + strings.Join(cols, ", ") + " FROM " + spec.name)
	if err != nil {
		return err
	}
	var data [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			rows.Close()
			return err
		}
		for i, c := range cols {
			vals[i] = normalizeLegacyValue(vals[i], dateSet[c])
		}
		data = append(data, vals)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}

	var b strings.Builder
	b.WriteString("INSERT INTO ")
	b.WriteString(spec.name)
	b.WriteString(" (")
	if spec.noOldID {
		b.WriteString("id, ")
	}
	b.WriteString(strings.Join(cols, ", "))
	b.WriteString(") VALUES (")
	if spec.noOldID {
		b.WriteString("(SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM ")
		b.WriteString(spec.name)
		b.WriteString("), ")
	}
	for i := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("?")
	}
	b.WriteString(")")
	stmt, err := tx.Prepare(b.String())
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, vals := range data {
		if _, err := stmt.Exec(vals...); err != nil {
			return err
		}
	}
	return nil
}

func normalizeLegacyValue(v any, isDate bool) any {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return normalizeLegacyString(string(x), isDate)
	case time.Time:
		if isDate {
			return watchedText(x)
		}
		return x.Format(WatchedAtLayout)
	case string:
		return normalizeLegacyString(x, isDate)
	default:
		return v
	}
}

func normalizeLegacyString(s string, isDate bool) string {
	if !isDate || strings.TrimSpace(s) == "" {
		return s
	}
	if t := parseDBTime(s); !t.IsZero() {
		return watchedText(t)
	}
	return s
}

func legacyPBTime(s string) string {
	if t := parseDBTime(s); !t.IsZero() {
		return t.UTC().Format(legacyTimeLayout)
	}
	return time.Now().UTC().Format(legacyTimeLayout)
}

func tableExists(db *sql.DB, name string) bool {
	var n int
	db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&n)
	return n > 0
}

func tableColumns(db *sql.DB, table string) map[string]bool {
	out := map[string]bool{}
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
			out[name] = true
		}
	}
	return out
}

func intersectCols(want []string, avail map[string]bool) []string {
	var out []string
	for _, c := range want {
		if avail[c] {
			out = append(out, c)
		}
	}
	return out
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case time.Time:
		return x.Format(WatchedAtLayout)
	default:
		return fmt.Sprint(v)
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case int:
		return x
	case float64:
		return int(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		var n int
		fmt.Sscanf(x, "%d", &n)
		return n
	default:
		return 0
	}
}
