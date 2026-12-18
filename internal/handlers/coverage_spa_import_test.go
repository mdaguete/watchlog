package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
)

func TestCoverageSPAImportBranches(t *testing.T) {
	t.Run("APIImportTVTime branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/import", strings.NewReader("x"))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APIImportTVTime(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("parse form status = %d", w.Code)
		}
		req = multipartFileRequest(t, "/api/import", token, "other", "x.txt", []byte("x"))
		w = httptest.NewRecorder()
		h.APIImportTVTime(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("no file status = %d", w.Code)
		}

		f, _ := os.CreateTemp("", "watchlog-datadir-*")
		dataDir := f.Name()
		f.Close()
		t.Cleanup(func() { os.Remove(dataDir) })
		h.DataDir = dataDir
		req = multipartFileRequest(t, "/api/import", token, "zipfile", "tvtime.zip", newZip(t))
		w = httptest.NewRecorder()
		h.APIImportTVTime(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("create temp status = %d", w.Code)
		}

		h2, _, token2 := newTestHandler(t)
		h2.DataDir = t.TempDir()
		req = multipartFileRequest(t, "/api/import", token2, "zipfile", "bad.zip", []byte("not a zip"))
		w = httptest.NewRecorder()
		h2.APIImportTVTime(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("extract zip status = %d", w.Code)
		}
	})

	t.Run("APIHistoryList empty", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("GET", "/api/import/history", token, nil)
		w := httptest.NewRecorder()
		h.APIHistoryList(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"batches":[]`) {
			t.Errorf("status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("APIHistoryAnalyze branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := httptest.NewRequest("POST", "/api/import/history", strings.NewReader("x"))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.APIHistoryAnalyze(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("parse form status = %d", w.Code)
		}
		req = multipartFileRequest(t, "/api/import/history", token, "other", "x.csv", []byte("x"))
		w = httptest.NewRecorder()
		h.APIHistoryAnalyze(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("no file status = %d", w.Code)
		}

		csv := []byte("Title,Date\n\"Unknown Show: Temporada 1: Ep 1\",\"1/2/24\"\n")
		h2, _, token2 := newTestHandler(t)
		abortWrites(t, h2, "import_batches", "INSERT")
		req = multipartFileRequest(t, "/api/import/history", token2, "csvfile", "ViewingHistory.csv", csv)
		w = httptest.NewRecorder()
		h2.APIHistoryAnalyze(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("create batch error status = %d", w.Code)
		}

		// Changes insert failure + movie unmatched branch.
		h3, uid3, token3 := newTestHandler(t)
		showID, _ := h3.DB.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
		h3.DB.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "Ep1"})
		h3.DB.MarkEpisodeWatchedAt(uid3, showID, 1, 1, time.Date(2024, 2, 1, 12, 0, 0, 0, time.Local))
		abortWrites(t, h3, "import_changes", "INSERT")
		csv2 := []byte("Title,Date\n\"Show: Temporada 1: Ep1\",\"1/2/24\"\n\"Unknown Movie\",\"1/3/24\"\n")
		req = multipartFileRequest(t, "/api/import/history", token3, "csvfile", "ViewingHistory.csv", csv2)
		w = httptest.NewRecorder()
		h3.APIHistoryAnalyze(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("changes error analyze status=%d body=%s", w.Code, w.Body.String())
		}

		// Unmatched insert failure.
		h4, _, token4 := newTestHandler(t)
		abortWrites(t, h4, "import_unmatched", "INSERT")
		req = multipartFileRequest(t, "/api/import/history", token4, "csvfile", "ViewingHistory.csv", csv)
		w = httptest.NewRecorder()
		h4.APIHistoryAnalyze(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("unmatched error analyze status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("APIHistoryGet branches", func(t *testing.T) {
		h, uid, token := newTestHandler(t)
		req := bearerRequest("GET", "/api/import/history/9999", token, nil)
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIHistoryGet(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing batch status = %d", w.Code)
		}
		batchID, _ := h.DB.CreateImportBatch(uid, "netflix", "f.csv", 0, 0, nil)
		req = bearerRequest("GET", "/api/import/history/1", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryGet(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"changes":[]`) {
			t.Errorf("empty batch status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("APIHistoryUpdateChange branches", func(t *testing.T) {
		h, uid, token := newTestHandler(t)
		req := bearerRequest("POST", "/api/import/history/9999/change/1", token, map[string]any{"selected": true})
		req.SetPathValue("id", "9999")
		req.SetPathValue("cid", "1")
		w := httptest.NewRecorder()
		h.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing batch status = %d", w.Code)
		}

		batchID, _ := h.DB.CreateImportBatch(uid, "netflix", "f.csv", 1, 0, nil)
		h.DB.AddImportChanges(batchID, []db.ImportChange{{Type: "episode", TargetID: 1, NewDate: "2024-01-02"}})
		changes, _ := h.DB.ListImportChanges(batchID, 0, 0)
		changeID := changes[0].ID

		req = bearerRequest("POST", "/api/import/history/1/change/bad", token, map[string]any{"selected": true})
		req.SetPathValue("id", itoa(batchID))
		req.SetPathValue("cid", "bad")
		w = httptest.NewRecorder()
		h.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid cid status = %d", w.Code)
		}

		req = httptest.NewRequest("POST", "/api/import/history/1/change/1", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.SetPathValue("id", itoa(batchID))
		req.SetPathValue("cid", itoa(changeID))
		w = httptest.NewRecorder()
		h.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid body status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/import/history/1/change/1", token, map[string]any{"new_date": "bad"})
		req.SetPathValue("id", itoa(batchID))
		req.SetPathValue("cid", itoa(changeID))
		w = httptest.NewRecorder()
		h.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid date status = %d", w.Code)
		}

		h2, uid2, token2 := newTestHandler(t)
		batch2, _ := h2.DB.CreateImportBatch(uid2, "netflix", "f.csv", 1, 0, nil)
		h2.DB.AddImportChanges(batch2, []db.ImportChange{{Type: "episode", TargetID: 1, NewDate: "2024-01-02"}})
		changes2, _ := h2.DB.ListImportChanges(batch2, 0, 0)
		abortWrites(t, h2, "import_changes", "UPDATE")
		req = bearerRequest("POST", "/api/import/history/1/change/1", token2, map[string]any{"selected": true})
		req.SetPathValue("id", itoa(batch2))
		req.SetPathValue("cid", itoa(changes2[0].ID))
		w = httptest.NewRecorder()
		h2.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("selected update error status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/import/history/1/change/1", token2, map[string]any{"new_date": "2024-01-03"})
		req.SetPathValue("id", itoa(batch2))
		req.SetPathValue("cid", itoa(changes2[0].ID))
		w = httptest.NewRecorder()
		h2.APIHistoryUpdateChange(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("date update error status = %d", w.Code)
		}
	})

	t.Run("APIHistoryApply branches", func(t *testing.T) {
		h, _, token := newTestHandler(t)
		req := bearerRequest("POST", "/api/import/history/9999/apply", token, nil)
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIHistoryApply(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing batch status = %d", w.Code)
		}

		h2, uid2, token2 := newTestHandler(t)
		batch2, _ := h2.DB.CreateImportBatch(uid2, "netflix", "f.csv", 1, 0, nil)
		execTestSQL(t, h2, "DROP TABLE import_changes")
		req = bearerRequest("POST", "/api/import/history/1/apply", token2, nil)
		req.SetPathValue("id", itoa(batch2))
		w = httptest.NewRecorder()
		h2.APIHistoryApply(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("list changes error status = %d", w.Code)
		}

		h3, uid3, token3 := newTestHandler(t)
		batch3, _ := h3.DB.CreateImportBatch(uid3, "netflix", "f.csv", 1, 0, nil)
		breakBackups(t, h3)
		req = bearerRequest("POST", "/api/import/history/1/apply", token3, nil)
		req.SetPathValue("id", itoa(batch3))
		w = httptest.NewRecorder()
		h3.APIHistoryApply(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("backup failed status = %d", w.Code)
		}

		h4, uid4, token4 := newTestHandler(t)
		batch4, _ := h4.DB.CreateImportBatch(uid4, "netflix", "f.csv", 2, 0, nil)
		h4.DB.AddImportChanges(batch4, []db.ImportChange{
			{Type: "episode", TargetID: 1, NewDate: "not-a-date"},
			{Type: "episode", TargetID: 1, NewDate: "2024-01-02"},
		})
		changes4, _ := h4.DB.ListImportChanges(batch4, 0, 0)
		h4.DB.SetImportChangeSelected(batch4, changes4[1].ID, false)
		req = bearerRequest("POST", "/api/import/history/1/apply", token4, nil)
		req.SetPathValue("id", itoa(batch4))
		w = httptest.NewRecorder()
		h4.APIHistoryApply(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("apply mixed status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("APIHistoryDelete error", func(t *testing.T) {
		h, uid, token := newTestHandler(t)
		batchID, _ := h.DB.CreateImportBatch(uid, "netflix", "f.csv", 0, 0, nil)
		abortWrites(t, h, "import_batches", "DELETE")
		req := bearerRequest("DELETE", "/api/import/history/1", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w := httptest.NewRecorder()
		h.APIHistoryDelete(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("delete error status = %d", w.Code)
		}
	})
}

func TestCoverageSPAHistoryTMDBAndResolve(t *testing.T) {
	t.Run("APIHistoryTMDBSearch branches", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, uid, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		batchID, _ := h.DB.CreateImportBatch(uid, "netflix", "f.csv", 0, 0, nil)

		req := bearerRequest("GET", "/api/import/history/9999/tmdb?name=x", token, nil)
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing batch status = %d", w.Code)
		}

		hNoTMDB, uidNo, tokenNo := newTestHandler(t)
		batchNo, _ := hNoTMDB.DB.CreateImportBatch(uidNo, "netflix", "f.csv", 0, 0, nil)
		req = bearerRequest("GET", "/api/import/history/1/tmdb?name=x", tokenNo, nil)
		req.SetPathValue("id", itoa(batchNo))
		w = httptest.NewRecorder()
		hNoTMDB.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("tmdb disabled status = %d", w.Code)
		}

		req = bearerRequest("GET", "/api/import/history/1/tmdb", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("missing name status = %d", w.Code)
		}

		req = bearerRequest("GET", "/api/import/history/1/tmdb?name=Many&kind=movie", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "candidates") {
			t.Errorf("movie search status=%d body=%s", w.Code, w.Body.String())
		}

		req = bearerRequest("GET", "/api/import/history/1/tmdb?name=NoYear%20Movie&kind=movie", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("no year movie status = %d", w.Code)
		}

		req = bearerRequest("GET", "/api/import/history/1/tmdb?name=Many&kind=series", token, nil)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryTMDBSearch(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("series search status = %d", w.Code)
		}
	})

	t.Run("APIHistoryResolve branches", func(t *testing.T) {
		srv := newCoverageTMDBServer(t)
		h, uid, token := newTestHandler(t)
		setFakeTMDB(t, h, srv)
		batchID, _ := h.DB.CreateImportBatch(uid, "netflix", "f.csv", 1, 0, nil)
		h.DB.AddImportUnmatched(batchID, []db.UnmatchedEntry{{Kind: "series", NetflixName: "Fake Show", Season: 1, NetflixEp: "Ep1", WatchedDate: "2020-01-02"}})

		req := bearerRequest("POST", "/api/import/history/9999/resolve", token, map[string]any{"name": "x", "tmdb_id": 10})
		req.SetPathValue("id", "9999")
		w := httptest.NewRecorder()
		h.APIHistoryResolve(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("missing batch status = %d", w.Code)
		}

		hNoTMDB, uidNo, tokenNo := newTestHandler(t)
		batchNo, _ := hNoTMDB.DB.CreateImportBatch(uidNo, "netflix", "f.csv", 1, 0, nil)
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenNo, map[string]any{"name": "x", "tmdb_id": 10})
		req.SetPathValue("id", itoa(batchNo))
		w = httptest.NewRecorder()
		hNoTMDB.APIHistoryResolve(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("tmdb disabled status = %d", w.Code)
		}

		req = httptest.NewRequest("POST", "/api/import/history/1/resolve", strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryResolve(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid body status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/import/history/1/resolve", token, map[string]any{"name": "", "tmdb_id": 10})
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryResolve(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("bad request status = %d", w.Code)
		}

		req = bearerRequest("POST", "/api/import/history/1/resolve", token, map[string]any{"name": "Unknown", "tmdb_id": 10})
		req.SetPathValue("id", itoa(batchID))
		w = httptest.NewRecorder()
		h.APIHistoryResolve(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("no entries status = %d", w.Code)
		}

		// Backup failure.
		hB, uidB, tokenB := newTestHandler(t)
		setFakeTMDB(t, hB, srv)
		batchB, _ := hB.DB.CreateImportBatch(uidB, "netflix", "f.csv", 1, 0, nil)
		hB.DB.AddImportUnmatched(batchB, []db.UnmatchedEntry{{Kind: "series", NetflixName: "Fake Show", Season: 1, NetflixEp: "Ep1", WatchedDate: "2020-01-02"}})
		breakBackups(t, hB)
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenB, map[string]any{"name": "Fake Show", "kind": "series", "tmdb_id": 10})
		req.SetPathValue("id", itoa(batchB))
		w = httptest.NewRecorder()
		hB.APIHistoryResolve(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("backup failed status = %d", w.Code)
		}

		// Movie TMDB error + movie success (with invalid date entry skipped).
		hM, uidM, tokenM := newTestHandler(t)
		setFakeTMDB(t, hM, srv)
		batchM, _ := hM.DB.CreateImportBatch(uidM, "netflix", "f.csv", 2, 0, nil)
		hM.DB.AddImportUnmatched(batchM, []db.UnmatchedEntry{
			{Kind: "movie", NetflixName: "Fake Movie", WatchedDate: "bad"},
			{Kind: "movie", NetflixName: "Fake Movie", WatchedDate: "2020-01-02"},
		})
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenM, map[string]any{"name": "Fake Movie", "kind": "movie", "tmdb_id": 999})
		req.SetPathValue("id", itoa(batchM))
		w = httptest.NewRecorder()
		hM.APIHistoryResolve(w, req)
		if w.Code != http.StatusBadGateway {
			t.Errorf("movie tmdb error status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenM, map[string]any{"name": "Fake Movie", "kind": "movie", "tmdb_id": 20})
		req.SetPathValue("id", itoa(batchM))
		w = httptest.NewRecorder()
		hM.APIHistoryResolve(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"applied":1`) {
			t.Errorf("movie resolve status=%d body=%s", w.Code, w.Body.String())
		}

		// Series TMDB error + series success with invalid date entry skipped.
		hS, uidS, tokenS := newTestHandler(t)
		setFakeTMDB(t, hS, srv)
		batchS, _ := hS.DB.CreateImportBatch(uidS, "netflix", "f.csv", 2, 0, nil)
		hS.DB.AddImportUnmatched(batchS, []db.UnmatchedEntry{
			{Kind: "series", NetflixName: "Fake Show", Season: 1, NetflixEp: "bad", WatchedDate: "bad"},
			{Kind: "series", NetflixName: "Fake Show", Season: 1, NetflixEp: "Ep1", WatchedDate: "2020-01-02"},
		})
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenS, map[string]any{"name": "Fake Show", "kind": "series", "tmdb_id": 999})
		req.SetPathValue("id", itoa(batchS))
		w = httptest.NewRecorder()
		hS.APIHistoryResolve(w, req)
		if w.Code != http.StatusBadGateway {
			t.Errorf("series tmdb error status = %d", w.Code)
		}
		req = bearerRequest("POST", "/api/import/history/1/resolve", tokenS, map[string]any{"name": "Fake Show", "kind": "series", "tmdb_id": 10})
		req.SetPathValue("id", itoa(batchS))
		w = httptest.NewRecorder()
		hS.APIHistoryResolve(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("series resolve status=%d body=%s", w.Code, w.Body.String())
		}

		// recordAppliedChanges error branch.
		hR, uidR, _ := newTestHandler(t)
		batchR, _ := hR.DB.CreateImportBatch(uidR, "netflix", "f.csv", 0, 0, nil)
		abortWrites(t, hR, "import_changes", "INSERT")
		hR.recordAppliedChanges(batchR, []db.ImportChange{{Type: "episode", TargetID: 1, Season: 1, Episode: 1, NewDate: "2020-01-02"}})
	})
}
