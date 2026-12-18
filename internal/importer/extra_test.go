package importer

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
)

func timeDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.Local)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestImporterMissingAndEmptyFiles(t *testing.T) {
	database, uid := setupDB(t)
	dir := t.TempDir()
	imp := New(database, dir, uid)
	if imp.LogFunc == nil {
		t.Fatal("New should set default LogFunc")
	}
	imp.logf("default logger")
	// Missing all CSV files: every step should warn and continue.
	if err := imp.ImportAll(); err != nil {
		t.Fatalf("ImportAll empty dir: %v", err)
	}

	// Existing but empty CSV files exercise header read errors.
	for _, name := range []string{
		"followed_tv_show.csv", "user_tv_show_data.csv", "tracking-prod-records.csv",
		"tracking-prod-records-v2.csv", "rewatched_episode.csv", "ratings-live-votes.csv",
		"show_seen_episode_latest.csv", "tracking-prod-count-by-timeframe.csv",
	} {
		writeFixture(t, dir, name, "")
	}
	imp2 := New(database, dir, uid)
	if err := imp2.ImportAll(); err != nil {
		t.Fatalf("ImportAll empty files: %v", err)
	}
}

func TestImporterCSVBranches(t *testing.T) {
	database, uid := setupDB(t)
	dir := t.TempDir()

	writeFixture(t, dir, "followed_tv_show.csv",
		"tv_show_id,tv_show_name,active,archived,created_at\n"+
			"100,Show A,1,0,2024-01-02 03:04:05\n")
	writeFixture(t, dir, "user_tv_show_data.csv",
		"tv_show_id,tv_show_name,nb_episodes_seen,is_favorited,is_followed\n"+
			"100,Show A,2,1,1\n")
	writeFixture(t, dir, "tracking-prod-records.csv",
		"type,entity_type,series_name,series_id,episode_id,season_number,episode_number,runtime,watch_date,created_at,movie_name,uuid,release_date\n"+
			"rating,episode,Show A,100,1001,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,movie,Show A,100,1001,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,episode,,100,1001,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,episode,Show A,0,1001,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,episode,Show A,100,0,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,episode,Show A,100,1002,1,2,2700,bad-date,2024-01-01 00:00:00,,,\n"+
			"watch,movie,,,,,,,,,Movie Long,muuid,2020-05-05T00:00:00Z\n"+
			"watch,movie,,,,,,,,,,muuid2,2020-05-05\n"+
			"watch,movie,,,,,,,,,Movie A,muuid3,2020-05-05\n")
	writeFixture(t, dir, "tracking-prod-records-v2.csv",
		"key,series_name,s_id,episode_id,s_no,ep_no,runtime,created_at\n"+
			"other,Show A,100,1003,1,3,2700,2024-01-04 00:00:00\n"+
			"watch-episode-1,,100,1004,1,4,2700,2024-01-04 00:00:00\n"+
			"watch-episode-2,Show A,0,1005,1,5,2700,2024-01-04 00:00:00\n"+
			"watch-episode-3,Show A,100,1006,1,6,2700,2024-01-04 00:00:00\n")
	writeFixture(t, dir, "rewatched_episode.csv",
		"tv_show_name,episode_id,episode_season_number,episode_number,created_at\n"+
			"Show A,1007,2,1,2024-03-03 00:00:00\n"+
			"Brand New Rewatch Show,1008,1,1,2024-03-04 00:00:00\n")
	writeFixture(t, dir, "ratings-live-votes.csv",
		"movie_name,uuid,vote_key\n"+
			",bad,u-1-8\n"+
			"Movie C,mc,u-1-8\n")
	writeFixture(t, dir, "show_seen_episode_latest.csv",
		"tv_show_id,tv_show_name,episode_id,updated_at\n"+
			"100,Show A,1002,2024-01-05 00:00:00\n")
	writeFixture(t, dir, "tracking-prod-count-by-timeframe.csv",
		"type,count,runtime\n"+
			"month-2024-01,5,9000\n"+
			"month-2024-02,notanint,notanint\n")

	imp := New(database, dir, uid)
	imp.LogFunc = func(string) {}
	if err := imp.ImportAll(); err != nil {
		t.Fatalf("ImportAll: %v", err)
	}
	shows, _ := database.GetUserShowsSorted(uid, "name")
	if len(shows) == 0 {
		t.Fatal("expected imported shows")
	}
}

func TestImportWatchStatsRecalcError(t *testing.T) {
	database, uid := setupDB(t)
	dir := t.TempDir()
	writeFixture(t, dir, "tracking-prod-count-by-timeframe.csv", "type,count,runtime\nmonth-2024-01,5,9000\n")
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
	if err := database.MarkEpisodeWatchedAt(uid, showID, 1, 1, timeDate(2024, 1, 2)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.App().NonconcurrentDB().NewQuery("DROP TABLE watch_stats").Execute(); err != nil {
		t.Fatal(err)
	}
	imp := New(database, dir, uid)
	imp.LogFunc = func(string) {}
	if err := imp.importWatchStats(); err == nil {
		t.Error("expected RecalcWatchStats error when watch_stats is missing")
	}
}

func TestNetflixParseAndAnalyzeEdges(t *testing.T) {
	if _, err := ParseNetflixCSV(failingReader{}); err == nil {
		t.Error("ParseNetflixCSV should propagate reader error")
	}
	entries, err := ParseNetflixCSV(strings.NewReader("Title,Date\n"))
	if err != nil || len(entries) != 0 {
		t.Errorf("header only = %v %v", entries, err)
	}
	csv := `Title,Date
"OnlyOneField"
"BadDate: Temporada 1: Ep","notadate"
"Show: Extra: Ep","1/2/24"
"Show: Temporada 1: Ep","1/2/24"
"Movie","3/4/24"
`
	entries, err = ParseNetflixCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2", entries)
	}
	if entries[0].IsMovie || entries[1].Series != "Movie" || !entries[1].IsMovie {
		t.Errorf("unexpected entries: %+v", entries)
	}

	database, uid := setupDB(t)
	if _, err := AnalyzeNetflix(database, uid, failingReader{}); err == nil {
		t.Error("AnalyzeNetflix should propagate reader error")
	}
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 1, Name: "Ep1"})
	database.UpsertEpisodeDetail(db.EpisodeDetail{ShowID: showID, SeasonNumber: 1, EpisodeNumber: 2, Name: "Ep2"})
	database.MarkEpisodeWatchedAt(uid, showID, 1, 1, timeDate(2024, 1, 1))
	database.MarkEpisodeWatchedAt(uid, showID, 1, 2, timeDate(2024, 1, 1))
	// Movie with no NameES (display falls back to Name), watched with a valid
	// date (same-date branch), plus a movie with corrupt watched_at so
	// GetUserMoviesSorted includes it but parseDBTime yields zero.
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie"})
	database.MarkMovieWatched(uid, movieID, timeDate(2024, 1, 1))
	if _, err := database.App().NonconcurrentDB().NewQuery("UPDATE user_movies SET watched_at = 'garbage' WHERE movie_id = {:m}").Bind(map[string]any{"m": movieID}).Execute(); err != nil {
		t.Fatal(err)
	}
	movie2, _ := database.UpsertMovie(models.Movie{ExternalID: "m2", Name: "SameDate"})
	database.MarkMovieWatched(uid, movie2, timeDate(2024, 1, 1))

	entries = []NetflixEntry{
		{Series: "Unknown Movie", IsMovie: true, Date: timeDate(2024, 1, 1)},
		{Series: "Movie", IsMovie: true, Date: timeDate(2024, 1, 1)},     // cur == ""
		{Series: "SameDate", IsMovie: true, Date: timeDate(2024, 1, 1)},  // same date
		{Series: "Show", Season: 1, EpTitle: "Ep3", Date: timeDate(2024, 1, 1)}, // not watched
		{Series: "Show", Season: 1, EpTitle: "Ep1", Date: timeDate(2024, 1, 1)}, // same date
		{Series: "Show", Season: 1, EpTitle: "Ep2", Date: timeDate(2024, 1, 2)},
	}
	res := Analyze(database, uid, entries)
	if res.Entries != len(entries) {
		t.Errorf("Entries = %d", res.Entries)
	}
	// Rewatch dedup with older first then newer should keep first change.
	rewatch := Analyze(database, uid, []NetflixEntry{
		{Series: "Show", Season: 1, EpTitle: "Ep1", Date: timeDate(2024, 2, 1)},
		{Series: "Show", Season: 1, EpTitle: "Ep1", Date: timeDate(2024, 2, 5)},
	})
	if len(rewatch.Changes) == 0 {
		t.Error("expected rewatch change")
	}

	// MatchSeriesEpisodes ignores movie entries and rewrites.
	matches := MatchSeriesEpisodes(database, showID, []NetflixEntry{
		{Series: "Movie", IsMovie: true, Date: timeDate(2024, 1, 1)},
		{Series: "Show", Season: 1, EpTitle: "Ep1", Date: timeDate(2024, 1, 2)},
		{Series: "Show", Season: 1, EpTitle: "Ep1", Date: timeDate(2024, 1, 1)},
	})
	if len(matches) != 1 || matches[0].Date.Day() != 1 {
		t.Errorf("matches = %+v", matches)
	}
}
