package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"github.com/mdaguete/watchlog/internal/models"
	"github.com/mdaguete/watchlog/internal/pbapp"
)

// HashAPIKey returns the hex-encoded SHA-256 of a raw API key. API keys are
// high-entropy random tokens, so a fast hash (not bcrypt) is sufficient to
// avoid storing recoverable secrets at rest while keeping lookups O(1).
func HashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// DB wraps the embedded PocketBase application. Domain data lives in
// PocketBase collections; complex read queries use PocketBase's SQLite
// connection directly.
type DB struct {
	conn    *sql.DB
	app     core.App
	path    string
	ownsApp bool
}

// New opens a standalone PocketBase-backed database. It is primarily used by
// tests and CLI tools; the server uses NewWithApp with its own PocketBase app.
func New(path string) (*DB, error) {
	dataDir := path + ".pb"
	app, err := pbapp.Open(dataDir)
	if err != nil {
		return nil, fmt.Errorf("open pocketbase: %w", err)
	}
	return NewWithApp(app, filepath.Join(dataDir, "data.db")), nil
}

// NewWithApp wraps an already bootstrapped PocketBase app.
func NewWithApp(app core.App, dbPath string) *DB {
	raw := app.NonconcurrentDB().Unwrap().(*dbx.DB).DB()
	return &DB{conn: raw, app: app, path: dbPath}
}

// App exposes the underlying PocketBase app.
func (db *DB) App() core.App { return db.app }

// --- Record API helpers ---

// nextNumericID returns the next sequential numeric record id for a collection,
// preserving the legacy integer ids that handlers, URLs and imports rely on.
func nextNumericID(app core.App, collection string) (string, error) {
	var next int64
	if err := app.NonconcurrentDB().
		NewQuery("SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM " + collection).
		Row(&next); err != nil {
		return "", err
	}
	return strconv.FormatInt(next, 10), nil
}

// newRecordWithID builds a new PocketBase record with the next numeric id.
func newRecordWithID(app core.App, collection string) (*core.Record, error) {
	col, err := app.FindCachedCollectionByNameOrId(collection)
	if err != nil {
		return nil, err
	}
	id, err := nextNumericID(app, collection)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Id = id
	return rec, nil
}

func (db *DB) newRecord(collection string) (*core.Record, error) {
	return newRecordWithID(db.app, collection)
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

func parseRecordID(rec *core.Record) (int64, error) {
	return strconv.ParseInt(rec.Id, 10, 64)
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func (db *DB) findUserShow(userID, showID int64) (*core.Record, error) {
	return db.findUserShowByIDs(idStr(userID), idStr(showID))
}

func (db *DB) findUserShowByIDs(userID, showID string) (*core.Record, error) {
	return db.app.FindFirstRecordByFilter("user_shows",
		"user_id = {:u} && show_id = {:s}",
		dbx.Params{"u": userID, "s": showID})
}

func (db *DB) findEpisode(userID, showID int64, season, episode int) (*core.Record, error) {
	return db.app.FindFirstRecordByFilter("episodes",
		"user_id = {:u} && show_id = {:s} && season_number = {:sn} && episode_number = {:ep}",
		dbx.Params{
			"u":  idStr(userID),
			"s":  idStr(showID),
			"sn": season,
			"ep": episode,
		})
}

// createEpisodeWithoutUserShowBump creates an episode while restoring any
// hook-driven user_shows changes, matching the legacy importer/date helpers
// that intentionally leave the denormalized counter alone.
func (db *DB) createEpisodeWithoutUserShowBump(rec *core.Record) error {
	userShow, usErr := db.findUserShowByIDs(rec.GetString("user_id"), rec.GetString("show_id"))
	if err := db.app.Save(rec); err != nil {
		return err
	}
	if usErr == nil && userShow != nil {
		if err := db.app.SaveNoValidate(userShow); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) Close() error {
	if db.ownsApp && db.app != nil {
		return db.app.ClearBootstrap()
	}
	return nil
}

// --- Users ---

func (db *DB) HasUsers() bool {
	var count int
	db.conn.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count > 0
}

func (db *DB) CreateUser(username, passwordHash string) (int64, error) {
	var id int64
	err := db.app.RunInTransaction(func(txApp core.App) error {
		col, err := txApp.FindCachedCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		if err := txApp.NonconcurrentDB().NewQuery("SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM users").Row(&id); err != nil {
			return err
		}
		rec := core.NewRecord(col)
		rec.Id = strconv.FormatInt(id, 10)
		rec.Set("username", username)
		rec.SetEmail("")
		rec.Set("lang", "es")
		rec.Set("region", "")
		rec.Set("theme", "system")
		rec.Set("blocked", false)
		rec.Set("tokenKey", security.RandomString(50))
		setRecordPassword(rec, passwordHash)
		return txApp.SaveNoValidate(rec)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// setRecordPassword stores a bcrypt hash directly when given one, otherwise
// hashes the provided plaintext (or leaves the password empty/unusable).
func setRecordPassword(rec *core.Record, value string) {
	switch {
	case value == "":
		rec.SetRaw("password", "")
	case strings.HasPrefix(value, "$2"):
		rec.SetRaw("password", value)
	default:
		rec.Set("password", value)
	}
}

func (db *DB) GetUserByUsername(username string) (models.User, error) {
	var u models.User
	var created string
	err := db.conn.QueryRow("SELECT id, username, email, password AS password_hash, created FROM users WHERE username = ?", username).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &created)
	u.CreatedAt = parseDBTime(created)
	return u, err
}

func (db *DB) GetUserByID(id int64) (models.User, error) {
	var u models.User
	var created string
	err := db.conn.QueryRow("SELECT id, username, email, password AS password_hash, created FROM users WHERE id = ?", id).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &created)
	u.CreatedAt = parseDBTime(created)
	return u, err
}

func (db *DB) GetUserLang(userID int64) string {
	var lang string
	err := db.conn.QueryRow("SELECT lang FROM users WHERE id = ?", userID).Scan(&lang)
	if err != nil || lang == "" {
		return "es"
	}
	return lang
}

func (db *DB) updateUserField(userID int64, field string, value any) error {
	rec, err := db.app.FindRecordById("users", idStr(userID))
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set(field, value)
	return db.app.SaveNoValidate(rec)
}

func (db *DB) SetUserLang(userID int64, lang string) error {
	return db.updateUserField(userID, "lang", lang)
}

// GetUserRegion returns the user's streaming-provider region (ISO 3166-1),
// defaulting to ES when unset.
func (db *DB) GetUserRegion(userID int64) string {
	var region string
	db.conn.QueryRow("SELECT region FROM users WHERE id = ?", userID).Scan(&region)
	if region == "" {
		return "ES"
	}
	return region
}

func (db *DB) SetUserRegion(userID int64, region string) error {
	return db.updateUserField(userID, "region", region)
}

func (db *DB) GetUserTheme(userID int64) string {
	var theme string
	err := db.conn.QueryRow("SELECT theme FROM users WHERE id = ?", userID).Scan(&theme)
	if err != nil || theme == "" {
		return "system"
	}
	return theme
}

func (db *DB) SetUserTheme(userID int64, theme string) error {
	return db.updateUserField(userID, "theme", theme)
}

// --- Settings (key-value store) ---

func (db *DB) GetSetting(key string) string {
	rec, err := db.app.FindFirstRecordByFilter("settings", "key = {:k}", dbx.Params{"k": key})
	if err != nil {
		return ""
	}
	return rec.GetString("value")
}

func (db *DB) SetSetting(key, value string) error {
	rec, err := db.app.FindFirstRecordByFilter("settings", "key = {:k}", dbx.Params{"k": key})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("settings")
		if err != nil {
			return err
		}
		rec.Set("key", key)
	}
	rec.Set("value", value)
	return db.app.Save(rec)
}

// --- Shows (shared catalog) ---

func (db *DB) UpsertShow(s models.Show) (int64, error) {
	rec, err := db.app.FindFirstRecordByFilter("shows", "external_id = {:e}", dbx.Params{"e": s.ExternalID})
	if err != nil && !isNoRows(err) {
		return 0, err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("shows")
		if err != nil {
			return 0, err
		}
		rec.Set("external_id", s.ExternalID)
		rec.Set("name", s.Name)
		rec.Set("name_es", "")
		rec.Set("name_en", "")
		rec.Set("tmdb_id", s.TMDBID)
		rec.Set("poster_url", s.PosterURL)
		rec.Set("backdrop_url", s.BackdropURL)
		rec.Set("overview", s.Overview)
		rec.Set("overview_en", "")
		rec.Set("genres", s.Genres)
		rec.Set("genres_en", "")
		rec.Set("status", s.Status)
		rec.Set("total_seasons", s.TotalSeasons)
		rec.Set("providers", "")
	} else {
		if s.Name != "" {
			rec.Set("name", s.Name)
		}
		if s.TMDBID > rec.GetInt("tmdb_id") {
			rec.Set("tmdb_id", s.TMDBID)
		}
		if s.PosterURL != "" {
			rec.Set("poster_url", s.PosterURL)
		}
		if s.BackdropURL != "" {
			rec.Set("backdrop_url", s.BackdropURL)
		}
		if s.Overview != "" {
			rec.Set("overview", s.Overview)
		}
		if s.Genres != "" {
			rec.Set("genres", s.Genres)
		}
		if s.Status != "" {
			rec.Set("status", s.Status)
		}
		if s.TotalSeasons > rec.GetInt("total_seasons") {
			rec.Set("total_seasons", s.TotalSeasons)
		}
	}
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

func (db *DB) GetShow(id int64) (models.Show, error) {
	var s models.Show
	err := db.conn.QueryRow("SELECT id, external_id, name, name_es, name_en, tmdb_id, poster_url, backdrop_url, overview, overview_en, genres, genres_en, status, total_seasons FROM shows WHERE id = ?", id).
		Scan(&s.ID, &s.ExternalID, &s.Name, &s.NameES, &s.NameEN, &s.TMDBID, &s.PosterURL, &s.BackdropURL, &s.Overview, &s.OverviewEN, &s.Genres, &s.GenresEN, &s.Status, &s.TotalSeasons)
	return s, err
}

// decodeProviders decodes a stored JSON provider list (empty-safe).
func decodeProviders(s string) []models.Provider {
	if s == "" {
		return nil
	}
	var ps []models.Provider
	json.Unmarshal([]byte(s), &ps)
	return ps
}

// GetProviderCache returns the cached providers for a title in a region, the
// fetch timestamp (RFC3339), and whether a cache row exists.
func (db *DB) GetProviderCache(mediaType string, tmdbID int, region string) ([]models.Provider, string, bool) {
	var providers, fetchedAt string
	err := db.conn.QueryRow(
		"SELECT providers, fetched_at FROM provider_cache WHERE media_type = ? AND tmdb_id = ? AND region = ?",
		mediaType, tmdbID, region).Scan(&providers, &fetchedAt)
	if err != nil {
		return nil, "", false
	}
	return decodeProviders(providers), fetchedAt, true
}

// UpsertProviderCache stores the providers for a (media, tmdb_id, region).
func (db *DB) UpsertProviderCache(mediaType string, tmdbID int, region string, providers []models.Provider) error {
	b, _ := json.Marshal(providers)
	rec, err := db.app.FindFirstRecordByFilter("provider_cache",
		"media_type = {:mt} && tmdb_id = {:id} && region = {:r}",
		dbx.Params{"mt": mediaType, "id": tmdbID, "r": region})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("provider_cache")
		if err != nil {
			return err
		}
		rec.Set("media_type", mediaType)
		rec.Set("tmdb_id", tmdbID)
		rec.Set("region", region)
	}
	rec.Set("providers", string(b))
	rec.Set("fetched_at", time.Now().UTC().Format(time.RFC3339))
	return db.app.Save(rec)
}

// GetShowIDByName returns the id of an existing catalog show with the exact
// name, or 0. Used during import to attach episodes to the already-imported
// show instead of creating a duplicate per episode.
func (db *DB) GetShowIDByName(name string) int64 {
	recs, err := db.app.FindRecordsByFilter("shows", "name = {:n}", "id", 1, 0, dbx.Params{"n": name})
	if err != nil || len(recs) == 0 {
		return 0
	}
	id, err := parseRecordID(recs[0])
	if err != nil {
		return 0
	}
	return id
}

// RawQuery executes a raw SQL query and returns the rows. The caller must close
// the rows when done. For use by CLI tools that need flexible reads.
func (db *DB) RawQuery(query string, args ...any) (*sql.Rows, error) {
	return db.conn.Query(query, args...)
}

func (db *DB) GetShowByTMDBID(tmdbID int, id *int64) {
	rec, err := db.app.FindFirstRecordByFilter("shows", "tmdb_id = {:t}", dbx.Params{"t": tmdbID})
	if err != nil {
		return
	}
	if parsed, err := parseRecordID(rec); err == nil {
		*id = parsed
	}
}

func (db *DB) UpdateShowTMDB(id int64, tmdbID int, posterURL, backdropURL, overview, genres, status string, totalSeasons int) error {
	rec, err := db.app.FindRecordById("shows", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("tmdb_id", tmdbID)
	rec.Set("poster_url", posterURL)
	rec.Set("backdrop_url", backdropURL)
	rec.Set("overview", overview)
	rec.Set("genres", genres)
	rec.Set("status", status)
	rec.Set("total_seasons", totalSeasons)
	return db.app.Save(rec)
}

func (db *DB) UpdateShowTMDBNames(id int64, nameES, nameEN string) error {
	rec, err := db.app.FindRecordById("shows", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("name_es", nameES)
	rec.Set("name_en", nameEN)
	return db.app.Save(rec)
}

func (db *DB) UpdateShowTMDBEN(id int64, overviewEN, genresEN string) error {
	rec, err := db.app.FindRecordById("shows", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("overview_en", overviewEN)
	rec.Set("genres_en", genresEN)
	return db.app.Save(rec)
}

func (db *DB) GetShowsWithoutTMDB() ([]models.Show, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, tmdb_id, poster_url, backdrop_url, overview, genres, status, total_seasons FROM shows WHERE tmdb_id = 0 ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shows []models.Show
	for rows.Next() {
		var s models.Show
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.Name, &s.TMDBID, &s.PosterURL, &s.BackdropURL, &s.Overview, &s.Genres, &s.Status, &s.TotalSeasons); err != nil {
			return nil, err
		}
		shows = append(shows, s)
	}
	return shows, nil
}

func (db *DB) AddShowFromTMDB(tmdbID int, name, posterURL, backdropURL, overview, genres, status string, totalSeasons int) (int64, error) {
	rec, err := db.app.FindFirstRecordByFilter("shows", "external_id = {:e}", dbx.Params{"e": tmdbID})
	if err != nil && !isNoRows(err) {
		return 0, err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("shows")
		if err != nil {
			return 0, err
		}
		rec.Set("external_id", tmdbID)
		rec.Set("name", name)
		rec.Set("name_es", "")
		rec.Set("name_en", "")
		rec.Set("overview_en", "")
		rec.Set("genres_en", "")
		rec.Set("providers", "")
	}
	rec.Set("tmdb_id", tmdbID)
	rec.Set("poster_url", posterURL)
	rec.Set("backdrop_url", backdropURL)
	rec.Set("overview", overview)
	rec.Set("genres", genres)
	rec.Set("status", status)
	rec.Set("total_seasons", totalSeasons)
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

// --- User Shows (per-user tracking) ---

func (db *DB) UpsertUserShow(userID, showID int64, isFollowed, isFavorited, isArchived bool, episodesSeen int, followedAt time.Time) error {
	rec, err := db.findUserShow(userID, showID)
	if err != nil && !isNoRows(err) {
		return err
	}
	now := watchedText(time.Now())
	if isNoRows(err) {
		rec, err = db.newRecord("user_shows")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("show_id", idStr(showID))
		rec.Set("is_followed", isFollowed)
		rec.Set("is_favorited", isFavorited)
		rec.Set("is_archived", isArchived)
		rec.Set("episodes_seen", episodesSeen)
		rec.Set("followed_at", watchedText(followedAt))
		rec.Set("updated_at", now)
		rec.Set("snoozed_until", "")
	} else {
		rec.Set("is_followed", rec.GetBool("is_followed") || isFollowed)
		rec.Set("is_favorited", rec.GetBool("is_favorited") || isFavorited)
		rec.Set("is_archived", rec.GetBool("is_archived") || isArchived)
		if episodesSeen > rec.GetInt("episodes_seen") {
			rec.Set("episodes_seen", episodesSeen)
		}
		rec.Set("updated_at", now)
	}
	return db.app.Save(rec)
}

func (db *DB) GetUserShowsSorted(userID int64, sort string) ([]models.UserShow, error) {
	return db.GetUserShowsFiltered(userID, sort, "")
}

func (db *DB) GetUserShowsFiltered(userID int64, sort, filter string) ([]models.UserShow, error) {
	var orderClause string
	var joinClause string
	switch sort {
	case "name":
		orderClause = "ORDER BY s.name ASC"
	case "episodes":
		orderClause = "ORDER BY us.episodes_seen DESC, s.name ASC"
	case "followed":
		orderClause = "ORDER BY us.followed_at DESC, s.name ASC"
	default: // recent — last episode watched
		joinClause = `LEFT JOIN (SELECT show_id, MAX(watched_at) as last_watched FROM episodes WHERE user_id = ? GROUP BY show_id) ew ON ew.show_id = s.id`
		orderClause = `ORDER BY COALESCE(ew.last_watched, sp.updated_at, us.followed_at) DESC, s.name ASC`
	}

	var filterClause string
	// available = total episodes known from TMDB (season_episodes, real seasons).
	const available = `COALESCE((SELECT SUM(se.episode_count) FROM season_episodes se WHERE se.show_id = s.id AND se.season_number > 0), 0)`
	switch filter {
	case "favorites":
		filterClause = "AND us.is_favorited = 1"
	case "archived":
		filterClause = "AND us.is_archived = 1"
	case "watching": // episodes still left to watch (or unknown episode count)
		filterClause = "AND us.is_archived = 0 AND (" + available + " = 0 OR us.episodes_seen < " + available + ")"
	case "completed": // caught up: watched all available episodes
		filterClause = "AND us.is_archived = 0 AND " + available + " > 0 AND us.episodes_seen >= " + available
	default:
		filterClause = "AND us.is_archived = 0" // hide archived by default
	}

	query := `SELECT s.id, s.external_id, s.name, s.name_es, s.name_en, s.tmdb_id, s.poster_url, s.backdrop_url, s.overview, s.genres, s.status, s.total_seasons,
		us.is_followed, us.is_favorited, us.is_archived, us.episodes_seen, us.followed_at, us.updated_at
		FROM user_shows us
		JOIN shows s ON s.id = us.show_id
		LEFT JOIN show_progress sp ON sp.show_id = s.id AND sp.user_id = us.user_id
		` + joinClause + `
		WHERE us.user_id = ? AND us.is_followed = 1 ` + filterClause + ` ` + orderClause

	var rows *sql.Rows
	var err error
	if sort == "recent" {
		rows, err = db.conn.Query(query, userID, userID)
	} else {
		rows, err = db.conn.Query(query, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shows []models.UserShow
	for rows.Next() {
		var us models.UserShow
		var followedAt, updatedAt string
		if err := rows.Scan(&us.ID, &us.ExternalID, &us.Name, &us.NameES, &us.NameEN, &us.TMDBID, &us.PosterURL, &us.BackdropURL, &us.Overview, &us.Genres, &us.Status, &us.TotalSeasons,
			&us.IsFollowed, &us.IsFavorited, &us.IsArchived, &us.EpisodesSeen, &followedAt, &updatedAt); err != nil {
			return nil, err
		}
		us.FollowedAt = parseDBTime(followedAt)
		us.UpdatedAt = parseDBTime(updatedAt)
		shows = append(shows, us)
	}
	return shows, nil
}

func (db *DB) GetUserShow(userID, showID int64) (models.UserShow, error) {
	var us models.UserShow
	var followedAt, updatedAt string
	err := db.conn.QueryRow(`SELECT s.id, s.external_id, s.name, s.name_es, s.name_en, s.tmdb_id, s.poster_url, s.backdrop_url, s.overview, s.overview_en, s.genres, s.genres_en, s.status, s.total_seasons,
		us.is_followed, us.is_favorited, us.is_archived, us.episodes_seen, us.followed_at, us.updated_at
		FROM user_shows us JOIN shows s ON s.id = us.show_id
		WHERE us.user_id = ? AND us.show_id = ?`, userID, showID).
		Scan(&us.ID, &us.ExternalID, &us.Name, &us.NameES, &us.NameEN, &us.TMDBID, &us.PosterURL, &us.BackdropURL, &us.Overview, &us.OverviewEN, &us.Genres, &us.GenresEN, &us.Status, &us.TotalSeasons,
			&us.IsFollowed, &us.IsFavorited, &us.IsArchived, &us.EpisodesSeen, &followedAt, &updatedAt)
	us.FollowedAt = parseDBTime(followedAt)
	us.UpdatedAt = parseDBTime(updatedAt)
	return us, err
}

func (db *DB) toggleUserShowField(userID, showID int64, field string) error {
	rec, err := db.findUserShow(userID, showID)
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set(field, !rec.GetBool(field))
	rec.Set("updated_at", watchedText(time.Now()))
	return db.app.Save(rec)
}

func (db *DB) ToggleUserShowFollow(userID, showID int64) error {
	return db.toggleUserShowField(userID, showID, "is_followed")
}

func (db *DB) ToggleUserShowFavorite(userID, showID int64) error {
	return db.toggleUserShowField(userID, showID, "is_favorited")
}

func (db *DB) ToggleUserShowArchive(userID, showID int64) error {
	return db.toggleUserShowField(userID, showID, "is_archived")
}

func (db *DB) GetUserShowField(userID, showID int64, field string, dest *bool) {
	rec, err := db.findUserShow(userID, showID)
	if err != nil {
		*dest = false
		return
	}
	*dest = rec.GetBool(field)
}

// AutoArchiveIfComplete archives a show if it's ended/canceled and fully watched.
func (db *DB) AutoArchiveIfComplete(userID, showID int64) bool {
	show, err := db.app.FindRecordById("shows", idStr(showID))
	if err != nil {
		return false
	}
	status := show.GetString("status")
	if status != "Ended" && status != "Canceled" {
		return false
	}

	// Get total episodes from season_episodes
	var totalEpisodes int
	db.conn.QueryRow("SELECT COALESCE(SUM(episode_count), 0) FROM season_episodes WHERE show_id = ?", showID).Scan(&totalEpisodes)
	if totalEpisodes == 0 {
		return false
	}

	// Count watched episodes
	var watchedCount int
	db.conn.QueryRow("SELECT COUNT(*) FROM episodes WHERE user_id = ? AND show_id = ?", userID, showID).Scan(&watchedCount)

	if watchedCount >= totalEpisodes {
		if rec, err := db.findUserShow(userID, showID); err == nil {
			rec.Set("is_archived", true)
			rec.Set("updated_at", watchedText(time.Now()))
			_ = db.app.Save(rec)
		}
		return true
	}
	return false
}

// AutoUnarchiveIfIncomplete unarchives a show if it was auto-archived but is no longer fully watched.
func (db *DB) AutoUnarchiveIfIncomplete(userID, showID int64) bool {
	rec, err := db.findUserShow(userID, showID)
	if err != nil || !rec.GetBool("is_archived") {
		return false
	}

	// Check if show is ended or canceled (only auto-unarchive these)
	show, err := db.app.FindRecordById("shows", idStr(showID))
	if err != nil {
		return false
	}
	status := show.GetString("status")
	if status != "Ended" && status != "Canceled" {
		return false
	}

	rec.Set("is_archived", false)
	rec.Set("updated_at", watchedText(time.Now()))
	_ = db.app.Save(rec)
	return true
}

// UnarchiveForNewSeason unarchives a show for all users who have it archived,
// if the show is "Returning Series" and has new seasons available.
func (db *DB) UnarchiveForNewSeason(showID int64, newSeasonCount int) {
	show, err := db.app.FindRecordById("shows", idStr(showID))
	if err != nil || show.GetString("status") != "Returning Series" {
		return
	}
	// Get previously cached season count
	oldCount, _ := db.app.CountRecords("season_episodes", dbx.HashExp{"show_id": idStr(showID)})
	// If new seasons were added, unarchive for all users
	if newSeasonCount > int(oldCount) {
		recs, err := db.app.FindRecordsByFilter("user_shows",
			"show_id = {:s} && is_archived = true",
			"", 0, 0, dbx.Params{"s": idStr(showID)})
		if err != nil {
			return
		}
		for _, rec := range recs {
			rec.Set("is_archived", false)
			rec.Set("updated_at", watchedText(time.Now()))
			_ = db.app.Save(rec)
		}
	}
}

// SnoozeShow sets a snooze-until date for a show (hides from continue watching).
func (db *DB) SnoozeShow(userID, showID int64, until time.Time) error {
	rec, err := db.findUserShow(userID, showID)
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set("snoozed_until", watchedText(until))
	return db.app.Save(rec)
}

// UnsnoozeShow clears the snooze for a show.
func (db *DB) UnsnoozeShow(userID, showID int64) error {
	rec, err := db.findUserShow(userID, showID)
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set("snoozed_until", "")
	return db.app.Save(rec)
}

func (db *DB) FollowShow(userID, showID int64) error {
	now := watchedText(time.Now())
	rec, err := db.findUserShow(userID, showID)
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("user_shows")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("show_id", idStr(showID))
		rec.Set("is_favorited", false)
		rec.Set("is_archived", false)
		rec.Set("episodes_seen", 0)
		rec.Set("followed_at", now)
		rec.Set("snoozed_until", "")
	}
	rec.Set("is_followed", true)
	rec.Set("updated_at", now)
	return db.app.Save(rec)
}

func (db *DB) SearchShows(query string) ([]models.Show, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, name_es, name_en, tmdb_id, poster_url, backdrop_url, overview, genres, status, total_seasons FROM shows WHERE name LIKE ? OR name_es LIKE ? OR name_en LIKE ? ORDER BY name LIMIT 20", "%"+query+"%", "%"+query+"%", "%"+query+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shows []models.Show
	for rows.Next() {
		var s models.Show
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.Name, &s.NameES, &s.NameEN, &s.TMDBID, &s.PosterURL, &s.BackdropURL, &s.Overview, &s.Genres, &s.Status, &s.TotalSeasons); err != nil {
			return nil, err
		}
		shows = append(shows, s)
	}
	return shows, nil
}

func (db *DB) GetFollowedShowsWithTMDB(userID int64) ([]models.UserShow, error) {
	rows, err := db.conn.Query(`SELECT s.id, s.external_id, s.name, s.name_es, s.name_en, s.tmdb_id, s.poster_url, s.backdrop_url, s.overview, s.genres, s.status, s.total_seasons,
		us.is_followed, us.is_favorited, us.is_archived, us.episodes_seen, us.followed_at, us.updated_at
		FROM user_shows us JOIN shows s ON s.id = us.show_id
		WHERE us.user_id = ? AND us.is_followed = 1 AND s.tmdb_id > 0 AND s.status != 'Ended' AND s.status != 'Canceled'
		ORDER BY s.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shows []models.UserShow
	for rows.Next() {
		var us models.UserShow
		var followedAt, updatedAt string
		if err := rows.Scan(&us.ID, &us.ExternalID, &us.Name, &us.NameES, &us.NameEN, &us.TMDBID, &us.PosterURL, &us.BackdropURL, &us.Overview, &us.Genres, &us.Status, &us.TotalSeasons,
			&us.IsFollowed, &us.IsFavorited, &us.IsArchived, &us.EpisodesSeen, &followedAt, &updatedAt); err != nil {
			return nil, err
		}
		us.FollowedAt = parseDBTime(followedAt)
		us.UpdatedAt = parseDBTime(updatedAt)
		shows = append(shows, us)
	}
	return shows, nil
}

// --- Episodes (per-user) ---

// WatchedAtLayout is the canonical SQLite datetime text format (ISO-8601,
// no timezone). Storing watched_at in this layout keeps it sortable and usable
// with SQLite's native date/time functions (date/datetime/strftime), unlike
// Go's time.String() format which SQLite cannot parse.
const WatchedAtLayout = "2006-01-02 15:04:05"

// watchedText formats a time for watched_at storage; zero times become "".
func watchedText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(WatchedAtLayout)
}

// parseDBTime parses a watched_at value read as text. The SQLite driver does not
// reliably auto-convert every stored layout to time.Time, so read it as a string
// and parse tolerantly (canonical ISO, RFC3339, or legacy Go time.String()).
func parseDBTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, l := range []string{
		WatchedAtLayout,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.000Z",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05.999999999 +0000 UTC",
	} {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (db *DB) InsertEpisode(e models.Episode) error {
	_, err := db.findEpisode(e.UserID, e.ShowID, e.SeasonNumber, e.EpisodeNumber)
	if err == nil {
		return nil
	}
	if !isNoRows(err) {
		return err
	}
	rec, err := db.newRecord("episodes")
	if err != nil {
		return err
	}
	rec.Set("user_id", idStr(e.UserID))
	rec.Set("external_id", e.ExternalID)
	rec.Set("show_id", idStr(e.ShowID))
	rec.Set("season_number", e.SeasonNumber)
	rec.Set("episode_number", e.EpisodeNumber)
	rec.Set("watched", e.Watched)
	rec.Set("watched_at", watchedText(e.WatchedAt))
	rec.Set("runtime", e.Runtime)
	return db.createEpisodeWithoutUserShowBump(rec)
}

func (db *DB) GetEpisodesByShow(userID, showID int64) ([]models.Episode, error) {
	rows, err := db.conn.Query("SELECT id, user_id, external_id, show_id, season_number, episode_number, watched, watched_at, runtime FROM episodes WHERE user_id = ? AND show_id = ? ORDER BY season_number, episode_number", userID, showID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var eps []models.Episode
	for rows.Next() {
		var e models.Episode
		var wa string
		if err := rows.Scan(&e.ID, &e.UserID, &e.ExternalID, &e.ShowID, &e.SeasonNumber, &e.EpisodeNumber, &e.Watched, &wa, &e.Runtime); err != nil {
			return nil, err
		}
		e.WatchedAt = parseDBTime(wa)
		eps = append(eps, e)
	}
	return eps, nil
}

func (db *DB) MarkEpisodeWatched(userID, showID int64, season, episode int) error {
	_, err := db.findEpisode(userID, showID, season, episode)
	if err == nil {
		return nil
	}
	if !isNoRows(err) {
		return err
	}
	rec, err := db.newRecord("episodes")
	if err != nil {
		return err
	}
	rec.Set("user_id", idStr(userID))
	rec.Set("external_id", 0)
	rec.Set("show_id", idStr(showID))
	rec.Set("season_number", season)
	rec.Set("episode_number", episode)
	rec.Set("watched", true)
	rec.Set("watched_at", watchedText(time.Now()))
	rec.Set("runtime", 0)
	return db.app.Save(rec)
}

// MarkEpisodeWatchedAt marks an episode watched with a specific date, inserting
// it if absent or updating the date if already present. Used by the viewing
// history import when adding a newly-reconciled show.
func (db *DB) MarkEpisodeWatchedAt(userID, showID int64, season, episode int, at time.Time) error {
	rec, err := db.findEpisode(userID, showID, season, episode)
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("episodes")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("external_id", 0)
		rec.Set("show_id", idStr(showID))
		rec.Set("season_number", season)
		rec.Set("episode_number", episode)
		rec.Set("watched", true)
		rec.Set("watched_at", watchedText(at))
		rec.Set("runtime", 0)
		return db.createEpisodeWithoutUserShowBump(rec)
	}
	rec.Set("watched_at", watchedText(at))
	rec.Set("watched", true)
	return db.app.Save(rec)
}

// FillAiredEpisodes marks a show's episodes as watched for the gaps the user is
// missing (episodes present in episode_details with no watched row). The date
// used is derived from the episodes already watched in the same season — the
// watched episode nearest by episode number — so filled gaps sit next to the
// rest of the binge. Only when a season has no watched episode at all does it
// fall back to the episode's air date (skipping unaired/undated ones). Existing
// watched episodes are never modified. Returns the number of episodes filled.
func (db *DB) FillAiredEpisodes(userID, showID int64) (int, error) {
	details, err := db.GetEpisodeDetails(showID)
	if err != nil {
		return 0, err
	}

	// Watched episodes per season: episode number -> watched time.
	type watched struct {
		episode int
		at      time.Time
	}
	seasonWatched := map[int][]watched{}
	rows, err := db.conn.Query(
		`SELECT season_number, episode_number, watched_at FROM episodes
		 WHERE user_id = ? AND show_id = ? AND watched_at != ''`, userID, showID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var sn, en int
		var wa string
		if err := rows.Scan(&sn, &en, &wa); err != nil {
			continue
		}
		if t := parseDBTime(wa); !t.IsZero() {
			seasonWatched[sn] = append(seasonWatched[sn], watched{en, t})
		}
	}
	rows.Close()

	now := time.Now()
	filled := 0
	for _, d := range details {
		if db.GetEpisodeWatchedAt(userID, showID, d.SeasonNumber, d.EpisodeNumber) != "" {
			continue // already watched — keep its real date
		}
		var at time.Time
		if ws := seasonWatched[d.SeasonNumber]; len(ws) > 0 {
			// Derive from the nearest watched episode in the season.
			best := ws[0]
			for _, w := range ws[1:] {
				if abs(w.episode-d.EpisodeNumber) < abs(best.episode-d.EpisodeNumber) {
					best = w
				}
			}
			at = best.at
		} else {
			// No episode watched in this season: fall back to air date.
			if d.AirDate == "" {
				continue
			}
			air, err := time.ParseInLocation("2006-01-02", d.AirDate, time.Local)
			if err != nil || air.After(now) {
				continue
			}
			at = time.Date(air.Year(), air.Month(), air.Day(), 12, 0, 0, 0, time.Local)
		}
		if err := db.MarkEpisodeWatchedAt(userID, showID, d.SeasonNumber, d.EpisodeNumber, at); err != nil {
			return filled, err
		}
		filled++
	}
	if filled > 0 {
		// MarkEpisodeWatchedAt doesn't touch the denormalized counter; bump it
		// by the number of newly-added watched episodes.
		if rec, err := db.findUserShow(userID, showID); err == nil {
			rec.Set("episodes_seen", rec.GetInt("episodes_seen")+filled)
			rec.Set("updated_at", watchedText(time.Now()))
			_ = db.app.Save(rec)
		}
	}
	return filled, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (db *DB) UnmarkEpisodeWatched(userID, showID int64, season, episode int) error {
	if err := db.conn.Ping(); err != nil {
		return err
	}
	recs, err := db.app.FindRecordsByFilter("episodes",
		"user_id = {:u} && show_id = {:s} && season_number = {:sn} && episode_number = {:ep}",
		"", 0, 0, dbx.Params{
			"u":  idStr(userID),
			"s":  idStr(showID),
			"sn": season,
			"ep": episode,
		})
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) MarkSeasonWatched(userID, showID int64, season, totalEpisodes int) (int, error) {
	now := watchedText(time.Now())
	marked := 0
	for ep := 1; ep <= totalEpisodes; ep++ {
		if _, err := db.findEpisode(userID, showID, season, ep); err == nil {
			continue
		} else if !isNoRows(err) {
			continue
		}
		rec, err := db.newRecord("episodes")
		if err != nil {
			continue
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("external_id", 0)
		rec.Set("show_id", idStr(showID))
		rec.Set("season_number", season)
		rec.Set("episode_number", ep)
		rec.Set("watched", true)
		rec.Set("watched_at", now)
		rec.Set("runtime", 0)
		if err := db.app.Save(rec); err != nil {
			continue
		}
		marked++
	}
	return marked, nil
}

func (db *DB) UnmarkSeasonWatched(userID, showID int64, season int) (int, error) {
	if err := db.conn.Ping(); err != nil {
		return 0, err
	}
	recs, err := db.app.FindRecordsByFilter("episodes",
		"user_id = {:u} && show_id = {:s} && season_number = {:sn}",
		"", 0, 0, dbx.Params{
			"u":  idStr(userID),
			"s":  idStr(showID),
			"sn": season,
		})
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func (db *DB) GetShowProgress(userID, showID int64) (models.ShowProgress, error) {
	var p models.ShowProgress
	var updatedAt string
	err := db.conn.QueryRow(`
		SELECT show_id, season_number, episode_number, watched_at
		FROM episodes WHERE user_id = ? AND show_id = ? AND watched = 1
		ORDER BY season_number DESC, episode_number DESC LIMIT 1`, userID, showID).
		Scan(&p.ShowID, &p.LastSeasonNumber, &p.LastEpisodeNumber, &updatedAt)
	if err == nil {
		p.ShowName = "from_episodes"
		p.UpdatedAt = parseDBTime(updatedAt)
		return p, nil
	}
	err = db.conn.QueryRow("SELECT show_id, show_name, last_season_number, last_episode_number, last_episode_id, updated_at FROM show_progress WHERE user_id = ? AND show_id = ?", userID, showID).
		Scan(&p.ShowID, &p.ShowName, &p.LastSeasonNumber, &p.LastEpisodeNumber, &p.LastEpisodeID, &updatedAt)
	p.UpdatedAt = parseDBTime(updatedAt)
	return p, err
}

// --- Movies (shared catalog + per-user watch) ---

func (db *DB) UpsertMovie(m models.Movie) (int64, error) {
	rec, err := db.app.FindFirstRecordByFilter("movies", "external_id = {:e}", dbx.Params{"e": m.ExternalID})
	if err != nil && !isNoRows(err) {
		return 0, err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("movies")
		if err != nil {
			return 0, err
		}
		rec.Set("external_id", m.ExternalID)
		rec.Set("name", m.Name)
		rec.Set("name_es", "")
		rec.Set("name_en", "")
		rec.Set("tmdb_id", m.TMDBID)
		rec.Set("poster_url", m.PosterURL)
		rec.Set("overview", m.Overview)
		rec.Set("overview_en", "")
		rec.Set("genres", m.Genres)
		rec.Set("genres_en", "")
		rec.Set("runtime", m.Runtime)
		rec.Set("release_date", m.ReleaseDate)
		rec.Set("providers", "")
	} else {
		if m.Name != "" {
			rec.Set("name", m.Name)
		}
		if m.TMDBID > rec.GetInt("tmdb_id") {
			rec.Set("tmdb_id", m.TMDBID)
		}
		if m.PosterURL != "" {
			rec.Set("poster_url", m.PosterURL)
		}
		if m.ReleaseDate != "" {
			rec.Set("release_date", m.ReleaseDate)
		}
	}
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

func (db *DB) GetMovie(id int64) (models.Movie, error) {
	var m models.Movie
	err := db.conn.QueryRow("SELECT id, external_id, name, name_es, name_en, tmdb_id, poster_url, overview, overview_en, genres, genres_en, runtime FROM movies WHERE id = ?", id).
		Scan(&m.ID, &m.ExternalID, &m.Name, &m.NameES, &m.NameEN, &m.TMDBID, &m.PosterURL, &m.Overview, &m.OverviewEN, &m.Genres, &m.GenresEN, &m.Runtime)
	return m, err
}

func (db *DB) findUserMovie(userID, movieID int64) (*core.Record, error) {
	return db.app.FindFirstRecordByFilter("user_movies",
		"user_id = {:u} && movie_id = {:m}",
		dbx.Params{"u": idStr(userID), "m": idStr(movieID)})
}

func (db *DB) IsMovieWatched(userID, movieID int64) bool {
	rec, err := db.findUserMovie(userID, movieID)
	if err != nil {
		return false
	}
	return rec.GetString("watched_at") != ""
}

// GetMovieWatchedAt returns the watched time of a movie for the user, if any.
func (db *DB) GetMovieWatchedAt(userID, movieID int64) (time.Time, bool) {
	rec, err := db.findUserMovie(userID, movieID)
	if err != nil || rec.GetString("watched_at") == "" {
		return time.Time{}, false
	}
	t := parseDBTime(rec.GetString("watched_at"))
	return t, !t.IsZero()
}

func (db *DB) MarkMovieWatched(userID, movieID int64, watchedAt time.Time) error {
	rec, err := db.findUserMovie(userID, movieID)
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("user_movies")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("movie_id", idStr(movieID))
	}
	rec.Set("watched_at", watchedText(watchedAt))
	return db.app.Save(rec)
}

// GetEpisodeWatchedAt returns the watched_at text for a specific episode (empty if not watched).
func (db *DB) GetEpisodeWatchedAt(userID, showID int64, season, episode int) string {
	var wa string
	db.conn.QueryRow(`SELECT COALESCE(watched_at,'') FROM episodes WHERE user_id = ? AND show_id = ? AND season_number = ? AND episode_number = ?`,
		userID, showID, season, episode).Scan(&wa)
	return wa
}

// UpdateEpisodeWatchedAt sets the watched date/time of an already-watched
// episode (scoped to the user). Returns the number of rows affected.
func (db *DB) UpdateEpisodeWatchedAt(userID, showID int64, season, episode int, at time.Time) (int64, error) {
	if err := db.conn.Ping(); err != nil {
		return 0, err
	}
	rec, err := db.findEpisode(userID, showID, season, episode)
	if err != nil {
		if isNoRows(err) {
			return 0, nil
		}
		return 0, err
	}
	rec.Set("watched_at", watchedText(at))
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return 1, nil
}

func (db *DB) AddMovieToLibrary(userID, movieID int64) error {
	_, err := db.findUserMovie(userID, movieID)
	if err == nil {
		return nil
	}
	if !isNoRows(err) {
		return err
	}
	rec, err := db.newRecord("user_movies")
	if err != nil {
		return err
	}
	rec.Set("user_id", idStr(userID))
	rec.Set("movie_id", idStr(movieID))
	rec.Set("watched_at", "")
	return db.app.Save(rec)
}

func (db *DB) UnmarkMovieWatched(userID, movieID int64) error {
	rec, err := db.findUserMovie(userID, movieID)
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set("watched_at", "")
	return db.app.Save(rec)
}

func (db *DB) GetUserMoviesUnwatched(userID int64) ([]models.UserMovie, error) {
	rows, err := db.conn.Query(`SELECT m.id, m.external_id, m.name, m.name_es, m.name_en, m.tmdb_id, m.poster_url, m.overview, m.overview_en, m.genres, m.genres_en, m.runtime
		FROM user_movies um JOIN movies m ON m.id = um.movie_id
		WHERE um.user_id = ? AND um.watched_at = '' ORDER BY m.name ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []models.UserMovie
	for rows.Next() {
		var um models.UserMovie
		if err := rows.Scan(&um.ID, &um.ExternalID, &um.Name, &um.NameES, &um.NameEN, &um.TMDBID, &um.PosterURL, &um.Overview, &um.OverviewEN, &um.Genres, &um.GenresEN, &um.Runtime); err != nil {
			return nil, err
		}
		movies = append(movies, um)
	}
	return movies, nil
}

func (db *DB) GetUserMoviesSorted(userID int64, sort string) ([]models.UserMovie, error) {
	var orderClause string
	switch sort {
	case "name":
		orderClause = "ORDER BY m.name ASC"
	default:
		orderClause = "ORDER BY um.watched_at DESC, m.name ASC"
	}

	rows, err := db.conn.Query(`SELECT m.id, m.external_id, m.name, m.name_es, m.name_en, m.tmdb_id, m.poster_url, m.overview, m.overview_en, m.genres, m.genres_en, m.runtime, um.watched_at
		FROM user_movies um JOIN movies m ON m.id = um.movie_id
		WHERE um.user_id = ? AND um.watched_at != '' `+orderClause, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []models.UserMovie
	for rows.Next() {
		var um models.UserMovie
		var wa string
		if err := rows.Scan(&um.ID, &um.ExternalID, &um.Name, &um.NameES, &um.NameEN, &um.TMDBID, &um.PosterURL, &um.Overview, &um.OverviewEN, &um.Genres, &um.GenresEN, &um.Runtime, &wa); err != nil {
			return nil, err
		}
		um.WatchedAt = parseDBTime(wa)
		movies = append(movies, um)
	}
	return movies, nil
}

func (db *DB) UpdateMovieTMDB(id int64, tmdbID int, posterURL, overview, genres string, runtime int) error {
	rec, err := db.app.FindRecordById("movies", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("tmdb_id", tmdbID)
	rec.Set("poster_url", posterURL)
	rec.Set("overview", overview)
	rec.Set("genres", genres)
	rec.Set("runtime", runtime)
	return db.app.Save(rec)
}

func (db *DB) UpdateMovieTMDBEN(id int64, overviewEN, genresEN string) error {
	rec, err := db.app.FindRecordById("movies", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("overview_en", overviewEN)
	rec.Set("genres_en", genresEN)
	return db.app.Save(rec)
}

func (db *DB) UpdateMovieTMDBNames(id int64, nameES, nameEN string) error {
	rec, err := db.app.FindRecordById("movies", idStr(id))
	if err != nil {
		return err
	}
	rec.Set("name_es", nameES)
	rec.Set("name_en", nameEN)
	return db.app.Save(rec)
}

func (db *DB) GetMoviesWithoutTMDB() ([]models.Movie, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, tmdb_id, poster_url, overview, genres, runtime, release_date FROM movies WHERE tmdb_id = 0 ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []models.Movie
	for rows.Next() {
		var m models.Movie
		if err := rows.Scan(&m.ID, &m.ExternalID, &m.Name, &m.TMDBID, &m.PosterURL, &m.Overview, &m.Genres, &m.Runtime, &m.ReleaseDate); err != nil {
			return nil, err
		}
		movies = append(movies, m)
	}
	return movies, nil
}

func (db *DB) AddMovieFromTMDB(tmdbID int, name, posterURL, overview, genres string, runtime int) (int64, error) {
	extID := fmt.Sprintf("tmdb-%d", tmdbID)
	rec, err := db.app.FindFirstRecordByFilter("movies", "external_id = {:e}", dbx.Params{"e": extID})
	if err != nil && !isNoRows(err) {
		return 0, err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("movies")
		if err != nil {
			return 0, err
		}
		rec.Set("external_id", extID)
		rec.Set("name", name)
		rec.Set("name_es", "")
		rec.Set("name_en", "")
		rec.Set("overview", overview)
		rec.Set("overview_en", "")
		rec.Set("genres", genres)
		rec.Set("genres_en", "")
		rec.Set("runtime", runtime)
		rec.Set("release_date", "")
		rec.Set("providers", "")
	} else {
		rec.Set("name", name)
	}
	rec.Set("tmdb_id", tmdbID)
	rec.Set("poster_url", posterURL)
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

func (db *DB) SearchMovies(query string) ([]models.Movie, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, name_es, name_en, tmdb_id, poster_url, overview, overview_en, genres, genres_en, runtime FROM movies WHERE name LIKE ? OR name_es LIKE ? OR name_en LIKE ? ORDER BY name LIMIT 20", "%"+query+"%", "%"+query+"%", "%"+query+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []models.Movie
	for rows.Next() {
		var m models.Movie
		if err := rows.Scan(&m.ID, &m.ExternalID, &m.Name, &m.NameES, &m.NameEN, &m.TMDBID, &m.PosterURL, &m.Overview, &m.OverviewEN, &m.Genres, &m.GenresEN, &m.Runtime); err != nil {
			return nil, err
		}
		movies = append(movies, m)
	}
	return movies, nil
}

// --- Lists (per-user) ---

// --- Watch Stats (per-user) ---

func (db *DB) findWatchStat(userID int64, period string) (*core.Record, error) {
	return db.app.FindFirstRecordByFilter("watch_stats",
		"user_id = {:u} && period = {:p}",
		dbx.Params{"u": idStr(userID), "p": period})
}

func (db *DB) UpsertWatchStats(userID int64, s models.WatchStats) error {
	rec, err := db.findWatchStat(userID, s.Period)
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("watch_stats")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("period", s.Period)
	}
	rec.Set("count", s.Count)
	rec.Set("runtime", s.Runtime)
	return db.app.Save(rec)
}

func (db *DB) IncrementWatchStats(userID int64, count int) {
	period := fmt.Sprintf("month-%s", time.Now().Format("2006-01"))
	rec, err := db.findWatchStat(userID, period)
	if err != nil && !isNoRows(err) {
		return
	}
	if isNoRows(err) {
		rec, err = db.newRecord("watch_stats")
		if err != nil {
			return
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("period", period)
		rec.Set("count", count)
		rec.Set("runtime", 0)
	} else {
		rec.Set("count", rec.GetInt("count")+count)
	}
	_ = db.app.Save(rec)
}

// mergeWatchStatsMax upserts a watch_stats row taking the higher count/runtime.
func (db *DB) mergeWatchStatsMax(userID int64, period string, count, runtime int) error {
	rec, err := db.findWatchStat(userID, period)
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("watch_stats")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("period", period)
		rec.Set("count", count)
		rec.Set("runtime", runtime)
		return db.app.Save(rec)
	}
	if count > rec.GetInt("count") {
		rec.Set("count", count)
	}
	if runtime > rec.GetInt("runtime") {
		rec.Set("runtime", runtime)
	}
	return db.app.Save(rec)
}

// RecalcWatchStats rebuilds watch_stats from actual episodes and movies in the DB.
// It merges with existing stats (from CSV import), using the higher count for each period.
func (db *DB) RecalcWatchStats(userID int64) error {
	// Recalc from episodes (group by month) — use higher of CSV vs DB count
	// Note: watched_at is stored in Go format "2006-01-02 15:04:05 ..." so we use substr
	type periodStat struct {
		period  string
		count   int
		runtime int
	}
	epRows, err := db.conn.Query(`
		SELECT 'month-' || substr(watched_at, 1, 7) AS period, COUNT(*), COALESCE(SUM(runtime), 0)
		FROM episodes
		WHERE user_id = ? AND watched_at != '' AND substr(watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
		GROUP BY substr(watched_at, 1, 7)`, userID)
	if err != nil {
		return err
	}
	var epStats []periodStat
	for epRows.Next() {
		var ps periodStat
		if err := epRows.Scan(&ps.period, &ps.count, &ps.runtime); err == nil {
			epStats = append(epStats, ps)
		}
	}
	epRows.Close()
	for _, ps := range epStats {
		if err := db.mergeWatchStatsMax(userID, ps.period, ps.count, ps.runtime); err != nil {
			return err
		}
	}

	// Add movies (always additive on top of episode counts)
	// Read all rows first to avoid holding connection during Exec (MaxOpenConns=1)
	rows, err := db.conn.Query(`
		SELECT 'month-' || substr(um.watched_at, 1, 7) AS period, COUNT(*) AS cnt, COALESCE(SUM(m.runtime), 0) AS rt
		FROM user_movies um
		JOIN movies m ON m.id = um.movie_id
		WHERE um.user_id = ? AND um.watched_at != '' AND substr(um.watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
		GROUP BY substr(um.watched_at, 1, 7)`,
		userID)
	if err != nil {
		return err
	}
	var movieStats []periodStat
	for rows.Next() {
		var ms periodStat
		if err := rows.Scan(&ms.period, &ms.count, &ms.runtime); err != nil {
			continue
		}
		movieStats = append(movieStats, ms)
	}
	rows.Close()

	for _, ms := range movieStats {
		rec, err := db.findWatchStat(userID, ms.period)
		if err != nil && !isNoRows(err) {
			return err
		}
		if isNoRows(err) {
			rec, err = db.newRecord("watch_stats")
			if err != nil {
				return err
			}
			rec.Set("user_id", idStr(userID))
			rec.Set("period", ms.period)
			rec.Set("count", ms.count)
			rec.Set("runtime", ms.runtime)
		} else {
			rec.Set("count", rec.GetInt("count")+ms.count)
			rec.Set("runtime", rec.GetInt("runtime")+ms.runtime)
		}
		if err := db.app.Save(rec); err != nil {
			return err
		}
	}

	return nil
}

func isMonthPeriod(period string) bool {
	if !strings.HasPrefix(period, "month-") || len(period) < 11 {
		return false
	}
	for i := 6; i < 10; i++ {
		if period[i] < '0' || period[i] > '9' {
			return false
		}
	}
	return period[10] == '-'
}

// SyncWatchStatsFromDB updates watch_stats to include per-month totals derived
// from the actual episodes and movies in the DB, merging with MAX so existing
// values (e.g. TVTime CSV aggregates) are never reduced and repeated calls do
// not double-count. Unlike RecalcWatchStats this is idempotent, so it can be
// called after incremental operations such as the Netflix history import.
func (db *DB) SyncWatchStatsFromDB(userID int64) error {
	// Remove stale/malformed month periods (e.g. "month-" produced by older
	// imports from empty watched_at values) so they don't show as a NaN year.
	statRecs, err := db.app.FindRecordsByFilter("watch_stats",
		"user_id = {:u}", "", 0, 0, dbx.Params{"u": idStr(userID)})
	if err != nil {
		return err
	}
	for _, rec := range statRecs {
		period := rec.GetString("period")
		if strings.HasPrefix(period, "month-") && !isMonthPeriod(period) {
			if err := db.app.Delete(rec); err != nil {
				return err
			}
		}
	}

	type stat struct {
		period  string
		count   int
		runtime int
	}
	rows, err := db.conn.Query(`
		SELECT period, SUM(c) AS cnt, SUM(rt) AS rt FROM (
			SELECT 'month-' || substr(watched_at, 1, 7) AS period, COUNT(*) AS c, COALESCE(SUM(runtime), 0) AS rt
			FROM episodes
			WHERE user_id = ? AND watched_at != '' AND substr(watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
			GROUP BY substr(watched_at, 1, 7)
			UNION ALL
			SELECT 'month-' || substr(um.watched_at, 1, 7) AS period, COUNT(*) AS c, COALESCE(SUM(m.runtime), 0) AS rt
			FROM user_movies um JOIN movies m ON m.id = um.movie_id
			WHERE um.user_id = ? AND um.watched_at != '' AND substr(um.watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
			GROUP BY substr(um.watched_at, 1, 7)
		) GROUP BY period`, userID, userID)
	if err != nil {
		return err
	}
	var stats []stat
	for rows.Next() {
		var s stat
		if err := rows.Scan(&s.period, &s.count, &s.runtime); err != nil {
			continue
		}
		stats = append(stats, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, s := range stats {
		if err := db.mergeWatchStatsMax(userID, s.period, s.count, s.runtime); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) GetUserWatchStats(userID int64) ([]models.WatchStats, error) {
	rows, err := db.conn.Query("SELECT id, user_id, period, count, runtime FROM watch_stats WHERE user_id = ? ORDER BY period", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stats []models.WatchStats
	for rows.Next() {
		var s models.WatchStats
		if err := rows.Scan(&s.ID, &s.UserID, &s.Period, &s.Count, &s.Runtime); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, nil
}

// --- Show Progress (per-user) ---

func (db *DB) UpsertShowProgress(userID int64, p models.ShowProgress) error {
	rec, err := db.app.FindFirstRecordByFilter("show_progress",
		"user_id = {:u} && show_id = {:s}",
		dbx.Params{"u": idStr(userID), "s": idStr(p.ShowID)})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("show_progress")
		if err != nil {
			return err
		}
		rec.Set("user_id", idStr(userID))
		rec.Set("show_id", idStr(p.ShowID))
		rec.Set("show_name", p.ShowName)
	}
	rec.Set("last_season_number", p.LastSeasonNumber)
	rec.Set("last_episode_number", p.LastEpisodeNumber)
	rec.Set("last_episode_id", p.LastEpisodeID)
	rec.Set("updated_at", watchedText(p.UpdatedAt))
	return db.app.Save(rec)
}

// --- Dashboard Stats (per-user) ---

type DashboardStats struct {
	TotalShows    int `json:"total_shows"`
	FollowedShows int `json:"followed_shows"`
	TotalEpisodes int `json:"total_episodes"`
	TotalMovies   int `json:"total_movies"`
	TotalRuntime  int `json:"total_runtime"`
}

func (db *DB) GetDashboardStats(userID int64) (DashboardStats, error) {
	var s DashboardStats
	db.conn.QueryRow("SELECT COUNT(*) FROM user_shows WHERE user_id = ?", userID).Scan(&s.TotalShows)
	db.conn.QueryRow("SELECT COUNT(*) FROM user_shows WHERE user_id = ? AND is_followed = 1", userID).Scan(&s.FollowedShows)
	db.conn.QueryRow("SELECT COUNT(*) FROM episodes WHERE user_id = ?", userID).Scan(&s.TotalEpisodes)
	db.conn.QueryRow("SELECT COUNT(*) FROM user_movies WHERE user_id = ?", userID).Scan(&s.TotalMovies)
	db.conn.QueryRow("SELECT COALESCE(SUM(runtime), 0) FROM watch_stats WHERE user_id = ?", userID).Scan(&s.TotalRuntime)
	return s, nil
}

// --- Upcoming Cache (shared between users) ---

type CachedUpcoming struct {
	ShowID        int64  `json:"show_id"`
	ShowName      string `json:"show_name"`
	PosterURL     string `json:"poster_url"`
	EpisodeName   string `json:"episode_name"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	AirDate       string `json:"air_date"`
	Overview      string `json:"overview"`
}

func (db *DB) UpsertUpcomingCache(showID int64, showName, posterURL, episodeName string, season, episode int, airDate, overview string) error {
	rec, err := db.app.FindFirstRecordByFilter("upcoming_cache",
		"show_id = {:s}", dbx.Params{"s": idStr(showID)})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("upcoming_cache")
		if err != nil {
			return err
		}
		rec.Set("show_id", idStr(showID))
	}
	rec.Set("show_name", showName)
	rec.Set("poster_url", posterURL)
	rec.Set("episode_name", episodeName)
	rec.Set("season_number", season)
	rec.Set("episode_number", episode)
	rec.Set("air_date", airDate)
	rec.Set("overview", overview)
	rec.Set("fetched_at", watchedText(time.Now()))
	return db.app.Save(rec)
}

func (db *DB) DeleteUpcomingCache(showID int64) error {
	recs, err := db.app.FindRecordsByFilter("upcoming_cache",
		"show_id = {:s}", "", 0, 0, dbx.Params{"s": idStr(showID)})
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) GetUpcomingCacheForUser(userID int64) ([]CachedUpcoming, error) {
	rows, err := db.conn.Query(`
		SELECT uc.show_id, uc.show_name, uc.poster_url, uc.episode_name, uc.season_number, uc.episode_number, uc.air_date, uc.overview
		FROM upcoming_cache uc
		JOIN user_shows us ON us.show_id = uc.show_id AND us.user_id = ? AND us.is_followed = 1
		WHERE uc.air_date != ''
		ORDER BY uc.air_date ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []CachedUpcoming
	for rows.Next() {
		var c CachedUpcoming
		if err := rows.Scan(&c.ShowID, &c.ShowName, &c.PosterURL, &c.EpisodeName, &c.SeasonNumber, &c.EpisodeNumber, &c.AirDate, &c.Overview); err != nil {
			return nil, err
		}
		results = append(results, c)
	}
	return results, nil
}

func (db *DB) GetAllShowsWithTMDB() ([]models.Show, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, tmdb_id, poster_url, backdrop_url, overview, genres, status, total_seasons FROM shows WHERE tmdb_id > 0 ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shows []models.Show
	for rows.Next() {
		var s models.Show
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.Name, &s.TMDBID, &s.PosterURL, &s.BackdropURL, &s.Overview, &s.Genres, &s.Status, &s.TotalSeasons); err != nil {
			return nil, err
		}
		shows = append(shows, s)
	}
	return shows, nil
}

func (db *DB) GetAllMoviesWithTMDB() ([]models.Movie, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, tmdb_id, poster_url, overview, genres, runtime, release_date FROM movies WHERE tmdb_id > 0 ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []models.Movie
	for rows.Next() {
		var m models.Movie
		if err := rows.Scan(&m.ID, &m.ExternalID, &m.Name, &m.TMDBID, &m.PosterURL, &m.Overview, &m.Genres, &m.Runtime, &m.ReleaseDate); err != nil {
			return nil, err
		}
		movies = append(movies, m)
	}
	return movies, nil
}

// --- Season Episodes Cache ---

func (db *DB) UpsertSeasonEpisodes(showID int64, seasonNumber, episodeCount int) error {
	rec, err := db.app.FindFirstRecordByFilter("season_episodes",
		"show_id = {:s} && season_number = {:n}",
		dbx.Params{"s": idStr(showID), "n": seasonNumber})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("season_episodes")
		if err != nil {
			return err
		}
		rec.Set("show_id", idStr(showID))
		rec.Set("season_number", seasonNumber)
	}
	rec.Set("episode_count", episodeCount)
	return db.app.Save(rec)
}

// ClearSeasonEpisodes removes all cached season episode counts for a show. Used
// before re-populating on refresh so seasons that no longer exist (e.g. leftover
// from a previous wrong TMDB match) are dropped.
func (db *DB) ClearSeasonEpisodes(showID int64) error {
	recs, err := db.app.FindRecordsByFilter("season_episodes",
		"show_id = {:s}", "", 0, 0, dbx.Params{"s": idStr(showID)})
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return err
		}
	}
	return nil
}

// ClearEpisodeDetails removes all cached episode details for a show (same reason).
func (db *DB) ClearEpisodeDetails(showID int64) error {
	recs, err := db.app.FindRecordsByFilter("episode_details",
		"show_id = {:s}", "", 0, 0, dbx.Params{"s": idStr(showID)})
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) GetSeasonEpisodes(showID int64) (map[int]int, error) {
	rows, err := db.conn.Query("SELECT season_number, episode_count FROM season_episodes WHERE show_id = ? ORDER BY season_number", showID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int]int)
	for rows.Next() {
		var season, count int
		if err := rows.Scan(&season, &count); err != nil {
			return nil, err
		}
		result[season] = count
	}
	return result, nil
}

func (db *DB) GetActiveShowsWithTMDB() ([]models.Show, error) {
	rows, err := db.conn.Query("SELECT id, external_id, name, tmdb_id, poster_url, backdrop_url, overview, genres, status, total_seasons FROM shows WHERE tmdb_id > 0 AND status != 'Ended' AND status != 'Canceled' ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shows []models.Show
	for rows.Next() {
		var s models.Show
		if err := rows.Scan(&s.ID, &s.ExternalID, &s.Name, &s.TMDBID, &s.PosterURL, &s.BackdropURL, &s.Overview, &s.Genres, &s.Status, &s.TotalSeasons); err != nil {
			return nil, err
		}
		shows = append(shows, s)
	}
	return shows, nil
}

// MovieStats holds aggregate movie statistics for a user.
type MovieStats struct {
	TotalMovies  int
	TotalRuntime int
}

func (db *DB) GetMovieStats(userID int64) (MovieStats, error) {
	var s MovieStats
	db.conn.QueryRow(`SELECT COUNT(*), COALESCE(SUM(m.runtime), 0) FROM user_movies um JOIN movies m ON m.id = um.movie_id WHERE um.user_id = ? AND um.watched_at != ''`, userID).Scan(&s.TotalMovies, &s.TotalRuntime)
	return s, nil
}

// --- Auth tokens (PocketBase auth collection) ---

func (db *DB) CreateAuthToken(userID int64) (string, error) {
	rec, err := db.app.FindRecordById("users", strconv.FormatInt(int64(userID), 10))
	if err != nil {
		return "", err
	}
	return rec.NewAuthToken()
}

func (db *DB) ValidateAuthToken(token string) (int64, bool) {
	rec, err := db.app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	if err != nil || rec == nil || rec.Collection().Name != "users" {
		return 0, false
	}
	id, err := strconv.ParseInt(rec.Id, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	if db.IsUserBlocked(id) {
		return 0, false
	}
	return id, true
}

func (db *DB) DeleteAuthToken(token string) error {
	// PocketBase auth tokens are stateless JWTs; logout clears the cookie.
	return nil
}

// --- Users: Email & Password ---

func (db *DB) GetUserByEmail(email string) (models.User, error) {
	var u models.User
	var created string
	err := db.conn.QueryRow("SELECT id, username, email, password AS password_hash, created FROM users WHERE email = ?", email).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &created)
	u.CreatedAt = parseDBTime(created)
	return u, err
}

func (db *DB) UpdateUserEmail(userID int64, email string) error {
	rec, err := db.app.FindRecordById("users", idStr(userID))
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	oldTokenKey := rec.TokenKey()
	rec.Set("email", email)
	if err := db.app.SaveNoValidate(rec); err != nil {
		return err
	}
	// Preserve the existing auth token key so already-issued sessions stay valid.
	rec.Set("tokenKey", oldTokenKey)
	return db.app.SaveNoValidate(rec)
}

func (db *DB) UpdateUserPassword(userID int64, passwordHash string) error {
	rec, err := db.app.FindRecordById("users", strconv.FormatInt(userID, 10))
	if err != nil {
		return err
	}
	setRecordPassword(rec, passwordHash)
	return db.app.SaveNoValidate(rec)
}

// --- Magic Links ---

func (db *DB) CreateMagicLink(token string, userID int64, purpose string, expiresAt time.Time) error {
	rec, err := db.newRecord("magic_links")
	if err != nil {
		return err
	}
	rec.Set("token", token)
	rec.Set("user_id", idStr(userID))
	rec.Set("purpose", purpose)
	rec.Set("expires_at", watchedText(expiresAt))
	return db.app.Save(rec)
}

func (db *DB) GetMagicLink(token string) (int64, string, bool) {
	rec, err := db.app.FindFirstRecordByFilter("magic_links",
		"token = {:t} && expires_at > {:now}",
		dbx.Params{"t": token, "now": watchedText(time.Now())})
	if err != nil {
		return 0, "", false
	}
	userID, err := strconv.ParseInt(rec.GetString("user_id"), 10, 64)
	if err != nil {
		return 0, "", false
	}
	return userID, rec.GetString("purpose"), true
}

func (db *DB) DeleteMagicLink(token string) error {
	rec, err := db.app.FindFirstRecordByFilter("magic_links", "token = {:t}", dbx.Params{"t": token})
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	return db.app.Delete(rec)
}

func (db *DB) CleanExpiredMagicLinks() error {
	recs, err := db.app.FindRecordsByFilter("magic_links",
		"expires_at <= {:now}", "", 0, 0,
		dbx.Params{"now": watchedText(time.Now())})
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if err := db.app.Delete(rec); err != nil {
			return err
		}
	}
	return nil
}

// --- Invitations ---

// Invitation represents a pending or accepted user invitation.
type Invitation struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Token     string    `json:"token"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Accepted  bool      `json:"accepted"`
}

func (db *DB) CreateInvitation(email, token string, expiresAt time.Time) (int64, error) {
	rec, err := db.newRecord("invitations")
	if err != nil {
		return 0, err
	}
	rec.Set("email", email)
	rec.Set("token", token)
	rec.Set("created_at", watchedText(time.Now()))
	rec.Set("expires_at", watchedText(expiresAt))
	rec.Set("accepted_at", "")
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

// GetInvitation returns the email for a valid (not accepted, not expired) invitation token.
func (db *DB) GetInvitation(token string) (string, bool) {
	rec, err := db.app.FindFirstRecordByFilter("invitations",
		"token = {:t} && accepted_at = '' && expires_at > {:now}",
		dbx.Params{"t": token, "now": watchedText(time.Now())})
	if err != nil {
		return "", false
	}
	return rec.GetString("email"), true
}

// AcceptInvitation marks an invitation as accepted so its token can no longer be used.
func (db *DB) AcceptInvitation(token string) error {
	rec, err := db.app.FindFirstRecordByFilter("invitations", "token = {:t}", dbx.Params{"t": token})
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	rec.Set("accepted_at", watchedText(time.Now()))
	return db.app.Save(rec)
}

// ListPendingInvitations returns invitations that are neither accepted nor expired.
func (db *DB) ListPendingInvitations() ([]Invitation, error) {
	if err := db.conn.Ping(); err != nil {
		return nil, err
	}
	recs, err := db.app.FindRecordsByFilter("invitations",
		"accepted_at = '' && expires_at > {:now}", "-created_at", 0, 0,
		dbx.Params{"now": watchedText(time.Now())})
	if err != nil {
		return nil, err
	}
	var invs []Invitation
	for _, rec := range recs {
		id, err := parseRecordID(rec)
		if err != nil {
			return nil, err
		}
		invs = append(invs, Invitation{
			ID:        id,
			Email:     rec.GetString("email"),
			Token:     rec.GetString("token"),
			CreatedAt: parseDBTime(rec.GetString("created_at")),
			ExpiresAt: parseDBTime(rec.GetString("expires_at")),
		})
	}
	return invs, nil
}

// RevokeInvitation deletes an invitation by id.
func (db *DB) RevokeInvitation(id int64) error {
	rec, err := db.app.FindRecordById("invitations", idStr(id))
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	return db.app.Delete(rec)
}

// HasPendingInvitationForEmail reports whether there's an active invitation for the email.
func (db *DB) HasPendingInvitationForEmail(email string) bool {
	_, err := db.app.FindFirstRecordByFilter("invitations",
		"email = {:e} && accepted_at = '' && expires_at > {:now}",
		dbx.Params{"e": email, "now": watchedText(time.Now())})
	return err == nil
}

// --- Episode Details ---

// EpisodeDetail holds metadata for a single episode from TMDB.
type EpisodeDetail struct {
	ShowID        int64
	SeasonNumber  int
	EpisodeNumber int
	Name          string
	NameEN        string
	Overview      string
	OverviewEN    string
	AirDate       string
	Runtime       int
	StillURL      string
}

func (db *DB) UpsertEpisodeDetail(d EpisodeDetail) error {
	rec, err := db.app.FindFirstRecordByFilter("episode_details",
		"show_id = {:s} && season_number = {:sn} && episode_number = {:ep}",
		dbx.Params{"s": idStr(d.ShowID), "sn": d.SeasonNumber, "ep": d.EpisodeNumber})
	if err != nil && !isNoRows(err) {
		return err
	}
	if isNoRows(err) {
		rec, err = db.newRecord("episode_details")
		if err != nil {
			return err
		}
		rec.Set("show_id", idStr(d.ShowID))
		rec.Set("season_number", d.SeasonNumber)
		rec.Set("episode_number", d.EpisodeNumber)
	}
	rec.Set("name", d.Name)
	rec.Set("name_en", d.NameEN)
	rec.Set("overview", d.Overview)
	rec.Set("overview_en", d.OverviewEN)
	rec.Set("air_date", d.AirDate)
	rec.Set("runtime", d.Runtime)
	rec.Set("still_url", d.StillURL)
	return db.app.Save(rec)
}

func (db *DB) GetEpisodeDetails(showID int64) ([]EpisodeDetail, error) {
	rows, err := db.conn.Query(`SELECT show_id, season_number, episode_number, name, name_en, overview, overview_en, air_date, runtime, still_url
		FROM episode_details WHERE show_id = ? ORDER BY season_number, episode_number`, showID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var details []EpisodeDetail
	for rows.Next() {
		var d EpisodeDetail
		if err := rows.Scan(&d.ShowID, &d.SeasonNumber, &d.EpisodeNumber, &d.Name, &d.NameEN, &d.Overview, &d.OverviewEN, &d.AirDate, &d.Runtime, &d.StillURL); err != nil {
			return nil, err
		}
		details = append(details, d)
	}
	return details, nil
}

// ContinueWatchingItem represents the next unwatched episode for a show.
type ContinueWatchingItem struct {
	ShowID        int64  `json:"show_id"`
	ShowName      string `json:"show_name"`
	ShowNameES    string `json:"show_name_es"`
	ShowNameEN    string `json:"show_name_en"`
	PosterURL     string `json:"poster_url"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	EpName        string `json:"ep_name"`
	EpNameEN      string `json:"ep_name_en"`
	EpOverview    string `json:"ep_overview"`
	EpOverviewEN  string `json:"ep_overview_en"`
	StillURL      string `json:"still_url"`
	DaysSinceLast int    `json:"days_since_last"`
}

// GetContinueWatching returns the next unwatched episode for shows the user is mid-season on.
// It excludes shows where the next episode is in a new (unwatched) season — those go to GetNewSeasons.
func (db *DB) GetContinueWatching(userID int64, limit int, offset ...int) ([]ContinueWatchingItem, error) {
	off := 0
	if len(offset) > 0 {
		off = offset[0]
	}
	all, err := db.getContinueWatchingCandidates(userID)
	if err != nil {
		return nil, err
	}

	var items []ContinueWatchingItem
	skipped := 0
	for _, item := range all {
		if len(items) >= limit {
			break
		}
		if item.isNewSeason {
			continue
		}
		if skipped < off {
			skipped++
			continue
		}
		items = append(items, item.ContinueWatchingItem)
	}
	return items, nil
}

// GetNewSeasons returns shows where the user completed previous seasons and a new season is now available.
func (db *DB) GetNewSeasons(userID int64) ([]ContinueWatchingItem, error) {
	all, err := db.getContinueWatchingCandidates(userID)
	if err != nil {
		return nil, err
	}

	var items []ContinueWatchingItem
	for _, item := range all {
		if item.isNewSeason {
			items = append(items, item.ContinueWatchingItem)
		}
	}
	return items, nil
}

type candidateItem struct {
	ContinueWatchingItem
	isNewSeason bool
}

func (db *DB) getContinueWatchingCandidates(userID int64) ([]candidateItem, error) {
	rows, err := db.conn.Query(`
		SELECT us.show_id, s.name, s.name_es, s.name_en, s.poster_url,
			COALESCE((SELECT MAX(e.watched_at) FROM episodes e WHERE e.user_id = us.user_id AND e.show_id = us.show_id), us.followed_at) as last_activity
		FROM user_shows us
		JOIN shows s ON s.id = us.show_id
		WHERE us.user_id = ? AND us.is_followed = 1 AND us.is_archived = 0
			AND (us.snoozed_until = '' OR us.snoozed_until < ?)
		ORDER BY last_activity DESC`, userID, watchedText(time.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type candidateShow struct {
		id           int64
		name         string
		nameES       string
		nameEN       string
		poster       string
		lastActivity string
	}
	var candidates []candidateShow
	for rows.Next() {
		var c candidateShow
		if err := rows.Scan(&c.id, &c.name, &c.nameES, &c.nameEN, &c.poster, &c.lastActivity); err != nil {
			return nil, err
		}
		candidates = append(candidates, c)
	}

	var items []candidateItem
	for _, c := range candidates {
		// Get all season/episode counts for this show
		seasons, _ := db.GetSeasonEpisodes(c.id)
		if len(seasons) == 0 {
			continue
		}

		// Get watched episodes for this user/show
		watchedSet := make(map[string]bool)
		maxWatchedSeason := 0
		wRows, err := db.conn.Query("SELECT season_number, episode_number FROM episodes WHERE user_id = ? AND show_id = ?", userID, c.id)
		if err != nil {
			continue
		}
		for wRows.Next() {
			var sn, en int
			wRows.Scan(&sn, &en)
			watchedSet[fmt.Sprintf("%d-%d", sn, en)] = true
			if sn > maxWatchedSeason {
				maxWatchedSeason = sn
			}
		}
		wRows.Close()

		// Find first unwatched episode
		var foundSeason, foundEpisode int
		found := false
		sortedSeasons := make([]int, 0, len(seasons))
		for sn := range seasons {
			sortedSeasons = append(sortedSeasons, sn)
		}
		sortInts(sortedSeasons)
		for _, sn := range sortedSeasons {
			count := seasons[sn]
			for ep := 1; ep <= count; ep++ {
				if !watchedSet[fmt.Sprintf("%d-%d", sn, ep)] {
					foundSeason = sn
					foundEpisode = ep
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			continue // fully watched
		}

		// Get episode details
		var item candidateItem
		item.ShowID = c.id
		item.ShowName = c.name
		item.ShowNameES = c.nameES
		item.ShowNameEN = c.nameEN
		item.PosterURL = c.poster
		item.SeasonNumber = foundSeason
		item.EpisodeNumber = foundEpisode

		var airDate string
		err = db.conn.QueryRow(`SELECT name, name_en, overview, overview_en, still_url, air_date
			FROM episode_details WHERE show_id = ? AND season_number = ? AND episode_number = ?`,
			c.id, foundSeason, foundEpisode).Scan(&item.EpName, &item.EpNameEN, &item.EpOverview, &item.EpOverviewEN, &item.StillURL, &airDate)
		if err != nil {
			item.EpName = fmt.Sprintf("S%02dE%02d", foundSeason, foundEpisode)
		} else if airDate == "" || airDate > time.Now().Format("2006-01-02") {
			// Episode not yet aired — skip
			continue
		}

		// Calculate days since last activity
		if t := parseDBTime(c.lastActivity); !t.IsZero() {
			item.DaysSinceLast = int(time.Since(t).Hours() / 24)
		}

		// Determine if this is a new season: first unwatched is in a season beyond what user has watched
		item.isNewSeason = foundSeason > maxWatchedSeason && maxWatchedSeason > 0

		items = append(items, item)
	}

	return items, nil
}

// sortInts sorts a slice of ints in ascending order.
func sortInts(s []int) {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

// --- API Keys ---

// APIKey represents a user's API key metadata.
type APIKey struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Scopes     string    `json:"scopes"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

// CreateAPIKey stores only the SHA-256 hash of the raw key. The raw key is
// shown to the user once at creation time and never persisted.
func (db *DB) CreateAPIKey(userID int64, rawKey, name, scopes string) (int64, error) {
	rec, err := db.newRecord("api_keys")
	if err != nil {
		return 0, err
	}
	rec.Set("user_id", idStr(userID))
	rec.Set("key_hash", HashAPIKey(rawKey))
	rec.Set("name", name)
	rec.Set("scopes", scopes)
	rec.Set("created_at", watchedText(time.Now()))
	rec.Set("last_used_at", "")
	if err := db.app.Save(rec); err != nil {
		return 0, err
	}
	return parseRecordID(rec)
}

// ValidateAPIKey looks up a key by the hash of the presented raw key.
func (db *DB) ValidateAPIKey(rawKey string) (int64, string, bool) {
	keyHash := HashAPIKey(rawKey)
	rec, err := db.app.FindFirstRecordByFilter("api_keys", "key_hash = {:h}", dbx.Params{"h": keyHash})
	if err != nil {
		return 0, "", false
	}
	userID, err := strconv.ParseInt(rec.GetString("user_id"), 10, 64)
	if err != nil {
		return 0, "", false
	}
	// Update last_used_at
	rec.Set("last_used_at", watchedText(time.Now()))
	_ = db.app.Save(rec)
	return userID, rec.GetString("scopes"), true
}

func (db *DB) GetUserAPIKeys(userID int64) ([]APIKey, error) {
	if err := db.conn.Ping(); err != nil {
		return nil, err
	}
	recs, err := db.app.FindRecordsByFilter("api_keys",
		"user_id = {:u}", "-created_at", 0, 0, dbx.Params{"u": idStr(userID)})
	if err != nil {
		return nil, err
	}
	var keys []APIKey
	for _, rec := range recs {
		id, err := parseRecordID(rec)
		if err != nil {
			return nil, err
		}
		keys = append(keys, APIKey{
			ID:         id,
			Name:       rec.GetString("name"),
			Scopes:     rec.GetString("scopes"),
			CreatedAt:  parseDBTime(rec.GetString("created_at")),
			LastUsedAt: parseDBTime(rec.GetString("last_used_at")),
		})
	}
	return keys, nil
}

func (db *DB) DeleteAPIKey(userID, keyID int64) error {
	rec, err := db.app.FindRecordById("api_keys", idStr(keyID))
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	if rec.GetString("user_id") != idStr(userID) {
		return nil
	}
	return db.app.Delete(rec)
}

// --- Calendar ---

// CalendarItem is a watched episode or movie for the calendar view.
type CalendarItem struct {
	Type          string `json:"type"` // "episode" or "movie"
	ID            int64  `json:"id"`   // show id or movie id
	ShowName      string `json:"show_name"`
	ShowNameES    string `json:"show_name_es"`
	ShowNameEN    string `json:"show_name_en"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	EpName        string `json:"ep_name"`
	EpNameEN      string `json:"ep_name_en"`
	Date          string `json:"date"` // YYYY-MM-DD
	DT            string `json:"dt"`   // YYYY-MM-DDTHH:MM (for datetime-local)
}

// GetWatchedItemsInRange returns watched episodes and movies whose date falls in
// [start, end] (inclusive, YYYY-MM-DD), for the calendar view.
func (db *DB) GetWatchedItemsInRange(userID int64, start, end string) ([]CalendarItem, error) {
	query := `
		SELECT type, id, show_name, show_name_es, show_name_en, season_number, episode_number, ep_name, ep_name_en, date, dt FROM (
			SELECT 'episode' as type, e.show_id as id, s.name as show_name, s.name_es as show_name_es, s.name_en as show_name_en,
				e.season_number, e.episode_number,
				COALESCE((SELECT ed.name FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name,
				COALESCE((SELECT ed.name_en FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name_en,
				substr(e.watched_at, 1, 10) as date,
				replace(substr(e.watched_at, 1, 16), ' ', 'T') as dt
			FROM episodes e JOIN shows s ON s.id = e.show_id
			WHERE e.user_id = ? AND e.watched_at != ''
			UNION ALL
			SELECT 'movie' as type, m.id as id, m.name as show_name, m.name_es as show_name_es, m.name_en as show_name_en,
				0, 0, '' as ep_name, '' as ep_name_en,
				substr(um.watched_at, 1, 10) as date,
				replace(substr(um.watched_at, 1, 16), ' ', 'T') as dt
			FROM user_movies um JOIN movies m ON m.id = um.movie_id
			WHERE um.user_id = ? AND um.watched_at != ''
		) items
		WHERE date >= ? AND date <= ?
		ORDER BY dt ASC, show_name ASC`
	rows, err := db.conn.Query(query, userID, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []CalendarItem
	for rows.Next() {
		var it CalendarItem
		if err := rows.Scan(&it.Type, &it.ID, &it.ShowName, &it.ShowNameES, &it.ShowNameEN, &it.SeasonNumber, &it.EpisodeNumber, &it.EpName, &it.EpNameEN, &it.Date, &it.DT); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, nil
}

// --- Timeline ---
// TimelineItem represents a watched episode or movie in the timeline.
type TimelineItem struct {
	Type          string `json:"type"` // "episode" or "movie"
	ShowID        int64  `json:"show_id"`
	ShowName      string `json:"show_name"`
	ShowNameES    string `json:"show_name_es"`
	ShowNameEN    string `json:"show_name_en"`
	PosterURL     string `json:"poster_url"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	EpName        string `json:"ep_name"`
	EpNameEN      string `json:"ep_name_en"`
	MovieName     string `json:"movie_name"`
	WatchedAt     string `json:"watched_at"`
	Date          string `json:"date"` // YYYY-MM-DD
}

// GetTimelineItems returns watched items (episodes + movies) ordered by date, paginated.
func (db *DB) GetTimelineItems(userID int64, before string, limit int) ([]TimelineItem, error) {
	var beforeClause string
	var args []any
	args = append(args, userID, userID)
	if before != "" {
		beforeClause = "HAVING date < ?"
		args = append(args, before)
	}

	query := `
		SELECT type, show_id, show_name, show_name_es, show_name_en, poster_url, season_number, episode_number, ep_name, ep_name_en, date FROM (
			SELECT 'episode' as type, e.show_id, s.name as show_name, s.name_es as show_name_es, s.name_en as show_name_en, s.poster_url,
				e.season_number, e.episode_number,
				COALESCE((SELECT ed.name FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name,
				COALESCE((SELECT ed.name_en FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name_en,
				substr(e.watched_at, 1, 10) as date
			FROM episodes e JOIN shows s ON s.id = e.show_id
			WHERE e.user_id = ? AND e.watched_at != ''
			UNION ALL
			SELECT 'movie' as type, m.id as show_id, m.name as show_name, m.name_es as show_name_es, m.name_en as show_name_en, m.poster_url,
				0 as season_number, 0 as episode_number, '' as ep_name, '' as ep_name_en,
				substr(um.watched_at, 1, 10) as date
			FROM user_movies um JOIN movies m ON m.id = um.movie_id
			WHERE um.user_id = ? AND um.watched_at != ''
		) items
		GROUP BY type, show_id, season_number, episode_number
		` + beforeClause + `
		ORDER BY date DESC, show_name ASC
		LIMIT ?`
	args = append(args, limit)

	rows, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []TimelineItem
	for rows.Next() {
		var item TimelineItem
		if err := rows.Scan(&item.Type, &item.ShowID, &item.ShowName, &item.ShowNameES, &item.ShowNameEN, &item.PosterURL, &item.SeasonNumber, &item.EpisodeNumber, &item.EpName, &item.EpNameEN, &item.Date); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// TimelinePeriod represents a collapsed time period with item count.
type TimelinePeriod struct {
	Type  string // "week", "month", "year"
	Label string
	From  string // YYYY-MM-DD
	To    string // YYYY-MM-DD
	Count int
}

// GetTimelinePeriods returns grouped periods (weeks, months, years) for items older than a cutoff date.
func (db *DB) GetTimelinePeriods(userID int64, olderThan string) ([]TimelinePeriod, error) {
	// Get all dates with activity older than cutoff
	rows, err := db.conn.Query(`
		SELECT date, cnt FROM (
			SELECT substr(watched_at, 1, 10) as date, COUNT(*) as cnt
			FROM episodes WHERE user_id = ? AND watched_at != '' AND substr(watched_at, 1, 10) < ?
			GROUP BY date
			UNION ALL
			SELECT substr(watched_at, 1, 10) as date, COUNT(*) as cnt
			FROM user_movies WHERE user_id = ? AND watched_at != '' AND substr(watched_at, 1, 10) < ?
			GROUP BY date
		) ORDER BY date DESC`, userID, olderThan, userID, olderThan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type dayCount struct {
		date  string
		count int
	}
	var days []dayCount
	for rows.Next() {
		var d dayCount
		rows.Scan(&d.date, &d.count)
		days = append(days, d)
	}

	if len(days) == 0 {
		return nil, nil
	}

	// Group into weeks (for first ~8 weeks), then months, then years
	var periods []TimelinePeriod
	weekCount := 0
	monthCount := 0
	currentWeek := ""
	currentMonth := ""
	currentYear := ""

	for _, d := range days {
		year := d.date[:4]
		month := d.date[:7]
		// Simple week grouping: by ISO week approximation (group by 7-day blocks)
		// For simplicity, group by month when > 8 weeks old

		if weekCount < 8 {
			// Group by week (use the Monday of the week)
			week := getWeekLabel(d.date)
			if week != currentWeek {
				if currentWeek != "" {
					weekCount++
				}
				currentWeek = week
				if weekCount < 8 {
					periods = append(periods, TimelinePeriod{
						Type:  "week",
						Label: week,
						From:  d.date,
						To:    d.date,
						Count: d.count,
					})
				} else {
					// Switch to months
					currentMonth = month
					periods = append(periods, TimelinePeriod{
						Type:  "month",
						Label: month,
						From:  d.date,
						To:    d.date,
						Count: d.count,
					})
				}
			} else {
				// Add to current week
				last := &periods[len(periods)-1]
				last.Count += d.count
				last.From = d.date
			}
		} else if monthCount < 12 {
			// Group by month
			if month != currentMonth {
				currentMonth = month
				monthCount++
				periods = append(periods, TimelinePeriod{
					Type:  "month",
					Label: month,
					From:  d.date,
					To:    d.date,
					Count: d.count,
				})
			} else {
				last := &periods[len(periods)-1]
				last.Count += d.count
				last.From = d.date
			}
		} else {
			// Group by year
			if year != currentYear {
				currentYear = year
				periods = append(periods, TimelinePeriod{
					Type:  "year",
					Label: year,
					From:  d.date,
					To:    d.date,
					Count: d.count,
				})
			} else {
				last := &periods[len(periods)-1]
				last.Count += d.count
				last.From = d.date
			}
		}
	}

	return periods, nil
}

// GetTimelineItemsForRange returns items between two dates.
func (db *DB) GetTimelineItemsForRange(userID int64, from, to string) ([]TimelineItem, error) {
	query := `
		SELECT type, show_id, show_name, show_name_es, show_name_en, poster_url, season_number, episode_number, ep_name, ep_name_en, date FROM (
			SELECT 'episode' as type, e.show_id, s.name as show_name, s.name_es as show_name_es, s.name_en as show_name_en, s.poster_url,
				e.season_number, e.episode_number,
				COALESCE((SELECT ed.name FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name,
				COALESCE((SELECT ed.name_en FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') as ep_name_en,
				substr(e.watched_at, 1, 10) as date
			FROM episodes e JOIN shows s ON s.id = e.show_id
			WHERE e.user_id = ? AND e.watched_at != '' AND substr(e.watched_at, 1, 10) >= ? AND substr(e.watched_at, 1, 10) <= ?
			UNION ALL
			SELECT 'movie' as type, m.id as show_id, m.name as show_name, m.name_es as show_name_es, m.name_en as show_name_en, m.poster_url,
				0 as season_number, 0 as episode_number, '' as ep_name, '' as ep_name_en,
				substr(um.watched_at, 1, 10) as date
			FROM user_movies um JOIN movies m ON m.id = um.movie_id
			WHERE um.user_id = ? AND um.watched_at != '' AND substr(um.watched_at, 1, 10) >= ? AND substr(um.watched_at, 1, 10) <= ?
		) items
		ORDER BY date DESC, show_name ASC`

	rows, err := db.conn.Query(query, userID, from, to, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []TimelineItem
	for rows.Next() {
		var item TimelineItem
		if err := rows.Scan(&item.Type, &item.ShowID, &item.ShowName, &item.ShowNameES, &item.ShowNameEN, &item.PosterURL, &item.SeasonNumber, &item.EpisodeNumber, &item.EpName, &item.EpNameEN, &item.Date); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func getWeekLabel(date string) string {
	// Return YYYY-Www format for grouping
	if len(date) < 10 {
		return date
	}
	// Simple: group by the date's year + week-of-month approximation
	// Use the date truncated to the start of the week (Monday)
	// For simplicity, just use YYYY-MM-WN where N is day/7
	day := 1
	if len(date) >= 10 {
		fmt.Sscanf(date[8:10], "%d", &day)
	}
	weekNum := (day - 1) / 7
	return fmt.Sprintf("%s-w%d", date[:7], weekNum)
}

// GetTimelineYears returns distinct years that have watched activity.
func (db *DB) GetTimelineYears(userID int64) ([]string, error) {
	rows, err := db.conn.Query(`
		SELECT DISTINCT year FROM (
			SELECT substr(watched_at, 1, 4) as year FROM episodes WHERE user_id = ? AND watched_at != ''
			UNION
			SELECT substr(watched_at, 1, 4) as year FROM user_movies WHERE user_id = ? AND watched_at != ''
		) ORDER BY year DESC`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var years []string
	for rows.Next() {
		var y string
		rows.Scan(&y)
		if y != "" {
			years = append(years, y)
		}
	}
	return years, nil
}

// --- CLI Admin Methods ---

// CLIUser is a user record for CLI display.
type CLIUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Blocked  bool   `json:"blocked"`
	IsAdmin  bool   `json:"is_admin"`
	Shows    int    `json:"shows"`    // followed shows
	Movies   int    `json:"movies"`   // watched movies
	Episodes int    `json:"episodes"` // watched episodes
}

func (db *DB) ListAllUsers() ([]CLIUser, error) {
	rows, err := db.conn.Query(`
		SELECT u.id, u.username, u.email, COALESCE(u.blocked, 0), COALESCE(u.is_admin, 0),
			(SELECT COUNT(*) FROM user_shows us WHERE us.user_id = u.id AND us.is_followed = 1),
			(SELECT COUNT(*) FROM user_movies um WHERE um.user_id = u.id AND um.watched_at != ''),
			(SELECT COUNT(*) FROM episodes e WHERE e.user_id = u.id)
		FROM users u ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []CLIUser
	for rows.Next() {
		var u CLIUser
		var blocked, admin int
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &blocked, &admin, &u.Shows, &u.Movies, &u.Episodes); err != nil {
			return nil, err
		}
		u.Blocked = blocked == 1
		u.IsAdmin = admin == 1 || u.ID == 1
		users = append(users, u)
	}
	return users, nil
}

func (db *DB) SetUserBlocked(userID int64, blocked bool) {
	_ = db.updateUserField(userID, "blocked", blocked)
}

func (db *DB) IsUserBlocked(userID int64) bool {
	rec, err := db.app.FindRecordById("users", idStr(userID))
	if err != nil {
		return false
	}
	return rec.GetBool("blocked")
}

func (db *DB) SetUserAdmin(userID int64, admin bool) {
	_ = db.updateUserField(userID, "is_admin", admin)
}

func (db *DB) IsUserAdmin(userID int64) bool {
	if userID == 1 {
		return true
	}
	rec, err := db.app.FindRecordById("users", idStr(userID))
	if err != nil {
		return false
	}
	return rec.GetBool("is_admin")
}

func (db *DB) DeleteUser(userID int64) {
	rec, err := db.app.FindRecordById("users", idStr(userID))
	if err != nil {
		return
	}
	_ = db.app.Delete(rec)
}

type Setting struct {
	Key   string
	Value string
}

func (db *DB) ListSettings() ([]Setting, error) {
	rows, err := db.conn.Query("SELECT key, value FROM settings ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var settings []Setting
	for rows.Next() {
		var s Setting
		rows.Scan(&s.Key, &s.Value)
		settings = append(settings, s)
	}
	return settings, nil
}

// TMDBRefreshPending returns true if a migration flagged a TMDB refresh as needed.
func (db *DB) TMDBRefreshPending() bool {
	return db.GetSetting("tmdb_refresh_pending") == "1"
}

// ClearTMDBRefreshPending clears the pending refresh flag.
func (db *DB) ClearTMDBRefreshPending() {
	db.SetSetting("tmdb_refresh_pending", "0")
}

func (db *DB) CurrentVersion() int {
	// PocketBase manages schema migrations in its _migrations table.
	var n int
	db.conn.QueryRow("SELECT COUNT(*) FROM _migrations").Scan(&n)
	return n
}

func (db *DB) Vacuum() {
	db.conn.Exec("VACUUM")
}

// Backup creates a timestamped PocketBase backup (native app.CreateBackup)
// with a descriptive label. Returns the backup path or an error.
func (db *DB) Backup(label string) (string, error) {
	if db.app == nil {
		return "", fmt.Errorf("PocketBase app not initialized")
	}
	timestamp := time.Now().Format("20060102-150405")
	safeLabel := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, label)
	if safeLabel == "" {
		safeLabel = "backup"
	}
	name := fmt.Sprintf("watchlog-%s-%s.zip", safeLabel, timestamp)
	if err := db.app.CreateBackup(name); err != nil {
		return "", err
	}
	backupPath := filepath.Join(db.app.DataDir(), "backups", name)
	return backupPath, nil
}
