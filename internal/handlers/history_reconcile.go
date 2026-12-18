package handlers

import (
	"log"

	"github.com/mdaguete/watchlog/internal/db"
)

// tmdbCandidate is a search result shown to the user for reconciliation.
type tmdbCandidate struct {
	TMDBID    int    `json:"tmdb_id"`
	Title     string `json:"title"`
	Year      string `json:"year"`
	Overview  string `json:"overview"`
	PosterURL string `json:"poster_url"`
}

// recordAppliedChanges inserts already-applied changes into the batch record.
func (h *Handler) recordAppliedChanges(batchID int64, changes []db.ImportChange) {
	if err := h.DB.AddImportChangesApplied(batchID, changes); err != nil {
		log.Printf("history reconcile: record changes error: %v", err)
	}
}

func yearOf(date string) string {
	if len(date) >= 4 {
		return date[:4]
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
