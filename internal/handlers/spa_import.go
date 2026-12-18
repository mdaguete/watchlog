package handlers

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/importer"
	"github.com/mdaguete/watchlog/internal/tmdb"
	"github.com/mdaguete/watchlog/internal/worker"
)

// APIImportTVTime handles the TVTime ZIP upload from the SPA and returns JSON
// instead of the legacy SSE stream.
func (h *Handler) APIImportTVTime(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if err := r.ParseMultipartForm(500 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "file too large")
		return
	}
	file, header, err := r.FormFile("zipfile")
	if err != nil {
		writeError(w, http.StatusBadRequest, "no file uploaded")
		return
	}
	defer file.Close()
	log.Printf("import: received file %q (%d bytes)", header.Filename, header.Size)

	tmpBase := filepath.Join(h.DataDir, "tmp")
	os.MkdirAll(tmpBase, 0755)
	tmpFile, err := os.CreateTemp(tmpBase, "watchlog-import-*.zip")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server error")
		return
	}
	defer os.Remove(tmpFile.Name())
	io.Copy(tmpFile, file)
	tmpFile.Close()

	tmpDir, err := os.MkdirTemp(tmpBase, "watchlog-import-data-")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server error")
		return
	}
	defer os.RemoveAll(tmpDir)
	if err := extractZip(tmpFile.Name(), tmpDir); err != nil {
		writeError(w, http.StatusBadRequest, "failed to extract zip: "+err.Error())
		return
	}
	imp := importer.New(h.DB, tmpDir, userID)
	var logs []string
	imp.LogFunc = func(msg string) { logs = append(logs, msg) }
	if err := imp.ImportAll(); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "error", "error": err.Error(), "logs": logs})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "logs": logs, "tmdb_enabled": h.TMDB != nil && h.TMDB.Enabled()})
}

func (h *Handler) APIHistoryList(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batches, _ := h.DB.ListImportBatches(userID)
	if batches == nil {
		batches = []db.ImportBatch{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": batches})
}

func (h *Handler) APIHistoryAnalyze(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "upload error")
		return
	}
	source := r.FormValue("source")
	if source == "" {
		source = "netflix"
	}
	file, header, err := r.FormFile("csvfile")
	if err != nil {
		writeError(w, http.StatusBadRequest, "no file")
		return
	}
	defer file.Close()
	analysis, err := importer.AnalyzeNetflix(h.DB, userID, file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "parse error: "+err.Error())
		return
	}
	batchID, err := h.DB.CreateImportBatch(userID, source, header.Filename, analysis.Entries, analysis.SeriesMatched, analysis.UnmatchedSeries)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create batch")
		return
	}
	changes := make([]db.ImportChange, 0, len(analysis.Changes))
	for _, c := range analysis.Changes {
		changes = append(changes, db.ImportChange{
			Type: c.Type, TargetID: c.ID, Title: c.Title,
			Season: c.Season, Episode: c.Episode, NetflixTitle: c.NetflixTitle,
			CurrentDate: c.CurrentDate, NewDate: c.NewDate,
		})
	}
	if err := h.DB.AddImportChanges(batchID, changes); err != nil {
		log.Printf("history import: add changes error: %v", err)
	}
	unmatched := make([]db.UnmatchedEntry, 0, len(analysis.UnmatchedEntries))
	for _, e := range analysis.UnmatchedEntries {
		kind := "series"
		if e.IsMovie {
			kind = "movie"
		}
		unmatched = append(unmatched, db.UnmatchedEntry{
			Kind: kind, NetflixName: e.Series, Season: e.Season,
			NetflixEp: e.EpTitle, WatchedDate: e.Date.Format("2006-01-02"),
		})
	}
	if err := h.DB.AddImportUnmatched(batchID, unmatched); err != nil {
		log.Printf("history import: add unmatched error: %v", err)
	}
	log.Printf("ACTION: history import batch %d created (%d changes, %d unmatched)", batchID, len(changes), len(unmatched))
	writeJSON(w, http.StatusOK, map[string]any{"batch_id": batchID, "changes": len(changes), "unmatched": len(unmatched)})
}

func (h *Handler) APIHistoryGet(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	batch, err := h.DB.GetImportBatchForUser(batchID, userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return
	}
	changes, _ := h.DB.ListImportChanges(batchID, 0, 0)
	if changes == nil {
		changes = []db.ImportChange{}
	}
	unmatched, _ := h.DB.ListUnmatchedGroups(batchID)
	if unmatched == nil {
		unmatched = []db.UnmatchedGroup{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch": batch, "changes": changes, "unmatched": unmatched,
		"tmdb_enabled": h.TMDB != nil && h.TMDB.Enabled(),
	})
}

func (h *Handler) APIHistoryUpdateChange(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := h.DB.GetImportBatchForUser(batchID, userID); err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return
	}
	changeID, ok := h.parsePathID(w, r, "cid")
	if !ok {
		return
	}
	var req struct {
		Selected *bool  `json:"selected"`
		NewDate  string `json:"new_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Selected != nil {
		if err := h.DB.SetImportChangeSelected(batchID, changeID, *req.Selected); err != nil {
			writeError(w, http.StatusInternalServerError, "error")
			return
		}
	}
	if req.NewDate != "" {
		if _, err := time.Parse("2006-01-02", req.NewDate); err != nil {
			writeError(w, http.StatusBadRequest, "invalid date")
			return
		}
		if err := h.DB.UpdateImportChangeDate(batchID, changeID, req.NewDate); err != nil {
			writeError(w, http.StatusInternalServerError, "error")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) APIHistoryApply(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	batch, err := h.DB.GetImportBatchForUser(batchID, userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return
	}
	changes, err := h.DB.ListImportChanges(batchID, 0, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error")
		return
	}
	bkp, err := h.DB.Backup("history-import")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup failed")
		return
	}
	applied, failed := 0, 0
	for _, c := range changes {
		if !c.Selected || c.Applied {
			continue
		}
		nc := importer.NetflixChange{Type: c.Type, ID: c.TargetID, Season: c.Season, Episode: c.Episode, NewDate: c.NewDate}
		if err := importer.ApplyNetflixChange(h.DB, userID, nc); err != nil {
			failed++
			continue
		}
		h.DB.MarkImportChangeApplied(batchID, c.ID)
		applied++
	}
	h.DB.SetImportBatchStatus(batchID, "applied")
	h.DB.SyncWatchStatsFromDB(userID)
	log.Printf("ACTION: history import batch %d applied %d changes (%d failed), backup=%s", batch.ID, applied, failed, bkp)
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "failed": failed, "backup": bkp})
}

func (h *Handler) APIHistoryDelete(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.DB.DeleteImportBatch(batchID, userID); err != nil {
		writeError(w, http.StatusInternalServerError, "error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) APIHistoryTMDBSearch(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := h.DB.GetImportBatchForUser(batchID, userID); err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	name := r.URL.Query().Get("name")
	kind := r.URL.Query().Get("kind")
	if name == "" {
		writeError(w, http.StatusBadRequest, "missing name")
		return
	}
	var candidates []tmdbCandidate
	if kind == "movie" {
		results, _ := h.TMDB.SearchMovieLang(name, "es-ES")
		for i, m := range results {
			if i >= 5 {
				break
			}
			candidates = append(candidates, tmdbCandidate{
				TMDBID: m.ID, Title: m.Title, Year: yearOf(m.ReleaseDate),
				Overview: truncate(m.Overview, 220), PosterURL: tmdb.PosterURL(m.PosterPath, "w342"),
			})
		}
	} else {
		results, _ := h.TMDB.SearchTVLang(name, "es-ES")
		for i, s := range results {
			if i >= 5 {
				break
			}
			candidates = append(candidates, tmdbCandidate{
				TMDBID: s.ID, Title: s.Name, Year: yearOf(s.FirstAirDate),
				Overview: truncate(s.Overview, 220), PosterURL: tmdb.PosterURL(s.PosterPath, "w342"),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": candidates})
}

func (h *Handler) APIHistoryResolve(w http.ResponseWriter, r *http.Request) {
	userID := h.requireAuth(w, r)
	if userID == 0 {
		return
	}
	batchID, ok := h.parsePathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := h.DB.GetImportBatchForUser(batchID, userID); err != nil {
		writeError(w, http.StatusNotFound, "batch not found")
		return
	}
	if h.TMDB == nil || !h.TMDB.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "TMDB not configured")
		return
	}
	var req struct {
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		TMDBID int    `json:"tmdb_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Name == "" || req.TMDBID <= 0 {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}
	entries, err := h.DB.ListUnmatchedEntries(batchID, req.Name)
	if err != nil || len(entries) == 0 {
		writeError(w, http.StatusBadRequest, "no entries")
		return
	}
	if _, err := h.DB.Backup("history-reconcile"); err != nil {
		writeError(w, http.StatusInternalServerError, "backup failed")
		return
	}
	applied := 0
	if req.Kind == "movie" {
		movie, err := h.TMDB.GetMovie(req.TMDBID)
		if err != nil {
			writeError(w, http.StatusBadGateway, "tmdb error")
			return
		}
		genres := extractGenreNames(movie.Genres)
		movieID, _ := h.DB.AddMovieFromTMDB(movie.ID, movie.Title, tmdb.PosterURL(movie.PosterPath, "w342"), movie.Overview, genres, movie.Runtime)
		h.DB.AddMovieToLibrary(userID, movieID)
		oldest := time.Time{}
		for _, e := range entries {
			d, err := time.ParseInLocation("2006-01-02", e.WatchedDate, time.Local)
			if err != nil {
				continue
			}
			if oldest.IsZero() || d.Before(oldest) {
				oldest = d
			}
		}
		if !oldest.IsZero() {
			oldest = time.Date(oldest.Year(), oldest.Month(), oldest.Day(), 12, 0, 0, 0, time.Local)
			h.DB.MarkMovieWatched(userID, movieID, oldest)
			applied = 1
		}
	} else {
		show, err := h.TMDB.GetTVShow(req.TMDBID)
		if err != nil {
			writeError(w, http.StatusBadGateway, "tmdb error")
			return
		}
		genres := extractGenreNames(show.Genres)
		showID, _ := h.DB.AddShowFromTMDB(show.ID, show.Name, tmdb.PosterURL(show.PosterPath, "w342"), tmdb.BackdropURL(show.BackdropPath, "w780"), show.Overview, genres, show.Status, len(show.Seasons))
		h.DB.FollowShow(userID, showID)
		_ = worker.RefreshShowByTMDB(h.DB, h.TMDB, showID, req.TMDBID)
		nes := make([]importer.NetflixEntry, 0, len(entries))
		for _, e := range entries {
			d, err := time.ParseInLocation("2006-01-02", e.WatchedDate, time.Local)
			if err != nil {
				continue
			}
			nes = append(nes, importer.NetflixEntry{Series: req.Name, Season: e.Season, EpTitle: e.NetflixEp, Date: d})
		}
		matches := importer.MatchSeriesEpisodes(h.DB, showID, nes)
		for _, m := range matches {
			at := time.Date(m.Date.Year(), m.Date.Month(), m.Date.Day(), 12, 0, 0, 0, time.Local)
			if err := h.DB.MarkEpisodeWatchedAt(userID, showID, m.Season, m.Episode, at); err == nil {
				applied++
			}
		}
		rec := make([]db.ImportChange, 0, len(matches))
		for _, m := range matches {
			rec = append(rec, db.ImportChange{
				Type: "episode", TargetID: showID, Title: show.Name,
				Season: m.Season, Episode: m.Episode, NetflixTitle: m.NetflixTitle,
				CurrentDate: "", NewDate: m.Date.Format("2006-01-02"),
			})
		}
		if len(rec) > 0 {
			h.recordAppliedChanges(batchID, rec)
		}
	}
	h.DB.MarkUnmatchedResolved(batchID, req.Name)
	h.DB.SyncWatchStatsFromDB(userID)
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied})
}
