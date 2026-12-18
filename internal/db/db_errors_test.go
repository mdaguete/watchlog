package db

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/mdaguete/watchlog/internal/models"
)

func newUserRecordForTest(col *core.Collection) *core.Record {
	rec := core.NewRecord(col)
	rec.Set("username", "nonnumeric")
	rec.SetEmail("nonnumeric@example.com")
	rec.SetPassword("secret123")
	return rec
}

func TestClosedConnErrorPaths(t *testing.T) {
	database := newTestDB(t)
	if err := database.conn.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := database.GetShowsWithoutTMDB(); err == nil {
		t.Error("GetShowsWithoutTMDB should fail")
	}
	if _, err := database.SearchShows("x"); err == nil {
		t.Error("SearchShows should fail")
	}
	if _, err := database.GetFollowedShowsWithTMDB(1); err == nil {
		t.Error("GetFollowedShowsWithTMDB should fail")
	}
	if _, err := database.GetEpisodesByShow(1, 1); err == nil {
		t.Error("GetEpisodesByShow should fail")
	}
	if _, err := database.GetUserMoviesUnwatched(1); err == nil {
		t.Error("GetUserMoviesUnwatched should fail")
	}
	if _, err := database.GetUserMoviesSorted(1, "name"); err == nil {
		t.Error("GetUserMoviesSorted should fail")
	}
	if _, err := database.GetMoviesWithoutTMDB(); err == nil {
		t.Error("GetMoviesWithoutTMDB should fail")
	}
	if _, err := database.SearchMovies("x"); err == nil {
		t.Error("SearchMovies should fail")
	}
	if _, err := database.GetUserWatchStats(1); err == nil {
		t.Error("GetUserWatchStats should fail")
	}
	if _, err := database.GetUpcomingCacheForUser(1); err == nil {
		t.Error("GetUpcomingCacheForUser should fail")
	}
	if _, err := database.GetAllShowsWithTMDB(); err == nil {
		t.Error("GetAllShowsWithTMDB should fail")
	}
	if _, err := database.GetAllMoviesWithTMDB(); err == nil {
		t.Error("GetAllMoviesWithTMDB should fail")
	}
	if _, err := database.GetSeasonEpisodes(1); err == nil {
		t.Error("GetSeasonEpisodes should fail")
	}
	if _, err := database.GetActiveShowsWithTMDB(); err == nil {
		t.Error("GetActiveShowsWithTMDB should fail")
	}
	if _, err := database.ListPendingInvitations(); err == nil {
		t.Error("ListPendingInvitations should fail")
	}
	if _, err := database.GetEpisodeDetails(1); err == nil {
		t.Error("GetEpisodeDetails should fail")
	}
	if _, err := database.GetContinueWatching(1, 10); err == nil {
		t.Error("GetContinueWatching should fail")
	}
	if _, err := database.GetNewSeasons(1); err == nil {
		t.Error("GetNewSeasons should fail")
	}
	if _, err := database.GetUserAPIKeys(1); err == nil {
		t.Error("GetUserAPIKeys should fail")
	}
	if _, err := database.GetWatchedItemsInRange(1, "a", "z"); err == nil {
		t.Error("GetWatchedItemsInRange should fail")
	}
	if _, err := database.GetTimelineItems(1, "", 10); err == nil {
		t.Error("GetTimelineItems should fail")
	}
	if _, err := database.GetTimelinePeriods(1, "2099-01-01"); err == nil {
		t.Error("GetTimelinePeriods should fail")
	}
	if _, err := database.GetTimelineItemsForRange(1, "a", "z"); err == nil {
		t.Error("GetTimelineItemsForRange should fail")
	}
	if _, err := database.GetTimelineYears(1); err == nil {
		t.Error("GetTimelineYears should fail")
	}
	if _, err := database.ListAllUsers(); err == nil {
		t.Error("ListAllUsers should fail")
	}
	if _, err := database.ListSettings(); err == nil {
		t.Error("ListSettings should fail")
	}
	if _, err := database.GetUserShowsFiltered(1, "name", ""); err == nil {
		t.Error("GetUserShowsFiltered should fail")
	}
	if _, err := database.ListImportBatches(1); err == nil {
		t.Error("ListImportBatches should fail")
	}
	if _, err := database.ListImportChanges(1, 0, 0); err == nil {
		t.Error("ListImportChanges should fail")
	}
	if _, err := database.ListUnmatchedGroups(1); err == nil {
		t.Error("ListUnmatchedGroups should fail")
	}
	if _, err := database.ListUnmatchedEntries(1, "x"); err == nil {
		t.Error("ListUnmatchedEntries should fail")
	}
	if _, err := database.CreateImportBatch(1, "s", "f", 0, 0, nil); err == nil {
		t.Error("CreateImportBatch should fail")
	}
	if err := database.AddImportChanges(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChanges should fail")
	}
	if err := database.AddImportChangesApplied(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChangesApplied should fail")
	}
	if err := database.AddImportUnmatched(1, []UnmatchedEntry{{Kind: "series"}}); err == nil {
		t.Error("AddImportUnmatched should fail")
	}
	if err := database.SetImportChangeSelected(1, 1, true); err == nil {
		t.Error("SetImportChangeSelected should fail")
	}
	if _, err := database.CreateAPIKey(1, "wl", "n", "read"); err == nil {
		t.Error("CreateAPIKey should fail")
	}
	if _, err := database.CreateInvitation("e@x", "t", time.Now()); err == nil {
		t.Error("CreateInvitation should fail")
	}
	if _, err := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"}); err == nil {
		t.Error("UpsertShow should fail")
	}
	if _, err := database.AddShowFromTMDB(1, "S", "", "", "", "", "", 1); err == nil {
		t.Error("AddShowFromTMDB should fail")
	}
	if err := database.MarkEpisodeWatched(1, 1, 1, 1); err == nil {
		t.Error("MarkEpisodeWatched should fail")
	}
	if err := database.UnmarkEpisodeWatched(1, 1, 1, 1); err == nil {
		t.Error("UnmarkEpisodeWatched should fail")
	}
	if n, err := database.MarkSeasonWatched(1, 1, 1, 2); err != nil || n != 0 {
		t.Errorf("MarkSeasonWatched closed = %d %v", n, err)
	}
	if _, err := database.UnmarkSeasonWatched(1, 1, 1); err == nil {
		t.Error("UnmarkSeasonWatched should fail")
	}
	if _, err := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"}); err == nil {
		t.Error("UpsertMovie should fail")
	}
	if _, err := database.UpdateEpisodeWatchedAt(1, 1, 1, 1, time.Now()); err == nil {
		t.Error("UpdateEpisodeWatchedAt should fail")
	}
	if err := database.RecalcWatchStats(1); err == nil {
		t.Error("RecalcWatchStats should fail")
	}
	if err := database.SyncWatchStatsFromDB(1); err == nil {
		t.Error("SyncWatchStatsFromDB should fail")
	}
	if _, err := database.FillAiredEpisodes(1, 1); err == nil {
		t.Error("FillAiredEpisodes should fail")
	}
}

func TestDropTableErrorPaths(t *testing.T) {
	// shows
	database := newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE shows"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"}); err == nil {
		t.Error("UpsertShow should fail without shows")
	}
	if _, err := database.AddShowFromTMDB(1, "S", "", "", "", "", "", 1); err == nil {
		t.Error("AddShowFromTMDB should fail without shows")
	}
	if _, err := database.GetShowsWithoutTMDB(); err == nil {
		t.Error("GetShowsWithoutTMDB should fail without shows")
	}
	if _, err := database.SearchShows("x"); err == nil {
		t.Error("SearchShows should fail without shows")
	}
	if _, err := database.GetFollowedShowsWithTMDB(1); err == nil {
		t.Error("GetFollowedShowsWithTMDB should fail without shows")
	}
	if _, err := database.GetAllShowsWithTMDB(); err == nil {
		t.Error("GetAllShowsWithTMDB should fail without shows")
	}
	if _, err := database.GetActiveShowsWithTMDB(); err == nil {
		t.Error("GetActiveShowsWithTMDB should fail without shows")
	}

	// movies
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE movies"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M"}); err == nil {
		t.Error("UpsertMovie should fail without movies")
	}
	if _, err := database.GetMoviesWithoutTMDB(); err == nil {
		t.Error("GetMoviesWithoutTMDB should fail without movies")
	}
	if _, err := database.SearchMovies("x"); err == nil {
		t.Error("SearchMovies should fail without movies")
	}
	if _, err := database.GetAllMoviesWithTMDB(); err == nil {
		t.Error("GetAllMoviesWithTMDB should fail without movies")
	}
	if err := database.RecalcWatchStats(1); err == nil {
		t.Error("RecalcWatchStats should fail without movies")
	}

	// episodes
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE episodes"); err != nil {
		t.Fatal(err)
	}
	if err := database.MarkEpisodeWatched(1, 1, 1, 1); err == nil {
		t.Error("MarkEpisodeWatched should fail without episodes")
	}
	if err := database.UnmarkEpisodeWatched(1, 1, 1, 1); err == nil {
		t.Error("UnmarkEpisodeWatched should fail without episodes")
	}
	if n, err := database.MarkSeasonWatched(1, 1, 1, 2); err != nil || n != 0 {
		t.Errorf("MarkSeasonWatched = %d %v", n, err)
	}
	if _, err := database.UnmarkSeasonWatched(1, 1, 1); err == nil {
		t.Error("UnmarkSeasonWatched should fail without episodes")
	}
	if _, err := database.UpdateEpisodeWatchedAt(1, 1, 1, 1, time.Now()); err == nil {
		t.Error("UpdateEpisodeWatchedAt should fail without episodes")
	}
	if _, err := database.GetWatchedItemsInRange(1, "a", "z"); err == nil {
		t.Error("GetWatchedItemsInRange should fail without episodes")
	}
	if _, err := database.GetTimelineItems(1, "", 10); err == nil {
		t.Error("GetTimelineItems should fail without episodes")
	}
	if _, err := database.GetTimelinePeriods(1, "2099-01-01"); err == nil {
		t.Error("GetTimelinePeriods should fail without episodes")
	}
	if _, err := database.GetTimelineItemsForRange(1, "a", "z"); err == nil {
		t.Error("GetTimelineItemsForRange should fail without episodes")
	}
	if _, err := database.GetTimelineYears(1); err == nil {
		t.Error("GetTimelineYears should fail without episodes")
	}
	if err := database.RecalcWatchStats(1); err == nil {
		t.Error("RecalcWatchStats should fail without episodes")
	}
	if err := database.SyncWatchStatsFromDB(1); err == nil {
		t.Error("SyncWatchStatsFromDB should fail without episodes")
	}

	// episode_details: GetEpisodeDetails and FillAiredEpisodes error.
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE episode_details"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetEpisodeDetails(1); err == nil {
		t.Error("GetEpisodeDetails should fail without episode_details")
	}
	if _, err := database.FillAiredEpisodes(1, 1); err == nil {
		t.Error("FillAiredEpisodes should fail without episode_details")
	}

	// episodes drop after episode_details present: FillAiredEpisodes rows query error.
	database = newTestDB(t)
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "E", AirDate: "2020-01-01"})
	if _, err := database.conn.Exec("DROP TABLE episodes"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.FillAiredEpisodes(1, showID); err == nil {
		t.Error("FillAiredEpisodes should fail without episodes")
	}

	// watch_stats: insert errors in Recalc and Sync, plus GetUserWatchStats.
	database = newTestDB(t)
	uid, _ := database.CreateUser("u", "h")
	showID, _ = database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	if err := database.MarkEpisodeWatchedAt(uid, showID, 1, 1, time.Date(2024, 3, 1, 12, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("DROP TABLE watch_stats"); err != nil {
		t.Fatal(err)
	}
	if err := database.RecalcWatchStats(uid); err == nil {
		t.Error("RecalcWatchStats should fail without watch_stats")
	}
	if err := database.SyncWatchStatsFromDB(uid); err == nil {
		t.Error("SyncWatchStatsFromDB should fail without watch_stats")
	}
	if _, err := database.GetUserWatchStats(uid); err == nil {
		t.Error("GetUserWatchStats should fail without watch_stats")
	}

	// season_episodes
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE season_episodes"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetSeasonEpisodes(1); err == nil {
		t.Error("GetSeasonEpisodes should fail without season_episodes")
	}

	// upcoming_cache
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE upcoming_cache"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUpcomingCacheForUser(1); err == nil {
		t.Error("GetUpcomingCacheForUser should fail without upcoming_cache")
	}

	// invitations
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE invitations"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListPendingInvitations(); err == nil {
		t.Error("ListPendingInvitations should fail without invitations")
	}

	// api_keys
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE api_keys"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUserAPIKeys(1); err == nil {
		t.Error("GetUserAPIKeys should fail without api_keys")
	}

	// import_batches / import_changes / import_unmatched
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE import_batches"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.CreateImportBatch(1, "s", "f", 0, 0, nil); err == nil {
		t.Error("CreateImportBatch should fail without import_batches")
	}
	if _, err := database.ListImportBatches(1); err == nil {
		t.Error("ListImportBatches should fail without import_batches")
	}
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE import_changes"); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportChanges(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChanges should fail without import_changes")
	}
	if err := database.AddImportChangesApplied(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChangesApplied should fail without import_changes")
	}
	if _, err := database.ListImportChanges(1, 0, 0); err == nil {
		t.Error("ListImportChanges should fail without import_changes")
	}
	if err := database.SetImportChangeSelected(1, 1, true); err == nil {
		t.Error("SetImportChangeSelected should fail without import_changes")
	}
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE import_unmatched"); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportUnmatched(1, []UnmatchedEntry{{Kind: "series"}}); err == nil {
		t.Error("AddImportUnmatched should fail without import_unmatched")
	}
	if _, err := database.ListUnmatchedGroups(1); err == nil {
		t.Error("ListUnmatchedGroups should fail without import_unmatched")
	}
	if _, err := database.ListUnmatchedEntries(1, "x"); err == nil {
		t.Error("ListUnmatchedEntries should fail without import_unmatched")
	}

	// settings / users / user_shows
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListSettings(); err == nil {
		t.Error("ListSettings should fail without settings")
	}
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE users"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.CreateUser("x", "h"); err == nil {
		t.Error("CreateUser should fail without users table")
	}
	if _, err := database.ListAllUsers(); err == nil {
		t.Error("ListAllUsers should fail without users")
	}
	database = newTestDB(t)
	if _, err := database.conn.Exec("DROP TABLE user_shows"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetContinueWatching(1, 10); err == nil {
		t.Error("GetContinueWatching should fail without user_shows")
	}
	if _, err := database.GetNewSeasons(1); err == nil {
		t.Error("GetNewSeasons should fail without user_shows")
	}
	if _, err := database.GetUserShowsFiltered(1, "name", ""); err == nil {
		t.Error("GetUserShowsFiltered should fail without user_shows")
	}
}

func TestImportBatchTriggerAndDuplicateErrors(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("u", "h")

	// Trigger makes Exec fail after Prepare in AddImportChanges / Applied.
	if _, err := database.conn.Exec(`CREATE TRIGGER fail_ic BEFORE INSERT ON import_changes BEGIN SELECT RAISE(FAIL, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportChanges(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChanges should fail when trigger rejects insert")
	}
	if err := database.AddImportChangesApplied(1, []ImportChange{{Type: "episode"}}); err == nil {
		t.Error("AddImportChangesApplied should fail when trigger rejects insert")
	}
	if _, err := database.conn.Exec("DROP TRIGGER fail_ic"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec(`CREATE TRIGGER fail_iu BEFORE INSERT ON import_unmatched BEGIN SELECT RAISE(FAIL, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportUnmatched(1, []UnmatchedEntry{{Kind: "series"}}); err == nil {
		t.Error("AddImportUnmatched should fail when trigger rejects insert")
	}

	// Duplicate invitation token / API key.
	if _, err := database.CreateInvitation("a@x", "dup-token", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.CreateInvitation("b@x", "dup-token", time.Now().Add(time.Hour)); err == nil {
		t.Error("duplicate invitation token should fail")
	}
	if _, err := database.CreateAPIKey(uid, "wl_dup", "n", "read"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.CreateAPIKey(uid, "wl_dup", "n2", "read"); err == nil {
		t.Error("duplicate API key should fail")
	}

	// Auth token / password errors for missing users.
	if _, err := database.CreateAuthToken(999999); err == nil {
		t.Error("CreateAuthToken for missing user should fail")
	}
	if err := database.UpdateUserPassword(999999, "newhash"); err == nil {
		t.Error("UpdateUserPassword for missing user should fail")
	}

	// DeleteImportBatch with wrong owner is a no-op.
	batchID, _ := database.CreateImportBatch(uid, "netflix", "f.csv", 1, 1, nil)
	if err := database.DeleteImportBatch(batchID, 999999); err != nil {
		t.Errorf("DeleteImportBatch wrong owner = %v", err)
	}
}

func TestScanErrorBranches(t *testing.T) {
	// shows id corruption.
	database := newTestDB(t)
	uid, _ := database.CreateUser("u", "h")
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "S", TMDBID: 10, Status: "Returning Series"})
	database.FollowShow(uid, showID)
	database.UpsertSeasonEpisodes(showID, 1, 1)
	if _, err := database.conn.Exec("UPDATE shows SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("UPDATE user_shows SET show_id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("UPDATE season_episodes SET show_id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetShowsWithoutTMDB(); err != nil {
		t.Logf("GetShowsWithoutTMDB corrupt id: %v", err)
	}
	if _, err := database.SearchShows("S"); err == nil {
		t.Error("SearchShows should hit scan error")
	}
	if _, err := database.GetUserShowsFiltered(uid, "name", ""); err == nil {
		t.Error("GetUserShowsFiltered should hit scan error")
	}
	if _, err := database.GetFollowedShowsWithTMDB(uid); err == nil {
		t.Error("GetFollowedShowsWithTMDB should hit scan error")
	}
	if _, err := database.GetAllShowsWithTMDB(); err == nil {
		t.Error("GetAllShowsWithTMDB should hit scan error")
	}
	if _, err := database.GetActiveShowsWithTMDB(); err == nil {
		t.Error("GetActiveShowsWithTMDB should hit scan error")
	}
	if _, err := database.GetContinueWatching(uid, 10); err == nil {
		t.Error("GetContinueWatching should hit scan error")
	}

	// shows without tmdb scan error.
	database = newTestDB(t)
	if _, err := database.UpsertShow(models.Show{ExternalID: 2, Name: "NoTMDB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("UPDATE shows SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetShowsWithoutTMDB(); err == nil {
		t.Error("GetShowsWithoutTMDB should hit scan error")
	}

	// movies id corruption.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m", Name: "M", TMDBID: 5})
	database.AddMovieToLibrary(uid, movieID)
	database.MarkMovieWatched(uid, movieID, time.Now())
	if _, err := database.conn.Exec("UPDATE movies SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("UPDATE user_movies SET movie_id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUserMoviesSorted(uid, "name"); err == nil {
		t.Error("GetUserMoviesSorted should hit scan error")
	}
	if _, err := database.conn.Exec("UPDATE user_movies SET watched_at = ''"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUserMoviesUnwatched(uid); err == nil {
		t.Error("GetUserMoviesUnwatched should hit scan error")
	}
	if _, err := database.SearchMovies("M"); err == nil {
		t.Error("SearchMovies should hit scan error")
	}
	if _, err := database.GetAllMoviesWithTMDB(); err == nil {
		t.Error("GetAllMoviesWithTMDB should hit scan error")
	}

	// movies without tmdb scan error.
	database = newTestDB(t)
	if _, err := database.UpsertMovie(models.Movie{ExternalID: "m2", Name: "NoTMDB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.conn.Exec("UPDATE movies SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetMoviesWithoutTMDB(); err == nil {
		t.Error("GetMoviesWithoutTMDB should hit scan error")
	}

	// watch_stats scan error.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	database.UpsertWatchStats(uid, models.WatchStats{Period: "month-2024-01", Count: 1, Runtime: 10})
	if _, err := database.conn.Exec("UPDATE watch_stats SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUserWatchStats(uid); err == nil {
		t.Error("GetUserWatchStats should hit scan error")
	}

	// upcoming_cache scan error.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	showID, _ = database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	database.FollowShow(uid, showID)
	database.UpsertUpcomingCache(showID, "S", "", "E", 1, 1, "2026-01-01", "")
	if _, err := database.conn.Exec("UPDATE upcoming_cache SET season_number = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUpcomingCacheForUser(uid); err == nil {
		t.Error("GetUpcomingCacheForUser should hit scan error")
	}

	// season_episodes scan error.
	database = newTestDB(t)
	showID, _ = database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	database.UpsertSeasonEpisodes(showID, 1, 2)
	if _, err := database.conn.Exec("UPDATE season_episodes SET season_number = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetSeasonEpisodes(showID); err == nil {
		t.Error("GetSeasonEpisodes should hit scan error")
	}

	// episode_details scan error.
	database = newTestDB(t)
	showID, _ = database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "E"})
	if _, err := database.conn.Exec("UPDATE episode_details SET season_number = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetEpisodeDetails(showID); err == nil {
		t.Error("GetEpisodeDetails should hit scan error")
	}

	// invitations scan error.
	database = newTestDB(t)
	database.CreateInvitation("a@x", "tok", time.Now().Add(time.Hour))
	if _, err := database.conn.Exec("UPDATE invitations SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListPendingInvitations(); err == nil {
		t.Error("ListPendingInvitations should hit scan error")
	}

	// api_keys scan error.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	database.CreateAPIKey(uid, "wl_scan", "n", "read")
	if _, err := database.conn.Exec("UPDATE api_keys SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetUserAPIKeys(uid); err == nil {
		t.Error("GetUserAPIKeys should hit scan error")
	}

	// import_batches / import_changes / import_unmatched scan errors.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	batchID, _ := database.CreateImportBatch(uid, "netflix", "f", 1, 1, nil)
	database.AddImportChanges(batchID, []ImportChange{{Type: "episode", TargetID: 1, Title: "T"}})
	if _, err := database.conn.Exec("UPDATE import_changes SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListImportChanges(batchID, 0, 0); err == nil {
		t.Error("ListImportChanges should hit scan error")
	}
	if _, err := database.conn.Exec("UPDATE import_batches SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListImportBatches(uid); err == nil {
		t.Error("ListImportBatches should hit scan error")
	}

	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	batchID, _ = database.CreateImportBatch(uid, "netflix", "f", 1, 1, nil)
	database.AddImportUnmatched(batchID, []UnmatchedEntry{{Kind: "series", NetflixName: "X", Season: 1, NetflixEp: "E", WatchedDate: "2024-01-01"}})
	if _, err := database.conn.Exec("UPDATE import_unmatched SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListUnmatchedEntries(batchID, "X"); err == nil {
		t.Error("ListUnmatchedEntries should hit scan error")
	}
	if _, err := database.conn.Exec("UPDATE import_unmatched SET id = '1', season = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListUnmatchedGroups(batchID); err == nil {
		t.Error("ListUnmatchedGroups should hit scan error")
	}

	// timeline/episode scan errors.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	showID, _ = database.UpsertShow(models.Show{ExternalID: 1, Name: "S"})
	database.FollowShow(uid, showID)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "E", AirDate: "2020-01-01"})
	database.MarkEpisodeWatchedAt(uid, showID, 1, 1, time.Date(2024, 5, 1, 12, 0, 0, 0, time.Local))
	if _, err := database.conn.Exec("UPDATE episodes SET season_number = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetWatchedItemsInRange(uid, "2024-01-01", "2024-12-31"); err == nil {
		t.Error("GetWatchedItemsInRange should hit scan error")
	}
	if _, err := database.GetTimelineItems(uid, "", 10); err == nil {
		t.Error("GetTimelineItems should hit scan error")
	}
	if _, err := database.GetTimelineItemsForRange(uid, "2024-01-01", "2024-12-31"); err == nil {
		t.Error("GetTimelineItemsForRange should hit scan error")
	}
	if _, err := database.FillAiredEpisodes(uid, showID); err != nil {
		t.Errorf("FillAiredEpisodes with corrupt watched row: %v", err)
	}

	// ListAllUsers scan error and DeleteUser batch scan error.
	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	if _, err := database.conn.Exec("UPDATE users SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ListAllUsers(); err == nil {
		t.Error("ListAllUsers should hit scan error")
	}

	database = newTestDB(t)
	uid, _ = database.CreateUser("u", "h")
	batchID, _ = database.CreateImportBatch(uid, "netflix", "f", 1, 1, nil)
	if _, err := database.conn.Exec("UPDATE import_batches SET id = 'abc'"); err != nil {
		t.Fatal(err)
	}
	database.DeleteUser(uid) // exercises import_batches scan failure branch

	// ValidateAuthToken with non-numeric user id.
	database = newTestDB(t)
	col, _ := database.app.FindCollectionByNameOrId("users")
	rec := newUserRecordForTest(col)
	rec.Id = "abc"
	if err := database.app.SaveNoValidate(rec); err == nil {
		if tok, err := rec.NewAuthToken(); err == nil {
			if _, ok := database.ValidateAuthToken(tok); ok {
				t.Error("non-numeric user id token should be rejected")
			}
		}
	}
}
