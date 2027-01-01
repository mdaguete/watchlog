package handlers

import (
	"archive/zip"
	crypto_rand "crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/i18n"
	"github.com/mdaguete/watchlog/internal/mail"
	"github.com/mdaguete/watchlog/internal/tmdb"
	"github.com/mdaguete/watchlog/internal/worker"
)

type Handler struct {
	DB       *db.DB
	TMDB     *tmdb.Client
	Sessions *auth.SessionStore
	DataDir  string
}

func New(database *db.DB, tmdbClient *tmdb.Client, sessions *auth.SessionStore, dataDir string) *Handler {
	return &Handler{
		DB:       database,
		TMDB:     tmdbClient,
		Sessions: sessions,
		DataDir:  dataDir,
	}
}

// --- Helpers ---

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) currentUser(r *http.Request) int64 {
	token := auth.GetSessionToken(r)
	if token == "" {
		return 0
	}
	userID, ok := h.Sessions.Get(token)
	if !ok {
		return 0
	}
	return userID
}

func (h *Handler) requireAuth(w http.ResponseWriter, r *http.Request) int64 {
	userID := h.currentUser(r)
	if userID == 0 {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return 0
	}
	return userID
}

// parsePathID extracts and validates a numeric path parameter. Returns 0 and writes a 400 error on failure.
func (h *Handler) parsePathID(w http.ResponseWriter, r *http.Request, param string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid "+param)
		return 0, false
	}
	return id, true
}

// getLang returns the user's language preference, falling back to Accept-Language header.
func (h *Handler) getLang(r *http.Request, userID int64) string {
	if userID > 0 {
		lang := h.DB.GetUserLang(userID)
		if lang != "" {
			return lang
		}
	}
	return i18n.DetectLang(r.Header.Get("Accept-Language"))
}

// --- SMTP Config Helpers ---

func (h *Handler) getSMTPConfig() mail.Config {
	smtpURL := h.DB.GetSetting("smtp_url")
	if smtpURL == "" {
		return mail.Config{}
	}
	cfg, err := mail.ParseURL(smtpURL)
	if err != nil {
		log.Printf("SMTP: invalid URL: %v", err)
		return mail.Config{}
	}
	return cfg
}

func (h *Handler) getWatchLogURL() string {
	return h.DB.GetSetting("watchlog_url")
}

// publicURL builds an absolute URL using the configured watchlog_url, falling
// back to the request host/proto for local installs without WATCHLOG_URL.
func (h *Handler) publicURL(r *http.Request, path string) string {
	base := strings.TrimRight(strings.TrimSpace(h.getWatchLogURL()), "/")
	if base == "" && r != nil {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); proto != "" {
			scheme = proto
		}
		if r.Host != "" {
			base = scheme + "://" + r.Host
		}
	}
	return base + path
}

// syncMailSettings mirrors the legacy smtp_url/watchlog_url settings into
// PocketBase's native SMTP/meta settings.
func (h *Handler) syncMailSettings() {
	if err := mail.SyncPocketBase(h.DB.App(), h.DB.GetSetting("smtp_url"), h.DB.GetSetting("watchlog_url")); err != nil {
		log.Printf("SMTP: failed to sync PocketBase mail settings: %v", err)
	}
}

// sendMail sends an HTML email through PocketBase's native mail client.
func (h *Handler) sendMail(to, subject, body string) error {
	if !mail.Configured(h.DB.App()) {
		if err := mail.SyncPocketBase(h.DB.App(), h.DB.GetSetting("smtp_url"), h.DB.GetSetting("watchlog_url")); err != nil {
			return err
		}
	}
	return mail.SendViaPocketBase(h.DB.App(), to, subject, body)
}

func (h *Handler) getDefaultLogin() string {
	d := h.DB.GetSetting("auth_default_login")
	if d == "" {
		return "magic"
	}
	return d
}

// isAdminUser reports whether the user is an admin (legacy admin id 1 or
// flagged via OIDC groups / users.is_admin).
func (h *Handler) isAdminUser(userID int64) bool {
	return userID == 1 || h.DB.IsUserAdmin(userID)
}

// requireAdmin ensures the request comes from an admin user. It writes a 403
// JSON error and returns 0 when the caller is not an admin.
func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) int64 {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return 0
	}
	if !h.isAdminUser(userID) {
		writeError(w, http.StatusForbidden, "forbidden")
		return 0
	}
	return userID
}

// --- Episodes ---

// APIFillAired marks all already-aired episodes of a show as watched (dated by
// air date), filling gaps from season/episode numbering mismatches. Backs up
// the DB and recalculates stats.
func (h *Handler) APIFillAired(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	showID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	show, err := h.DB.GetShow(showID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	// If episode details (with air dates) aren't cached yet, fetch them from
	// TMDB first so there is something to fill by air date.
	if details, _ := h.DB.GetEpisodeDetails(showID); len(details) == 0 && show.TMDBID > 0 && h.TMDB != nil && h.TMDB.Enabled() {
		if err := worker.RefreshShowByTMDB(h.DB, h.TMDB, showID, show.TMDBID); err != nil {
			log.Printf("fill-aired: refresh show %d error: %v", showID, err)
		}
	}
	if _, err := h.DB.Backup("fill-aired"); err != nil {
		log.Printf("fill-aired: backup error: %v", err)
		writeError(w, http.StatusInternalServerError, "backup failed")
		return
	}
	filled, err := h.DB.FillAiredEpisodes(userID, showID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "fill failed")
		return
	}
	h.DB.SyncWatchStatsFromDB(userID)
	log.Printf("ACTION: user=%d fill-aired show=%d filled=%d", userID, showID, filled)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "filled": filled})
}

// --- TMDB API ---

func (h *Handler) APIFetchTMDB(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	id, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	show, err := h.DB.GetShow(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "show not found")
		return
	}
	// If the show is already linked to a TMDB entry (including a manual re-link),
	// refresh by that id instead of re-matching by name, so a correct match is
	// never silently overwritten by a title search.
	if show.TMDBID > 0 {
		if err := worker.RefreshShowByTMDB(h.DB, h.TMDB, id, show.TMDBID); err != nil {
			writeError(w, http.StatusBadGateway, "refresh failed")
			return
		}
		log.Printf("TMDB: refreshed show=%d by existing tmdb_id=%d", id, show.TMDBID)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "tmdb_id": show.TMDBID})
		return
	}
	result, err := h.TMDB.ResolveTV(show.ExternalID, show.Name)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found on TMDB")
		return
	}
	genres := extractGenreNames(result.Genres)
	posterURL := tmdb.PosterURL(result.PosterPath, "w342")
	backdropURL := tmdb.BackdropURL(result.BackdropPath, "w780")
	h.DB.UpdateShowTMDB(id, result.ID, posterURL, backdropURL, result.Overview, genres, result.Status, len(result.Seasons))
	log.Printf("TMDB: fetched %q tmdb_id=%d", show.Name, result.ID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "tmdb_id": result.ID})
}

func (h *Handler) APIFetchAllTMDB(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	shows, _ := h.DB.GetShowsWithoutTMDB()
	log.Printf("TMDB FETCH: starting — %d shows", len(shows))
	fetched := 0
	for i, show := range shows {
		result, err := h.TMDB.ResolveTV(show.ExternalID, show.Name)
		if err != nil {
			log.Printf("TMDB [%d/%d] ✗ %q: %v", i+1, len(shows), show.Name, err)
			continue
		}
		genres := extractGenreNames(result.Genres)
		h.DB.UpdateShowTMDB(show.ID, result.ID, tmdb.PosterURL(result.PosterPath, "w342"), tmdb.BackdropURL(result.BackdropPath, "w780"), result.Overview, genres, result.Status, len(result.Seasons))
		if resultEN, err := h.TMDB.GetTVShowLang(result.ID, "en-US"); err == nil {
			h.DB.UpdateShowTMDBEN(show.ID, resultEN.Overview, extractGenreNames(resultEN.Genres))
			h.DB.UpdateShowTMDBNames(show.ID, result.Name, resultEN.Name)
		}
		// Cache season episode counts
		for _, s := range result.Seasons {
			if s.SeasonNumber > 0 {
				h.DB.UpsertSeasonEpisodes(show.ID, s.SeasonNumber, s.EpisodeCount)
			}
		}
		fetched++
		log.Printf("TMDB [%d/%d] ✓ %q → tmdb_id=%d", i+1, len(shows), show.Name, result.ID)
	}
	movies, _ := h.DB.GetMoviesWithoutTMDB()
	log.Printf("TMDB FETCH: shows done (%d/%d). Starting %d movies...", fetched, len(shows), len(movies))
	moviesFetched := 0
	for i, movie := range movies {
		id, ok := h.TMDB.ResolveMovieID(movie.Name, releaseYear(movie.ReleaseDate))
		if !ok {
			log.Printf("TMDB [%d/%d] ✗ movie %q", i+1, len(movies), movie.Name)
			continue
		}
		detail, err := h.TMDB.GetMovie(id)
		if err != nil {
			continue
		}
		h.DB.UpdateMovieTMDB(movie.ID, detail.ID, tmdb.PosterURL(detail.PosterPath, "w342"), detail.Overview, extractGenreNames(detail.Genres), detail.Runtime)
		if detailEN, err := h.TMDB.GetMovieLang(detail.ID, "en-US"); err == nil {
			h.DB.UpdateMovieTMDBEN(movie.ID, detailEN.Overview, extractGenreNames(detailEN.Genres))
			h.DB.UpdateMovieTMDBNames(movie.ID, detail.Title, detailEN.Title)
		}
		moviesFetched++
		log.Printf("TMDB [%d/%d] ✓ movie %q → tmdb_id=%d", i+1, len(movies), movie.Name, detail.ID)
	}
	log.Printf("TMDB FETCH: complete — shows %d/%d, movies %d/%d", fetched, len(shows), moviesFetched, len(movies))
	writeJSON(w, http.StatusOK, map[string]any{"shows_fetched": fetched, "movies_fetched": moviesFetched})
}

func (h *Handler) APIAddShowFromTMDB(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	var req struct {
		TMDBID int `json:"tmdb_id"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	show, err := h.TMDB.GetTVShow(req.TMDBID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	genres := extractGenreNames(show.Genres)
	id, _ := h.DB.AddShowFromTMDB(show.ID, show.Name, tmdb.PosterURL(show.PosterPath, "w342"), tmdb.BackdropURL(show.BackdropPath, "w780"), show.Overview, genres, show.Status, len(show.Seasons))
	h.DB.FollowShow(userID, id)
	worker.CacheProviders(h.DB, h.TMDB, "tv", show.ID, h.DB.GetUserRegion(userID))
	log.Printf("ACTION: user=%d add show %q tmdb_id=%d", userID, show.Name, show.ID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id})
}

func (h *Handler) APIAddMovieFromTMDB(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	var req struct {
		TMDBID int `json:"tmdb_id"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	movie, err := h.TMDB.GetMovie(req.TMDBID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	genres := extractGenreNames(movie.Genres)
	id, _ := h.DB.AddMovieFromTMDB(movie.ID, movie.Title, tmdb.PosterURL(movie.PosterPath, "w342"), movie.Overview, genres, movie.Runtime)
	h.DB.AddMovieToLibrary(userID, id)
	worker.CacheProviders(h.DB, h.TMDB, "movie", movie.ID, h.DB.GetUserRegion(userID))
	log.Printf("ACTION: user=%d add movie %q tmdb_id=%d", userID, movie.Title, movie.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func extractGenreNames(genres []tmdb.Genre) string {
	names := make([]string, len(genres))
	for i, g := range genres {
		names[i] = g.Name
	}
	return strings.Join(names, ", ")
}

// releaseYear returns the 4-digit year from a "YYYY-..." date string, or "".
func releaseYear(s string) string {
	if len(s) >= 4 {
		return s[:4]
	}
	return ""
}

// --- API Keys ---

func (h *Handler) APICreateKey(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	r.ParseForm()
	name := strings.TrimSpace(r.FormValue("key_name"))
	if name == "" {
		name = "default"
	}
	scopes := strings.Join(r.Form["scopes"], ",")
	if scopes == "" {
		scopes = "read"
	}

	// Generate random API key
	keyBytes := make([]byte, 32)
	crypto_rand.Read(keyBytes)
	key := fmt.Sprintf("wl_%x", keyBytes)

	// Store only the SHA-256 hash of the key; the raw key is shown once below.
	h.DB.CreateAPIKey(userID, key, name, scopes)

	// Return the key once (won't be shown again)
	writeJSON(w, http.StatusOK, map[string]string{"key": key})
}

func (h *Handler) APIDeleteKey(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	id, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	h.DB.DeleteAPIKey(userID, id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- ZIP import helper ---

func extractZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	const (
		maxFileSize  = 100 << 20 // 100MB per file
		maxTotalSize = 2 << 30   // 2GB total uncompressed (zip-bomb guard)
		maxEntries   = 5000      // cap number of extracted files
	)

	var totalWritten int64
	extracted := 0

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		// Flatten: extract all files to destDir regardless of zip structure
		name := filepath.Base(f.Name)
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		if extracted >= maxEntries {
			return fmt.Errorf("zip has too many entries (max %d)", maxEntries)
		}
		destPath := filepath.Join(destDir, name)

		outFile, err := os.Create(destPath)
		if err != nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			continue
		}
		// Cap per-file, and stop if we would exceed the total budget.
		remaining := maxTotalSize - totalWritten
		if remaining <= 0 {
			rc.Close()
			outFile.Close()
			return fmt.Errorf("zip exceeds maximum total size (%d bytes)", maxTotalSize)
		}
		limit := int64(maxFileSize)
		if remaining < limit {
			limit = remaining
		}
		n, _ := io.Copy(outFile, io.LimitReader(rc, limit))
		rc.Close()
		outFile.Close()
		totalWritten += n
		extracted++
		if totalWritten >= maxTotalSize {
			return fmt.Errorf("zip exceeds maximum total size (%d bytes)", maxTotalSize)
		}
	}
	return nil
}
