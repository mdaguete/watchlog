package db

import (
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/models"
)

func TestContinueWatchingAndNewSeasons(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("cw", "h")

	// Continue watching with episode detail.
	showContinue, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Continue", Status: "Returning Series"})
	database.FollowShow(uid, showContinue)
	database.UpsertSeasonEpisodes(showContinue, 1, 2)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showContinue, SeasonNumber: 1, EpisodeNumber: 2, Name: "Ep2", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, showContinue, 1, 1)

	// Continue watching with no episode detail (fallback name).
	showNoDetail, _ := database.UpsertShow(models.Show{ExternalID: 2, Name: "NoDetail", Status: "Returning Series"})
	database.FollowShow(uid, showNoDetail)
	database.UpsertSeasonEpisodes(showNoDetail, 1, 1)

	// Future episode is skipped.
	showFuture, _ := database.UpsertShow(models.Show{ExternalID: 3, Name: "Future", Status: "Returning Series"})
	database.FollowShow(uid, showFuture)
	database.UpsertSeasonEpisodes(showFuture, 1, 1)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showFuture, SeasonNumber: 1, EpisodeNumber: 1, Name: "FutureEp", AirDate: "2999-01-01"})

	// New season: season 1 completed, season 2 available.
	showNew, _ := database.UpsertShow(models.Show{ExternalID: 4, Name: "NewSeason", Status: "Returning Series"})
	database.FollowShow(uid, showNew)
	database.UpsertSeasonEpisodes(showNew, 1, 1)
	database.UpsertSeasonEpisodes(showNew, 2, 1)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showNew, SeasonNumber: 1, EpisodeNumber: 1, Name: "S1E1", AirDate: "2020-01-01"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showNew, SeasonNumber: 2, EpisodeNumber: 1, Name: "S2E1", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, showNew, 1, 1)

	// Fully watched show is excluded.
	showDone, _ := database.UpsertShow(models.Show{ExternalID: 5, Name: "Done", Status: "Ended"})
	database.FollowShow(uid, showDone)
	database.UpsertSeasonEpisodes(showDone, 1, 1)
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: showDone, SeasonNumber: 1, EpisodeNumber: 1, Name: "DoneEp", AirDate: "2020-01-01"})
	database.MarkEpisodeWatched(uid, showDone, 1, 1)

	// Show without season data is skipped.
	showNoSeasons, _ := database.UpsertShow(models.Show{ExternalID: 6, Name: "NoSeasons", Status: "Returning Series"})
	database.FollowShow(uid, showNoSeasons)

	// Snoozed and archived/not-followed shows are excluded.
	showSnoozed, _ := database.UpsertShow(models.Show{ExternalID: 7, Name: "Snoozed", Status: "Returning Series"})
	database.FollowShow(uid, showSnoozed)
	database.UpsertSeasonEpisodes(showSnoozed, 1, 1)
	database.SnoozeShow(uid, showSnoozed, time.Now().Add(time.Hour))

	showArchived, _ := database.UpsertShow(models.Show{ExternalID: 8, Name: "Archived", Status: "Returning Series"})
	database.FollowShow(uid, showArchived)
	database.UpsertSeasonEpisodes(showArchived, 1, 1)
	database.ToggleUserShowArchive(uid, showArchived)

	showNotFollowed, _ := database.UpsertShow(models.Show{ExternalID: 9, Name: "NotFollowed", Status: "Returning Series"})
	database.UpsertSeasonEpisodes(showNotFollowed, 1, 1)
	database.UpsertUserShow(uid, showNotFollowed, false, false, false, 0, time.Now())

	items, err := database.GetContinueWatching(uid, 10)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]ContinueWatchingItem{}
	for _, it := range items {
		byID[it.ShowID] = it
	}
	if len(items) != 2 {
		t.Errorf("continue watching len = %d, want 2: %+v", len(items), items)
	}
	if it, ok := byID[showContinue]; !ok || it.SeasonNumber != 1 || it.EpisodeNumber != 2 || it.EpName != "Ep2" {
		t.Errorf("continue item = %+v ok=%v", it, ok)
	}
	if it, ok := byID[showNoDetail]; !ok || it.EpName != "S01E01" {
		t.Errorf("fallback item = %+v ok=%v", it, ok)
	}

	// Pagination and limit branches.
	if one, err := database.GetContinueWatching(uid, 1); err != nil || len(one) != 1 {
		t.Errorf("limit 1 = %d %v", len(one), err)
	}
	if one, err := database.GetContinueWatching(uid, 1, 1); err != nil || len(one) != 1 {
		t.Errorf("offset 1 = %d %v", len(one), err)
	}
	if none, err := database.GetContinueWatching(uid, 0); err != nil || len(none) != 0 {
		t.Errorf("limit 0 = %d %v", len(none), err)
	}
	if none, err := database.GetContinueWatching(uid, 10, 5); err != nil || len(none) != 0 {
		t.Errorf("large offset = %d %v", len(none), err)
	}

	newSeasons, err := database.GetNewSeasons(uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(newSeasons) != 1 || newSeasons[0].ShowID != showNew || newSeasons[0].SeasonNumber != 2 {
		t.Errorf("new seasons = %+v", newSeasons)
	}
}

func TestUserShowsFiltersAutoArchiveAndHelpers(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("filters", "h")

	// Favorites/archived/watching/completed filter branches.
	show1, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Watching", Status: "Returning Series"})
	show2, _ := database.UpsertShow(models.Show{ExternalID: 2, Name: "Completed", Status: "Returning Series"})
	show3, _ := database.UpsertShow(models.Show{ExternalID: 3, Name: "Archived", Status: "Returning Series"})
	show4, _ := database.UpsertShow(models.Show{ExternalID: 4, Name: "UnknownCount", Status: "Returning Series"})
	database.UpsertSeasonEpisodes(show1, 1, 2)
	database.UpsertSeasonEpisodes(show2, 1, 1)
	database.UpsertSeasonEpisodes(show3, 1, 1)
	database.UpsertUserShow(uid, show1, true, true, false, 1, time.Now())
	database.UpsertUserShow(uid, show2, true, false, false, 1, time.Now())
	database.UpsertUserShow(uid, show3, true, false, true, 1, time.Now())
	database.UpsertUserShow(uid, show4, true, false, false, 0, time.Now())

	if got, _ := database.GetUserShowsFiltered(uid, "name", "favorites"); len(got) != 1 || got[0].ID != show1 {
		t.Errorf("favorites = %+v", got)
	}
	if got, _ := database.GetUserShowsFiltered(uid, "name", "archived"); len(got) != 1 || got[0].ID != show3 {
		t.Errorf("archived = %+v", got)
	}
	if got, _ := database.GetUserShowsFiltered(uid, "name", "watching"); len(got) != 2 {
		t.Errorf("watching = %+v", got)
	}
	if got, _ := database.GetUserShowsFiltered(uid, "name", "completed"); len(got) != 1 || got[0].ID != show2 {
		t.Errorf("completed = %+v", got)
	}

	// AutoArchiveIfComplete false branches.
	if database.AutoArchiveIfComplete(uid, show1) {
		t.Error("non-ended show should not auto-archive")
	}
	endedNoSeasons, _ := database.UpsertShow(models.Show{ExternalID: 5, Name: "EndedNoSeasons", Status: "Ended"})
	if database.AutoArchiveIfComplete(uid, endedNoSeasons) {
		t.Error("ended show with no episodes should not auto-archive")
	}
	endedIncomplete, _ := database.UpsertShow(models.Show{ExternalID: 6, Name: "EndedIncomplete", Status: "Ended"})
	database.UpsertSeasonEpisodes(endedIncomplete, 1, 2)
	database.FollowShow(uid, endedIncomplete)
	database.MarkEpisodeWatched(uid, endedIncomplete, 1, 1)
	if database.AutoArchiveIfComplete(uid, endedIncomplete) {
		t.Error("incomplete show should not auto-archive")
	}
	// AutoUnarchiveIfIncomplete false branches.
	if database.AutoUnarchiveIfIncomplete(uid, endedIncomplete) {
		t.Error("non-archived show should not auto-unarchive")
	}
	database.ToggleUserShowArchive(uid, show1)
	if database.AutoUnarchiveIfIncomplete(uid, show1) {
		t.Error("non-ended archived show should not auto-unarchive")
	}
	// UnarchiveForNewSeason ignores non-returning shows.
	database.UnarchiveForNewSeason(endedNoSeasons, 5)

	// GetUserTheme fallback, watchedText/parseDBTime/decodeProviders helpers.
	if got := database.GetUserTheme(99999); got != "system" {
		t.Errorf("theme fallback = %q", got)
	}
	if got := watchedText(time.Time{}); got != "" {
		t.Errorf("watchedText zero = %q", got)
	}
	if got := parseDBTime("not-a-time"); !got.IsZero() {
		t.Errorf("parseDBTime bad = %v", got)
	}
	if got := decodeProviders("not json"); got != nil {
		t.Errorf("decodeProviders bad = %+v", got)
	}
	if _, ok := database.GetMovieWatchedAt(uid, 9999); ok {
		t.Error("missing movie should not be watched")
	}

	// setRecordPassword empty branch.
	_, _ = database.CreateUser("emptyhash", "")

	// FillAiredEpisodes skip branches: empty, invalid, and future air dates.
	fillShow, _ := database.UpsertShow(models.Show{ExternalID: 20, Name: "Fill"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: fillShow, SeasonNumber: 1, EpisodeNumber: 1, Name: "NoDate"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: fillShow, SeasonNumber: 1, EpisodeNumber: 2, Name: "BadDate", AirDate: "invalid"})
	database.UpsertEpisodeDetail(EpisodeDetail{ShowID: fillShow, SeasonNumber: 1, EpisodeNumber: 3, Name: "FutureDate", AirDate: "2999-01-01"})
	if n, err := database.FillAiredEpisodes(uid, fillShow); err != nil || n != 0 {
		t.Errorf("FillAiredEpisodes skipped = %d %v", n, err)
	}

	// DeleteUser with import batches and nonexistent user.
	batchUser, _ := database.CreateUser("batchdel", "h")
	batchID, _ := database.CreateImportBatch(batchUser, "netflix", "f.csv", 1, 1, nil)
	database.AddImportChanges(batchID, []ImportChange{{Type: "episode", TargetID: 1, Title: "T"}})
	database.DeleteUser(batchUser)
	database.DeleteUser(999999)

	// Import batch helper branches.
	if err := database.AddImportChangesApplied(1, nil); err != nil {
		t.Errorf("AddImportChangesApplied empty = %v", err)
	}
	if got := seasonsLabel(0, 3); got != "T3" {
		t.Errorf("seasonsLabel(0,3) = %q", got)
	}
	if got := sampleTitles("", 3); got != "" {
		t.Errorf("sampleTitles empty = %q", got)
	}
	if got := sampleTitles("a|b|c|d", 2); got != "a, b" {
		t.Errorf("sampleTitles limit = %q", got)
	}
	if got := sampleTitles(" | |a|a", 3); got != "a" {
		t.Errorf("sampleTitles dedupe = %q", got)
	}

	// Backup edge cases.
	if _, err := (&DB{}).Backup("x"); err == nil {
		t.Error("Backup with nil app should error")
	}
	if path, err := database.Backup(""); err != nil || path == "" {
		t.Errorf("Backup empty label = %q %v", path, err)
	}
	if path, err := database.Backup("a b!"); err != nil || path == "" {
		t.Errorf("Backup sanitized label = %q %v", path, err)
	}

	// Close on an owned app.
	owned := newTestDB(t)
	owned.ownsApp = true
	if err := owned.Close(); err != nil {
		t.Errorf("owned Close = %v", err)
	}
}

func TestTimelinePeriodsAllGroupings(t *testing.T) {
	database := newTestDB(t)
	uid, _ := database.CreateUser("timeline", "h")
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Timeline"})

	dates := []time.Time{
		time.Date(2020, 2, 26, 12, 0, 0, 0, time.Local),
		time.Date(2020, 2, 19, 12, 0, 0, 0, time.Local),
		time.Date(2020, 2, 12, 12, 0, 0, 0, time.Local),
		time.Date(2020, 2, 5, 12, 0, 0, 0, time.Local),
		time.Date(2020, 1, 29, 12, 0, 0, 0, time.Local),
		time.Date(2020, 1, 22, 12, 0, 0, 0, time.Local),
		time.Date(2020, 1, 15, 12, 0, 0, 0, time.Local),
		time.Date(2020, 1, 8, 12, 0, 0, 0, time.Local),
		time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local),
		time.Date(2019, 12, 20, 12, 0, 0, 0, time.Local),
		time.Date(2019, 12, 5, 12, 0, 0, 0, time.Local),
		time.Date(2019, 11, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 10, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 9, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 8, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 7, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 6, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 5, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 4, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 3, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 2, 15, 12, 0, 0, 0, time.Local),
		time.Date(2019, 1, 15, 12, 0, 0, 0, time.Local),
		time.Date(2018, 12, 15, 12, 0, 0, 0, time.Local),
		time.Date(2018, 10, 15, 12, 0, 0, 0, time.Local),
		time.Date(2017, 6, 15, 12, 0, 0, 0, time.Local),
	}
	for i, d := range dates {
		if err := database.MarkEpisodeWatchedAt(uid, showID, 1, i+1, d); err != nil {
			t.Fatal(err)
		}
	}
	periods, err := database.GetTimelinePeriods(uid, "2099-01-01")
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]bool{}
	for _, p := range periods {
		types[p.Type] = true
	}
	if !types["week"] || !types["month"] || !types["year"] {
		t.Errorf("expected week/month/year periods, got %+v", periods)
	}
	// No older activity returns nil.
	if empty, err := database.GetTimelinePeriods(uid, "1900-01-01"); err != nil || empty != nil {
		t.Errorf("no older periods = %+v %v", empty, err)
	}
}
