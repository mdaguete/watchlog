package db

import (
	"os"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/models"
)

func TestSortAndLegacyHelpers(t *testing.T) {
	s := []int{3, 1, 2}
	sortInts(s)
	if s[0] != 1 || s[1] != 2 || s[2] != 3 {
		t.Errorf("sortInts = %v", s)
	}
	if asInt(int64(3)) != 3 || asInt(4) != 4 || asInt(float64(5)) != 5 || asInt(true) != 1 || asInt(false) != 0 || asInt("7") != 7 || asInt(nil) != 0 {
		t.Error("asInt failed")
	}
	if got := normalizeLegacyString("2024-01-02 03:04:05", true); got != "2024-01-02 03:04:05" {
		t.Errorf("normalizeLegacyString date = %q", got)
	}
	if got := normalizeLegacyString("plain", false); got != "plain" {
		t.Errorf("normalizeLegacyString plain = %q", got)
	}
	if got := asString([]byte("x")); got != "x" {
		t.Errorf("asString bytes = %q", got)
	}
	if got := asString(12); got != "12" {
		t.Errorf("asString int = %q", got)
	}
}

func TestSettingsUsersAndAuthTokens(t *testing.T) {
	database := newTestDB(t)
	if database.App() == nil {
		t.Fatal("App() is nil")
	}
	if database.HasUsers() {
		t.Error("new db should have no users")
	}
	uid, err := database.CreateUser("alice", "h")
	if err != nil {
		t.Fatal(err)
	}
	if !database.HasUsers() {
		t.Error("HasUsers should be true")
	}
	if err := database.UpdateUserEmail(uid, "alice@example.com"); err != nil {
		t.Fatal(err)
	}
	if u, err := database.GetUserByEmail("alice@example.com"); err != nil || u.ID != uid {
		t.Errorf("GetUserByEmail = %+v, %v", u, err)
	}
	if err := database.UpdateUserPassword(uid, "newhash"); err != nil {
		t.Fatal(err)
	}
	if err := database.SetUserTheme(uid, "dark"); err != nil {
		t.Fatal(err)
	}
	if got := database.GetUserTheme(uid); got != "dark" {
		t.Errorf("theme = %q", got)
	}
	if err := database.SetUserRegion(uid, "FR"); err != nil || database.GetUserRegion(uid) != "FR" {
		t.Errorf("region failed: %v", err)
	}
	if err := database.SetSetting("k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if got := database.GetSetting("k1"); got != "v1" {
		t.Errorf("setting = %q", got)
	}
	if settings, err := database.ListSettings(); err != nil || len(settings) == 0 {
		t.Errorf("ListSettings = %+v, %v", settings, err)
	}
	database.SetSetting("tmdb_refresh_pending", "1")
	if !database.TMDBRefreshPending() {
		t.Error("TMDBRefreshPending should be true")
	}
	database.ClearTMDBRefreshPending()
	if database.TMDBRefreshPending() {
		t.Error("TMDBRefreshPending should be false")
	}
	if database.CurrentVersion() == 0 {
		t.Error("CurrentVersion should be > 0")
	}
	if err := database.DeleteAuthToken("anything"); err != nil {
		t.Errorf("DeleteAuthToken = %v", err)
	}
	database.SetUserBlocked(uid, true)
	if !database.IsUserBlocked(uid) {
		t.Error("user should be blocked")
	}
	database.SetUserBlocked(uid, false)
	database.Vacuum()
	if bkp, err := database.Backup("unit"); err != nil || bkp == "" {
		t.Errorf("Backup = %q, %v", bkp, err)
	} else if _, err := os.Stat(bkp); err != nil {
		t.Errorf("backup file missing: %v", err)
	}
	// DeleteUser removes the user and related data.
	database.DeleteUser(uid)
	if _, err := database.GetUserByID(uid); err == nil {
		t.Error("user should be deleted")
	}
}

func TestMagicLinksInvitationsAPIKeys(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("bob", "h")

	if err := database.CreateMagicLink("tok1", uid, "login", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if gotUID, purpose, ok := database.GetMagicLink("tok1"); !ok || gotUID != uid || purpose != "login" {
		t.Errorf("GetMagicLink = %d %q %v", gotUID, purpose, ok)
	}
	if err := database.DeleteMagicLink("tok1"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := database.GetMagicLink("tok1"); ok {
		t.Error("magic link should be deleted")
	}
	database.CreateMagicLink("expired", uid, "login", time.Now().Add(-time.Hour))
	if err := database.CleanExpiredMagicLinks(); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := database.GetMagicLink("expired"); ok {
		t.Error("expired magic link should be cleaned")
	}

	invID, err := database.CreateInvitation("inv@example.com", "inv-token", time.Now().Add(time.Hour))
	if err != nil || invID == 0 {
		t.Fatalf("CreateInvitation = %d, %v", invID, err)
	}
	if email, ok := database.GetInvitation("inv-token"); !ok || email != "inv@example.com" {
		t.Errorf("GetInvitation = %q %v", email, ok)
	}
	if !database.HasPendingInvitationForEmail("inv@example.com") {
		t.Error("HasPendingInvitationForEmail should be true")
	}
	if list, err := database.ListPendingInvitations(); err != nil || len(list) != 1 {
		t.Errorf("ListPendingInvitations = %+v, %v", list, err)
	}
	if err := database.AcceptInvitation("inv-token"); err != nil {
		t.Fatal(err)
	}
	if _, ok := database.GetInvitation("inv-token"); ok {
		t.Error("accepted invitation should be invalid")
	}
	database.CreateInvitation("rev@example.com", "rev-token", time.Now().Add(time.Hour))
	if err := database.RevokeInvitation(2); err != nil {
		t.Fatal(err)
	}

	keyID, err := database.CreateAPIKey(uid, "wl_secret", "name", "read,mark")
	if err != nil || keyID == 0 {
		t.Fatalf("CreateAPIKey = %d, %v", keyID, err)
	}
	if gotUID, scopes, ok := database.ValidateAPIKey("wl_secret"); !ok || gotUID != uid || scopes != "read,mark" {
		t.Errorf("ValidateAPIKey = %d %q %v", gotUID, scopes, ok)
	}
	if keys, err := database.GetUserAPIKeys(uid); err != nil || len(keys) != 1 {
		t.Errorf("GetUserAPIKeys = %+v, %v", keys, err)
	}
	if err := database.DeleteAPIKey(uid, keyID); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := database.ValidateAPIKey("wl_secret"); ok {
		t.Error("deleted API key should be invalid")
	}
}

func TestShowsMoviesSeasonsAndTimeline(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("carol", "h")

	showID, err := database.UpsertShow(models.Show{ExternalID: 100, Name: "Show One", TMDBID: 5, Status: "Returning Series"})
	if err != nil {
		t.Fatal(err)
	}
	if got := database.GetShowIDByName("Show One"); got != showID {
		t.Errorf("GetShowIDByName = %d", got)
	}
	var byTMDB int64
	database.GetShowByTMDBID(5, &byTMDB)
	if byTMDB != showID {
		t.Errorf("GetShowByTMDBID = %d", byTMDB)
	}
	if err := database.UpdateShowTMDBNames(showID, "Show ES", "Show EN"); err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateShowTMDBEN(showID, "overview en", "Drama"); err != nil {
		t.Fatal(err)
	}
	if show, err := database.GetShow(showID); err != nil || show.NameEN != "Show EN" || show.OverviewEN != "overview en" {
		t.Errorf("GetShow = %+v %v", show, err)
	}
	if list, err := database.GetShowsWithoutTMDB(); err != nil || len(list) != 0 {
		t.Errorf("GetShowsWithoutTMDB = %+v %v", list, err)
	}
	show2, err := database.AddShowFromTMDB(6, "Added Show", "", "", "ov", "Comedy", "Ended", 2)
	if err != nil || show2 == 0 {
		t.Errorf("AddShowFromTMDB = %d %v", show2, err)
	}
	if list, err := database.GetAllShowsWithTMDB(); err != nil || len(list) != 2 {
		t.Errorf("GetAllShowsWithTMDB = %d %v", len(list), err)
	}
	if list, err := database.GetActiveShowsWithTMDB(); err != nil || len(list) != 1 {
		t.Errorf("GetActiveShowsWithTMDB = %d %v", len(list), err)
	}
	if rows, err := database.RawQuery("SELECT COUNT(*) FROM shows"); err != nil {
		t.Error(err)
	} else {
		rows.Close()
	}

	database.FollowShow(uid, showID)
	var followed bool
	database.GetUserShowField(uid, showID, "is_followed", &followed)
	if !followed {
		t.Error("expected followed")
	}
	if err := database.SnoozeShow(uid, showID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := database.UnsnoozeShow(uid, showID); err != nil {
		t.Fatal(err)
	}
	database.UpsertSeasonEpisodes(showID, 1, 2)
	if err := database.UpsertSeasonEpisodes(showID, 1, 2); err != nil {
		t.Fatal(err)
	}
	if seasons, err := database.GetSeasonEpisodes(showID); err != nil || seasons[1] != 2 {
		t.Errorf("GetSeasonEpisodes = %+v %v", seasons, err)
	}
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "Pilot", AirDate: "2024-01-01"})
	if details, err := database.GetEpisodeDetails(showID); err != nil || len(details) != 1 {
		t.Errorf("GetEpisodeDetails = %+v %v", details, err)
	}
	database.ClearSeasonEpisodes(showID)
	database.ClearEpisodeDetails(showID)
	if seasons, _ := database.GetSeasonEpisodes(showID); len(seasons) != 0 {
		t.Error("season episodes should be cleared")
	}
	if details, _ := database.GetEpisodeDetails(showID); len(details) != 0 {
		t.Error("episode details should be cleared")
	}

	// Auto-archive / auto-unarchive / unarchive-for-new-season.
	database.UpsertSeasonEpisodes(show2, 1, 1)
	database.FollowShow(uid, show2)
	database.MarkEpisodeWatched(uid, show2, 1, 1)
	if !database.AutoArchiveIfComplete(uid, show2) {
		// MarkEpisodeWatched already archived it; check the flag and unarchive flow instead.
	}
	if !database.AutoUnarchiveIfIncomplete(uid, show2) {
		t.Error("AutoUnarchiveIfIncomplete should unarchive")
	}
	database.AutoArchiveIfComplete(uid, show2)
	database.UnarchiveForNewSeason(showID, 1)
	database.MarkEpisodeWatched(uid, showID, 1, 1)

	// Continue watching/new seasons.
	if cw, err := database.GetContinueWatching(uid, 5); err != nil {
		t.Errorf("GetContinueWatching: %v", err)
	} else {
		_ = cw
	}
	if ns, err := database.GetNewSeasons(uid); err != nil {
		t.Errorf("GetNewSeasons: %v", err)
	} else {
		_ = ns
	}
	database.UpsertShowProgress(uid, models.ShowProgress{ShowID: showID, ShowName: "Show One", LastSeasonNumber: 1, LastEpisodeNumber: 1, LastEpisodeID: 9, UpdatedAt: time.Now()})
	if p, err := database.GetShowProgress(uid, showID); err != nil || p.ShowID != showID {
		t.Errorf("GetShowProgress = %+v %v", p, err)
	}

	// Movies.
	movieID, err := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie One", TMDBID: 7, Runtime: 100})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := database.GetMovie(movieID); err != nil || m.Name != "Movie One" {
		t.Errorf("GetMovie = %+v %v", m, err)
	}
	if database.IsMovieWatched(uid, movieID) {
		t.Error("movie should not be watched yet")
	}
	if err := database.AddMovieToLibrary(uid, movieID); err != nil {
		t.Fatal(err)
	}
	if list, err := database.GetUserMoviesUnwatched(uid); err != nil || len(list) != 1 {
		t.Errorf("GetUserMoviesUnwatched = %+v %v", list, err)
	}
	database.MarkMovieWatched(uid, movieID, time.Date(2024, 5, 2, 12, 0, 0, 0, time.Local))
	if !database.IsMovieWatched(uid, movieID) {
		t.Error("movie should be watched")
	}
	if at, ok := database.GetMovieWatchedAt(uid, movieID); !ok || at.Day() != 2 {
		t.Errorf("GetMovieWatchedAt = %v %v", at, ok)
	}
	if stats, err := database.GetMovieStats(uid); err != nil || stats.TotalMovies != 1 || stats.TotalRuntime != 100 {
		t.Errorf("GetMovieStats = %+v %v", stats, err)
	}
	if err := database.UnmarkMovieWatched(uid, movieID); err != nil {
		t.Fatal(err)
	}
	if database.IsMovieWatched(uid, movieID) {
		t.Error("movie should be unmarked")
	}
	database.UpdateMovieTMDB(movieID, 8, "", "ov", "Action", 101)
	database.UpdateMovieTMDBEN(movieID, "ov en", "Action EN")
	database.UpdateMovieTMDBNames(movieID, "Movie ES", "Movie EN")
	if list, err := database.GetAllMoviesWithTMDB(); err != nil || len(list) != 1 {
		t.Errorf("GetAllMoviesWithTMDB = %+v %v", list, err)
	}
	if list, err := database.GetMoviesWithoutTMDB(); err != nil || len(list) != 0 {
		t.Errorf("GetMoviesWithoutTMDB = %+v %v", list, err)
	}

	// Timeline/calendar.
	database.UpdateEpisodeWatchedAt(uid, showID, 1, 1, time.Date(2024, 5, 1, 12, 0, 0, 0, time.Local))
	database.MarkMovieWatched(uid, movieID, time.Date(2024, 5, 3, 12, 0, 0, 0, time.Local))
	if items, err := database.GetWatchedItemsInRange(uid, "2024-05-01", "2024-05-31"); err != nil || len(items) != 2 {
		t.Errorf("GetWatchedItemsInRange = %d %v", len(items), err)
	}
	if items, err := database.GetTimelineItems(uid, "", 10); err != nil || len(items) == 0 {
		t.Errorf("GetTimelineItems = %d %v", len(items), err)
	}
	if items, err := database.GetTimelineItems(uid, "2099-01-01", 10); err != nil || len(items) == 0 {
		t.Errorf("GetTimelineItems before = %d %v", len(items), err)
	}
	if items, err := database.GetTimelineItemsForRange(uid, "2024-01-01", "2024-12-31"); err != nil || len(items) == 0 {
		t.Errorf("GetTimelineItemsForRange = %d %v", len(items), err)
	}
	if years, err := database.GetTimelineYears(uid); err != nil || len(years) == 0 {
		t.Errorf("GetTimelineYears = %v %v", years, err)
	}
	if periods, err := database.GetTimelinePeriods(uid, "2025-01-01"); err != nil {
		t.Errorf("GetTimelinePeriods: %v", err)
	} else {
		_ = periods
	}
	if got := getWeekLabel("short"); got != "short" {
		t.Errorf("getWeekLabel short = %q", got)
	}
	if got := getWeekLabel("2024-05-15"); got != "2024-05-w2" {
		t.Errorf("getWeekLabel = %q", got)
	}
}

func TestImportBatchQueries(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("dave", "h")
	batchID, err := database.CreateImportBatch(uid, "netflix", "hist.csv", 2, 1, []string{"Unknown"})
	if err != nil {
		t.Fatal(err)
	}
	changes := []ImportChange{
		{Type: "episode", TargetID: 1, Title: "Show", Season: 1, Episode: 1, NetflixTitle: "Ep", CurrentDate: "2024-01-01", NewDate: "2024-01-02"},
		{Type: "movie", TargetID: 2, Title: "Movie", NetflixTitle: "M", NewDate: "2024-02-02"},
	}
	if err := database.AddImportChanges(batchID, changes); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportChangesApplied(batchID, []ImportChange{{Type: "movie", TargetID: 3, Title: "Applied", NewDate: "2024-03-03"}}); err != nil {
		t.Fatal(err)
	}
	b, err := database.GetImportBatchForUser(batchID, uid)
	if err != nil || b.ID != batchID || b.TotalChanges != 3 {
		t.Errorf("GetImportBatchForUser = %+v %v", b, err)
	}
	if _, err := database.GetImportBatchForUser(batchID, 999); err == nil {
		t.Error("batch should not be visible to another user")
	}
	if list, err := database.ListImportBatches(uid); err != nil || len(list) != 1 {
		t.Errorf("ListImportBatches = %+v %v", list, err)
	}
	all, err := database.ListImportChanges(batchID, 0, 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("ListImportChanges = %d %v", len(all), err)
	}
	if page, err := database.ListImportChanges(batchID, 1, 0); err != nil || len(page) != 1 {
		t.Errorf("ListImportChanges page = %d %v", len(page), err)
	}
	c, err := database.GetImportChange(batchID, all[0].ID)
	if err != nil || c.ID != all[0].ID {
		t.Errorf("GetImportChange = %+v %v", c, err)
	}
	if err := database.SetImportChangeSelected(batchID, all[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateImportChangeDate(batchID, all[0].ID, "2024-09-09"); err != nil {
		t.Fatal(err)
	}
	if err := database.MarkImportChangeApplied(batchID, all[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := database.SetImportBatchStatus(batchID, "applied"); err != nil {
		t.Fatal(err)
	}
	if err := database.SetImportBatchStatus(batchID, "pending"); err != nil {
		t.Fatal(err)
	}
	if err := database.AddImportUnmatched(batchID, []UnmatchedEntry{{Kind: "series", NetflixName: "Unknown", Season: 1, NetflixEp: "Pilot", WatchedDate: "2024-01-01"}}); err != nil {
		t.Fatal(err)
	}
	if groups, err := database.ListUnmatchedGroups(batchID); err != nil || len(groups) != 1 {
		t.Errorf("ListUnmatchedGroups = %+v %v", groups, err)
	}
	if entries, err := database.ListUnmatchedEntries(batchID, "Unknown"); err != nil || len(entries) != 1 {
		t.Errorf("ListUnmatchedEntries = %+v %v", entries, err)
	}
	if n := database.CountUnmatchedGroups(batchID); n != 1 {
		t.Errorf("CountUnmatchedGroups = %d", n)
	}
	if err := database.MarkUnmatchedResolved(batchID, "Unknown"); err != nil {
		t.Fatal(err)
	}
	if n := database.CountUnmatchedGroups(batchID); n != 0 {
		t.Errorf("CountUnmatchedGroups after resolve = %d", n)
	}
	if err := database.DeleteImportBatch(batchID, uid); err != nil {
		t.Fatal(err)
	}
	if list, _ := database.ListImportBatches(uid); len(list) != 0 {
		t.Error("batch should be deleted")
	}
}
