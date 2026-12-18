package db

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/models"
)

func dropPBTable(t *testing.T, database *DB, table string) {
	t.Helper()
	if _, err := database.conn.Exec("DROP TABLE " + table); err != nil {
		t.Fatalf("drop table %s: %v", table, err)
	}
}

func execPBSQL(t *testing.T, database *DB, sql string, args ...any) {
	t.Helper()
	if _, err := database.conn.Exec(sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestRecordAPIUpdateAndMissingBranches(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("u", "h")

	if got := decodeProviders(""); got != nil {
		t.Errorf("decodeProviders empty = %+v", got)
	}

	// UpsertShow update covers all non-empty/max branches.
	sid, err := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	if err != nil {
		t.Fatal(err)
	}
	sid2, err := database.UpsertShow(models.Show{
		ExternalID: 1, Name: "Updated", TMDBID: 5, PosterURL: "p",
		BackdropURL: "b", Overview: "o", Genres: "g", Status: "Ended", TotalSeasons: 3,
	})
	if err != nil || sid2 != sid {
		t.Fatalf("UpsertShow update = %d %v", sid2, err)
	}
	if got := database.GetShowIDByName("missing"); got != 0 {
		t.Errorf("GetShowIDByName missing = %d", got)
	}
	var byTMDB int64
	database.GetShowByTMDBID(9999, &byTMDB)
	if byTMDB != 0 {
		t.Errorf("GetShowByTMDBID missing = %d", byTMDB)
	}
	if err := database.UpdateShowTMDB(99999, 1, "", "", "", "", "", 0); err == nil {
		t.Error("UpdateShowTMDB missing should fail")
	}
	if err := database.UpdateShowTMDBNames(99999, "", ""); err == nil {
		t.Error("UpdateShowTMDBNames missing should fail")
	}
	if err := database.UpdateShowTMDBEN(99999, "", ""); err == nil {
		t.Error("UpdateShowTMDBEN missing should fail")
	}
	if database.AutoArchiveIfComplete(uid, 99999) {
		t.Error("AutoArchiveIfComplete missing show should be false")
	}

	// UpsertUserShow update branch (OR flags + max episodes).
	if err := database.UpsertUserShow(uid, sid, false, false, false, 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertUserShow(uid, sid, true, true, true, 5, time.Now()); err != nil {
		t.Fatal(err)
	}
	us, _ := database.GetUserShow(uid, sid)
	if !us.IsFollowed || !us.IsFavorited || !us.IsArchived || us.EpisodesSeen != 5 {
		t.Errorf("UpsertUserShow update = %+v", us)
	}
	if err := database.ToggleUserShowFollow(uid, 99999); err != nil {
		t.Errorf("Toggle missing user_show = %v", err)
	}
	var followed bool
	database.GetUserShowField(uid, 99999, "is_followed", &followed)
	if followed {
		t.Error("missing user_show field should be false")
	}
	if err := database.SnoozeShow(uid, 99999, time.Now()); err != nil {
		t.Errorf("Snooze missing = %v", err)
	}
	if err := database.UnsnoozeShow(uid, 99999); err != nil {
		t.Errorf("Unsnooze missing = %v", err)
	}

	// UnarchiveForNewSeason unarchives returning shows with archived user rows.
	show2, _ := database.UpsertShow(models.Show{ExternalID: 2, Name: "Returning", Status: "Returning Series"})
	database.FollowShow(uid, show2)
	database.UpsertUserShow(uid, show2, true, false, true, 0, time.Now())
	database.UpsertSeasonEpisodes(show2, 1, 1)
	database.UnarchiveForNewSeason(show2, 2)
	if got, _ := database.GetUserShow(uid, show2); got.IsArchived {
		t.Error("show should be unarchived for new season")
	}

	// Movie update/upsert/missing branches.
	mid, err := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "M"})
	if err != nil {
		t.Fatal(err)
	}
	mid2, err := database.UpsertMovie(models.Movie{
		ExternalID: "m1", Name: "M2", TMDBID: 10, PosterURL: "p", ReleaseDate: "2020-01-01",
	})
	if err != nil || mid2 != mid {
		t.Fatalf("UpsertMovie update = %d %v", mid2, err)
	}
	if err := database.AddMovieToLibrary(uid, mid); err != nil {
		t.Fatal(err)
	}
	if err := database.AddMovieToLibrary(uid, mid); err != nil {
		t.Errorf("AddMovieToLibrary duplicate = %v", err)
	}
	if err := database.UnmarkMovieWatched(uid, 99999); err != nil {
		t.Errorf("UnmarkMovieWatched missing = %v", err)
	}
	if err := database.UpdateMovieTMDB(99999, 1, "", "", "", 0); err == nil {
		t.Error("UpdateMovieTMDB missing should fail")
	}
	if err := database.UpdateMovieTMDBEN(99999, "", ""); err == nil {
		t.Error("UpdateMovieTMDBEN missing should fail")
	}
	if err := database.UpdateMovieTMDBNames(99999, "", ""); err == nil {
		t.Error("UpdateMovieTMDBNames missing should fail")
	}
	am1, _ := database.AddMovieFromTMDB(777, "A", "p", "o", "g", 100)
	am2, err := database.AddMovieFromTMDB(777, "B", "p2", "o2", "g2", 120)
	if err != nil || am2 != am1 {
		t.Fatalf("AddMovieFromTMDB update = %d %v", am2, err)
	}

	// Duplicate episode insert and duplicate season mark.
	ep := models.Episode{
		UserID: uid, ShowID: sid, SeasonNumber: 1, EpisodeNumber: 1,
		Watched: true, WatchedAt: time.Now(), Runtime: 30,
	}
	if err := database.InsertEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if err := database.InsertEpisode(ep); err != nil {
		t.Errorf("InsertEpisode duplicate = %v", err)
	}
	if n, err := database.MarkSeasonWatched(uid, sid, 2, 1); err != nil || n != 1 {
		t.Fatalf("MarkSeasonWatched = %d %v", n, err)
	}
	if n, err := database.MarkSeasonWatched(uid, sid, 2, 1); err != nil || n != 0 {
		t.Errorf("MarkSeasonWatched duplicate = %d %v", n, err)
	}

	// Missing/parse-error branches for auth and import CRUD.
	if err := database.UpdateUserEmail(99999, "x@y.z"); err != nil {
		t.Errorf("UpdateUserEmail missing = %v", err)
	}
	if err := database.AcceptInvitation("missing-token"); err != nil {
		t.Errorf("AcceptInvitation missing = %v", err)
	}
	if err := database.RevokeInvitation(99999); err != nil {
		t.Errorf("RevokeInvitation missing = %v", err)
	}
	if err := database.DeleteMagicLink("missing-token"); err != nil {
		t.Errorf("DeleteMagicLink missing = %v", err)
	}
	if err := database.DeleteAPIKey(uid, 99999); err != nil {
		t.Errorf("DeleteAPIKey missing = %v", err)
	}
	keyID, _ := database.CreateAPIKey(uid, "wl_test_key", "n", "read")
	if err := database.DeleteAPIKey(99999, keyID); err != nil {
		t.Errorf("DeleteAPIKey wrong owner = %v", err)
	}
	if database.IsUserBlocked(99999) {
		t.Error("missing user should not be blocked")
	}
	if err := database.DeleteImportBatch(99999, uid); err != nil {
		t.Errorf("DeleteImportBatch missing = %v", err)
	}
	if err := database.AddImportUnmatched(99999, nil); err != nil {
		t.Errorf("AddImportUnmatched empty = %v", err)
	}
	if err := database.UpdateImportChangeDate(99999, 99999, "2020-01-01"); err != nil {
		t.Errorf("UpdateImportChangeDate missing = %v", err)
	}
	if err := database.MarkImportChangeApplied(99999, 99999); err != nil {
		t.Errorf("MarkImportChangeApplied missing = %v", err)
	}
	if err := database.SetImportBatchStatus(99999, "pending"); err != nil {
		t.Errorf("SetImportBatchStatus missing = %v", err)
	}

	// Parse errors for non-numeric user ids / record ids.
	if err := database.CreateMagicLink("tok-parse", uid, "login", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	execPBSQL(t, database, "UPDATE magic_links SET user_id = 'abc' WHERE token = 'tok-parse'")
	if _, _, ok := database.GetMagicLink("tok-parse"); ok {
		t.Error("GetMagicLink should reject non-numeric user id")
	}
	execPBSQL(t, database, "UPDATE api_keys SET user_id = 'abc' WHERE id = ?", keyID)
	if _, _, ok := database.ValidateAPIKey("wl_test_key"); ok {
		t.Error("ValidateAPIKey should reject non-numeric user id")
	}
	execPBSQL(t, database, "UPDATE shows SET id = 'abc' WHERE id = ?", sid)
	if got := database.GetShowIDByName("Updated"); got != 0 {
		t.Errorf("GetShowIDByName corrupt id = %d", got)
	}
}

func TestRecordAPIClosedConnWriteBranches(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("u", "h")
	uid2, _ := database.CreateUser("u2", "h")
	sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	sid2, _ := database.UpsertShow(models.Show{ExternalID: 2, Name: "S2"})
	database.FollowShow(uid, sid)
	database.UpsertSeasonEpisodes(sid, 1, 1)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: sid, SeasonNumber: 1, EpisodeNumber: 1, Name: "E", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, sid, 1, 1)
	mid, _ := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"})
	mid2, _ := database.UpsertMovie(models.Movie{ExternalID: "m2", Name: "M2"})
	database.MarkMovieWatched(uid, mid, time.Now())
	database.AddMovieFromTMDB(555, "TMDB", "", "", "", 90)
	database.SetSetting("existing", "v")
	database.UpsertProviderCache("tv", 1, "ES", []models.Provider{{Name: "N"}})
	database.UpsertShowProgress(uid, models.ShowProgress{ShowID: sid, ShowName: "S", LastSeasonNumber: 1, LastEpisodeNumber: 1, UpdatedAt: time.Now()})
	database.UpsertUpcomingCache(sid, "S", "p", "E", 1, 1, "2026-01-01", "o")
	database.CreateMagicLink("valid", uid, "login", time.Now().Add(time.Hour))
	database.CreateMagicLink("expired", uid, "login", time.Now().Add(-time.Hour))
	database.CreateInvitation("a@b.c", "inv", time.Now().Add(time.Hour))
	database.CreateAPIKey(uid, "wl_key", "n", "read")
	batchID, _ := database.CreateImportBatch(uid, "netflix", "f", 1, 1, nil)
	database.AddImportChanges(batchID, []ImportChange{{Type: "episode", TargetID: sid, Title: "S"}})
	database.AddImportUnmatched(batchID, []UnmatchedEntry{{Kind: "series", NetflixName: "X"}})

	if err := database.conn.Close(); err != nil {
		t.Fatal(err)
	}

	if err := database.SetSetting("newkey", "v"); err == nil {
		t.Error("SetSetting new key should fail on closed conn")
	}
	if _, err := database.UpsertShow(models.Show{ExternalID: 1, Name: "Updated"}); err == nil {
		t.Error("UpsertShow update should fail on closed conn")
	}
	if _, err := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M2"}); err == nil {
		t.Error("UpsertMovie update should fail on closed conn")
	}
	if _, err := database.AddMovieFromTMDB(555, "TMDB2", "", "", "", 90); err == nil {
		t.Error("AddMovieFromTMDB update should fail on closed conn")
	}
	if err := database.UpsertProviderCache("tv", 2, "ES", nil); err == nil {
		t.Error("UpsertProviderCache new should fail on closed conn")
	}
	if err := database.CreateMagicLink("new", uid, "login", time.Now().Add(time.Hour)); err == nil {
		t.Error("CreateMagicLink new should fail on closed conn")
	}
	if err := database.InsertEpisode(models.Episode{UserID: uid, ShowID: sid, SeasonNumber: 3, EpisodeNumber: 1, Watched: true, WatchedAt: time.Now()}); err == nil {
		t.Error("InsertEpisode new should fail on closed conn")
	}
	if err := database.MarkEpisodeWatchedAt(uid, sid, 3, 2, time.Now()); err == nil {
		t.Error("MarkEpisodeWatchedAt new should fail on closed conn")
	}
	if err := database.MarkMovieWatched(uid, mid2, time.Now()); err == nil {
		t.Error("MarkMovieWatched new should fail on closed conn")
	}
	if err := database.AddMovieToLibrary(uid, mid2); err == nil {
		t.Error("AddMovieToLibrary new should fail on closed conn")
	}
	if err := database.UpsertWatchStats(uid, models.WatchStats{Period: "month-2030-01", Count: 1}); err == nil {
		t.Error("UpsertWatchStats new should fail on closed conn")
	}
	database.IncrementWatchStats(uid2, 1)
	if err := database.mergeWatchStatsMax(uid2, "month-2031-01", 1, 1); err == nil {
		t.Error("mergeWatchStatsMax new should fail on closed conn")
	}
	if err := database.UpsertShowProgress(uid, models.ShowProgress{ShowID: sid2, ShowName: "S2", UpdatedAt: time.Now()}); err == nil {
		t.Error("UpsertShowProgress new should fail on closed conn")
	}
	if err := database.UpsertUpcomingCache(sid2, "S2", "", "E", 1, 1, "2026-01-01", ""); err == nil {
		t.Error("UpsertUpcomingCache new should fail on closed conn")
	}
	if err := database.UpsertSeasonEpisodes(sid, 2, 1); err == nil {
		t.Error("UpsertSeasonEpisodes new should fail on closed conn")
	}
	if err := database.UpsertEpisodeDetail(EpisodeDetail{ShowID: sid, SeasonNumber: 1, EpisodeNumber: 2, Name: "E2"}); err == nil {
		t.Error("UpsertEpisodeDetail new should fail on closed conn")
	}
	if err := database.UpdateUserEmail(uid, "new@example.com"); err == nil {
		t.Error("UpdateUserEmail should fail on closed conn")
	}
	if err := database.FollowShow(uid, sid2); err == nil {
		t.Error("FollowShow new should fail on closed conn")
	}
	if err := database.DeleteUpcomingCache(sid); err == nil {
		t.Error("DeleteUpcomingCache should fail on closed conn")
	}
	if err := database.ClearSeasonEpisodes(sid); err == nil {
		t.Error("ClearSeasonEpisodes should fail on closed conn")
	}
	if err := database.ClearEpisodeDetails(sid); err == nil {
		t.Error("ClearEpisodeDetails should fail on closed conn")
	}
	if err := database.CleanExpiredMagicLinks(); err == nil {
		t.Error("CleanExpiredMagicLinks should fail on closed conn")
	}
	if err := database.UnmarkEpisodeWatched(uid, sid, 1, 1); err == nil {
		t.Error("UnmarkEpisodeWatched should fail on closed conn")
	}
	if _, err := database.UnmarkSeasonWatched(uid, sid, 1); err == nil {
		t.Error("UnmarkSeasonWatched should fail on closed conn")
	}
	if _, err := database.UpdateEpisodeWatchedAt(uid, sid, 1, 1, time.Now()); err == nil {
		t.Error("UpdateEpisodeWatchedAt should fail on closed conn")
	}
	if err := database.MarkUnmatchedResolved(batchID, "X"); err == nil {
		t.Error("MarkUnmatchedResolved should fail on closed conn")
	}
}

func TestRecordAPIDroppedTableBranches(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "settings")
		if err := database.SetSetting("k", "v"); err == nil {
			t.Error("SetSetting should fail without settings")
		}
	})
	t.Run("provider_cache", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "provider_cache")
		if err := database.UpsertProviderCache("tv", 1, "ES", nil); err == nil {
			t.Error("UpsertProviderCache should fail without table")
		}
	})
	t.Run("shows", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S", Status: "Ended"})
		database.FollowShow(uid, sid)
		database.UpsertUserShow(uid, sid, true, false, true, 0, time.Now())
		dropPBTable(t, database, "shows")
		if err := database.UpdateShowTMDB(sid, 1, "", "", "", "", "", 0); err == nil {
			t.Error("UpdateShowTMDB should fail without shows")
		}
		if err := database.UpdateShowTMDBNames(sid, "", ""); err == nil {
			t.Error("UpdateShowTMDBNames should fail without shows")
		}
		if err := database.UpdateShowTMDBEN(sid, "", ""); err == nil {
			t.Error("UpdateShowTMDBEN should fail without shows")
		}
		if database.AutoArchiveIfComplete(uid, sid) {
			t.Error("AutoArchiveIfComplete should be false without shows")
		}
		if database.AutoUnarchiveIfIncomplete(uid, sid) {
			t.Error("AutoUnarchiveIfIncomplete should be false without shows")
		}
		if got := database.GetShowIDByName("S"); got != 0 {
			t.Errorf("GetShowIDByName without shows = %d", got)
		}
	})
	t.Run("user_shows", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "R", Status: "Returning Series"})
		dropPBTable(t, database, "user_shows")
		if err := database.UpsertUserShow(uid, sid, true, false, false, 0, time.Now()); err == nil {
			t.Error("UpsertUserShow should fail without user_shows")
		}
		if err := database.ToggleUserShowFollow(uid, sid); err == nil {
			t.Error("ToggleUserShowFollow should fail without user_shows")
		}
		if err := database.SnoozeShow(uid, sid, time.Now()); err == nil {
			t.Error("SnoozeShow should fail without user_shows")
		}
		if err := database.UnsnoozeShow(uid, sid); err == nil {
			t.Error("UnsnoozeShow should fail without user_shows")
		}
		if err := database.FollowShow(uid, sid); err == nil {
			t.Error("FollowShow should fail without user_shows")
		}
		database.UnarchiveForNewSeason(sid, 1)
	})
	t.Run("episodes", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		dropPBTable(t, database, "episodes")
		if err := database.InsertEpisode(models.Episode{UserID: uid, ShowID: sid, SeasonNumber: 1, EpisodeNumber: 1}); err == nil {
			t.Error("InsertEpisode should fail without episodes")
		}
		if err := database.MarkEpisodeWatchedAt(uid, sid, 1, 1, time.Now()); err == nil {
			t.Error("MarkEpisodeWatchedAt should fail without episodes")
		}
	})
	t.Run("user_movies", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		mid, _ := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"})
		dropPBTable(t, database, "user_movies")
		if err := database.MarkMovieWatched(uid, mid, time.Now()); err == nil {
			t.Error("MarkMovieWatched should fail without user_movies")
		}
		if err := database.AddMovieToLibrary(uid, mid); err == nil {
			t.Error("AddMovieToLibrary should fail without user_movies")
		}
		if err := database.UnmarkMovieWatched(uid, mid); err == nil {
			t.Error("UnmarkMovieWatched should fail without user_movies")
		}
	})
	t.Run("movies", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "movies")
		if _, err := database.AddMovieFromTMDB(1, "M", "", "", "", 0); err == nil {
			t.Error("AddMovieFromTMDB should fail without movies")
		}
	})
	t.Run("watch_stats", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		dropPBTable(t, database, "watch_stats")
		if err := database.UpsertWatchStats(uid, models.WatchStats{Period: "month-2024-01"}); err == nil {
			t.Error("UpsertWatchStats should fail without watch_stats")
		}
		database.IncrementWatchStats(uid, 1)
		if err := database.mergeWatchStatsMax(uid, "month-2024-01", 1, 1); err == nil {
			t.Error("mergeWatchStatsMax should fail without watch_stats")
		}
	})
	t.Run("show_progress", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		dropPBTable(t, database, "show_progress")
		if err := database.UpsertShowProgress(uid, models.ShowProgress{ShowID: sid}); err == nil {
			t.Error("UpsertShowProgress should fail without table")
		}
	})
	t.Run("upcoming_cache", func(t *testing.T) {
		database := newTestDB(t)
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		dropPBTable(t, database, "upcoming_cache")
		if err := database.UpsertUpcomingCache(sid, "", "", "", 0, 0, "", ""); err == nil {
			t.Error("UpsertUpcomingCache should fail without table")
		}
		if err := database.DeleteUpcomingCache(sid); err == nil {
			t.Error("DeleteUpcomingCache should fail without table")
		}
	})
	t.Run("season_episodes", func(t *testing.T) {
		database := newTestDB(t)
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		dropPBTable(t, database, "season_episodes")
		if err := database.UpsertSeasonEpisodes(sid, 1, 1); err == nil {
			t.Error("UpsertSeasonEpisodes should fail without table")
		}
		if err := database.ClearSeasonEpisodes(sid); err == nil {
			t.Error("ClearSeasonEpisodes should fail without table")
		}
	})
	t.Run("episode_details", func(t *testing.T) {
		database := newTestDB(t)
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		dropPBTable(t, database, "episode_details")
		if err := database.UpsertEpisodeDetail(EpisodeDetail{ShowID: sid, SeasonNumber: 1, EpisodeNumber: 1}); err == nil {
			t.Error("UpsertEpisodeDetail should fail without table")
		}
		if err := database.ClearEpisodeDetails(sid); err == nil {
			t.Error("ClearEpisodeDetails should fail without table")
		}
	})
	t.Run("magic_links", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "magic_links")
		if err := database.DeleteMagicLink("x"); err == nil {
			t.Error("DeleteMagicLink should fail without table")
		}
		if err := database.CleanExpiredMagicLinks(); err == nil {
			t.Error("CleanExpiredMagicLinks should fail without table")
		}
	})
	t.Run("invitations", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "invitations")
		if err := database.AcceptInvitation("x"); err == nil {
			t.Error("AcceptInvitation should fail without table")
		}
		if err := database.RevokeInvitation(1); err == nil {
			t.Error("RevokeInvitation should fail without table")
		}
	})
	t.Run("api_keys", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "api_keys")
		if err := database.DeleteAPIKey(1, 1); err == nil {
			t.Error("DeleteAPIKey should fail without table")
		}
	})
	t.Run("import_changes", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "import_changes")
		if err := database.UpdateImportChangeDate(1, 1, "x"); err == nil {
			t.Error("UpdateImportChangeDate should fail without table")
		}
		if err := database.MarkImportChangeApplied(1, 1); err == nil {
			t.Error("MarkImportChangeApplied should fail without table")
		}
	})
	t.Run("import_batches", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "import_batches")
		if err := database.SetImportBatchStatus(1, "pending"); err == nil {
			t.Error("SetImportBatchStatus should fail without table")
		}
	})
	t.Run("import_unmatched", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "import_unmatched")
		if err := database.MarkUnmatchedResolved(1, "x"); err == nil {
			t.Error("MarkUnmatchedResolved should fail without table")
		}
	})
	t.Run("users", func(t *testing.T) {
		database := newTestDB(t)
		dropPBTable(t, database, "users")
		if err := database.SetUserLang(1, "en"); err == nil {
			t.Error("SetUserLang should fail without users")
		}
		if err := database.UpdateUserEmail(1, "a@b.c"); err == nil {
			t.Error("UpdateUserEmail should fail without users")
		}
	})
	t.Run("recalc movie stats lookup error", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		mid, _ := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"})
		database.MarkMovieWatched(uid, mid, time.Date(2024, 1, 2, 12, 0, 0, 0, time.Local))
		dropPBTable(t, database, "watch_stats")
		if err := database.RecalcWatchStats(uid); err == nil {
			t.Error("RecalcWatchStats should fail without watch_stats")
		}
	})
}

func TestRecordAPITriggerErrorBranches(t *testing.T) {
	t.Run("shows insert", func(t *testing.T) {
		database := newTestDB(t)
		execPBSQL(t, database, "CREATE TRIGGER abort_shows_insert BEFORE INSERT ON shows BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if _, err := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"}); err == nil {
			t.Error("UpsertShow should fail when insert is aborted")
		}
		if _, err := database.AddShowFromTMDB(2, "S2", "", "", "", "", "", 1); err == nil {
			t.Error("AddShowFromTMDB should fail when insert is aborted")
		}
	})
	t.Run("movies insert", func(t *testing.T) {
		database := newTestDB(t)
		execPBSQL(t, database, "CREATE TRIGGER abort_movies_insert BEFORE INSERT ON movies BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if _, err := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"}); err == nil {
			t.Error("UpsertMovie should fail when insert is aborted")
		}
		if _, err := database.AddMovieFromTMDB(1, "M", "", "", "", 0); err == nil {
			t.Error("AddMovieFromTMDB should fail when insert is aborted")
		}
	})
	t.Run("import_batches insert", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		execPBSQL(t, database, "CREATE TRIGGER abort_batches_insert BEFORE INSERT ON import_batches BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if _, err := database.CreateImportBatch(uid, "s", "f", 0, 0, nil); err == nil {
			t.Error("CreateImportBatch should fail when insert is aborted")
		}
	})
	t.Run("users update", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		execPBSQL(t, database, "CREATE TRIGGER abort_users_update BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.UpdateUserEmail(uid, "new@example.com"); err == nil {
			t.Error("UpdateUserEmail should fail when update is aborted")
		}
	})
	t.Run("episodes", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		database.FollowShow(uid, sid)
		database.UpsertEpisodeDetail(EpisodeDetail{ShowID: sid, SeasonNumber: 1, EpisodeNumber: 1, Name: "E", AirDate: "2020-01-01"})
		database.UpsertEpisodeDetail(EpisodeDetail{ShowID: sid, SeasonNumber: 1, EpisodeNumber: 2, Name: "E2", AirDate: "2020-01-02"})

		// Restore of user_shows after create fails.
		execPBSQL(t, database, "CREATE TRIGGER abort_us_restore BEFORE UPDATE ON user_shows WHEN NEW.episodes_seen < OLD.episodes_seen BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.MarkEpisodeWatchedAt(uid, sid, 1, 1, time.Now()); err == nil {
			t.Error("MarkEpisodeWatchedAt should fail when restore update is aborted")
		}
		execPBSQL(t, database, "DROP TRIGGER abort_us_restore")

		// Episode insert failures.
		execPBSQL(t, database, "CREATE TRIGGER abort_ep_insert BEFORE INSERT ON episodes BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.InsertEpisode(models.Episode{UserID: uid, ShowID: sid, SeasonNumber: 2, EpisodeNumber: 1, Watched: true, WatchedAt: time.Now()}); err == nil {
			t.Error("InsertEpisode should fail when insert is aborted")
		}
		if err := database.MarkEpisodeWatchedAt(uid, sid, 2, 2, time.Now()); err == nil {
			t.Error("MarkEpisodeWatchedAt should fail when insert is aborted")
		}
		if n, err := database.MarkSeasonWatched(uid, sid, 3, 1); err != nil || n != 0 {
			t.Errorf("MarkSeasonWatched aborted = %d %v", n, err)
		}
		if _, err := database.FillAiredEpisodes(uid, sid); err == nil {
			t.Error("FillAiredEpisodes should fail when episode insert is aborted")
		}
		execPBSQL(t, database, "DROP TRIGGER abort_ep_insert")

		// Episode update/delete failures.
		execPBSQL(t, database, "CREATE TRIGGER abort_ep_update BEFORE UPDATE ON episodes BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if _, err := database.UpdateEpisodeWatchedAt(uid, sid, 1, 1, time.Now()); err == nil {
			t.Error("UpdateEpisodeWatchedAt should fail when update is aborted")
		}
		execPBSQL(t, database, "DROP TRIGGER abort_ep_update")
		execPBSQL(t, database, "CREATE TRIGGER abort_ep_delete BEFORE DELETE ON episodes BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.UnmarkEpisodeWatched(uid, sid, 1, 1); err == nil {
			t.Error("UnmarkEpisodeWatched should fail when delete is aborted")
		}
		if _, err := database.UnmarkSeasonWatched(uid, sid, 1); err == nil {
			t.Error("UnmarkSeasonWatched should fail when delete is aborted")
		}
	})
	t.Run("import_unmatched update", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		batchID, _ := database.CreateImportBatch(uid, "s", "f", 1, 0, nil)
		database.AddImportUnmatched(batchID, []UnmatchedEntry{{Kind: "series", NetflixName: "X"}})
		execPBSQL(t, database, "CREATE TRIGGER abort_iu_update BEFORE UPDATE ON import_unmatched BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.MarkUnmatchedResolved(batchID, "X"); err == nil {
			t.Error("MarkUnmatchedResolved should fail when update is aborted")
		}
	})
	t.Run("watch_stats delete", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		database.UpsertWatchStats(uid, models.WatchStats{Period: "month-", Count: 1})
		execPBSQL(t, database, "CREATE TRIGGER abort_ws_delete BEFORE DELETE ON watch_stats BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.SyncWatchStatsFromDB(uid); err == nil {
			t.Error("SyncWatchStatsFromDB should fail when malformed delete is aborted")
		}
	})
	t.Run("watch_stats insert sync", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
		database.MarkEpisodeWatched(uid, sid, 1, 1)
		execPBSQL(t, database, "DELETE FROM watch_stats")
		execPBSQL(t, database, "CREATE TRIGGER abort_ws_insert BEFORE INSERT ON watch_stats BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.SyncWatchStatsFromDB(uid); err == nil {
			t.Error("SyncWatchStatsFromDB should fail when insert is aborted")
		}
	})
	t.Run("watch_stats insert recalc", func(t *testing.T) {
		database := newTestDB(t)
		uid, _ := database.CreateUser("u", "h")
		mid, _ := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"})
		database.MarkMovieWatched(uid, mid, time.Date(2024, 1, 2, 12, 0, 0, 0, time.Local))
		execPBSQL(t, database, "DELETE FROM watch_stats")
		execPBSQL(t, database, "CREATE TRIGGER abort_ws_insert BEFORE INSERT ON watch_stats BEGIN SELECT RAISE(ABORT, 'forced'); END")
		if err := database.RecalcWatchStats(uid); err == nil {
			t.Error("RecalcWatchStats should fail when insert is aborted")
		}
	})
}

func TestWatchStatsMergeUpdateAndMiscBranches(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("u", "h")
	sid, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S", Status: "Returning Series"})
	database.MarkEpisodeWatched(uid, sid, 1, 1)
	execPBSQL(t, database, "UPDATE episodes SET watched_at = '2024-01-02 12:00:00', runtime = 100 WHERE user_id = ?", uid)
	execPBSQL(t, database, "DELETE FROM watch_stats WHERE user_id = ?", uid)
	if err := database.UpsertWatchStats(uid, models.WatchStats{Period: "month-2024-01", Count: 0, Runtime: 0}); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertWatchStats(uid, models.WatchStats{Period: "month-abcd-01", Count: 1, Runtime: 1}); err != nil {
		t.Fatal(err)
	}
	if err := database.SyncWatchStatsFromDB(uid); err != nil {
		t.Fatal(err)
	}
	stats, _ := database.GetUserWatchStats(uid)
	found := false
	for _, s := range stats {
		if s.Period == "month-abcd-01" {
			t.Error("malformed month period should be purged")
		}
		if s.Period == "month-2024-01" {
			found = true
			if s.Count != 1 || s.Runtime != 100 {
				t.Errorf("merged stat = %+v", s)
			}
		}
	}
	if !found {
		t.Error("expected month-2024-01 stat")
	}

	// GetEpisodesByShow scan error.
	execPBSQL(t, database, "UPDATE episodes SET season_number = 'abc' WHERE user_id = ?", uid)
	if _, err := database.GetEpisodesByShow(uid, sid); err == nil {
		t.Error("GetEpisodesByShow should fail on corrupt season_number")
	}

	// Continue watching fully-watched returning show.
	database2 := newTestDB(t)
	uid2, _ := database2.CreateUser("u", "h")
	sid2, _ := database2.UpsertShow(models.Show{ExternalID: 1, Name: "R", Status: "Returning Series"})
	database2.FollowShow(uid2, sid2)
	database2.UpsertSeasonEpisodes(sid2, 1, 1)
	database2.MarkEpisodeWatched(uid2, sid2, 1, 1)
	if items, err := database2.GetContinueWatching(uid2, 10); err != nil || len(items) != 0 {
		t.Errorf("fully watched continue watching = %+v %v", items, err)
	}

	// Backup failure branch.
	backupDir := filepath.Join(database2.app.DataDir(), "backups")
	if err := os.RemoveAll(backupDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupDir, []byte("blocked"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := database2.Backup("x"); err == nil {
		t.Error("Backup should fail when backups dir is blocked")
	}
}
