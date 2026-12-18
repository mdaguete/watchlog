package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/models"
)

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestImportAllWithFixtures(t *testing.T) {
	f, err := os.CreateTemp("", "wl-import-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())
	database, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	hash, _ := auth.HashPassword("pass1234")
	uid, _ := database.CreateUser("importer", hash)

	dir := t.TempDir()
	writeFixture(t, dir, "followed_tv_show.csv", "tv_show_id,tv_show_name,active,archived,created_at\n100,Show A,1,0,2024-01-02 03:04:05\n")
	writeFixture(t, dir, "user_tv_show_data.csv", "tv_show_id,tv_show_name,nb_episodes_seen,is_favorited,is_followed\n100,Show A,2,1,1\n")
	writeFixture(t, dir, "tracking-prod-records.csv",
		"type,entity_type,series_name,series_id,episode_id,season_number,episode_number,runtime,watch_date,created_at,movie_name,uuid,release_date\n"+
			"watch,episode,Show A,100,1001,1,1,2700,1700000000,2024-01-01 00:00:00,,,\n"+
			"watch,movie,,,,,,,2024-02-02 10:00:00,Movie A,muuid,2020-05-05\n"+
			"rating,movie,,,,,,,,,,Movie B,muuid2,\n")
	writeFixture(t, dir, "tracking-prod-records-v2.csv",
		"key,series_name,s_id,episode_id,s_no,ep_no,runtime,created_at\n"+
			"watch-episode-1,Show A,100,1002,1,2,2700,2024-01-03 00:00:00\n"+
			"other,Show A,100,1003,1,3,2700,2024-01-04 00:00:00\n")
	writeFixture(t, dir, "rewatched_episode.csv", "tv_show_name,episode_id,episode_season_number,episode_number,created_at\nShow A,1004,2,1,2024-03-03 00:00:00\n")
	writeFixture(t, dir, "ratings-live-votes.csv", "movie_name,uuid,vote_key\nMovie C,mc,u-1-8\n")
	writeFixture(t, dir, "show_seen_episode_latest.csv", "tv_show_id,tv_show_name,episode_id,updated_at\n100,Show A,1002,2024-01-05 00:00:00\n")
	writeFixture(t, dir, "tracking-prod-count-by-timeframe.csv", "type,count,runtime\nmonth-2024-01,5,9000\n")

	imp := New(database, dir, uid)
	var logs []string
	imp.LogFunc = func(s string) { logs = append(logs, s) }
	if err := imp.ImportAll(); err != nil {
		t.Fatalf("ImportAll: %v", err)
	}
	if len(logs) == 0 {
		t.Error("expected import logs")
	}
	shows, _ := database.GetUserShowsSorted(uid, "name")
	if len(shows) != 1 || shows[0].Name != "Show A" || !shows[0].IsFavorited {
		t.Errorf("shows = %+v", shows)
	}
	eps, _ := database.GetEpisodesByShow(uid, shows[0].ID)
	if len(eps) < 3 {
		t.Errorf("episodes imported = %d, want >=3", len(eps))
	}
	movies, _ := database.GetUserMoviesSorted(uid, "name")
	unwatched, _ := database.GetUserMoviesUnwatched(uid)
	if len(movies)+len(unwatched) < 2 {
		t.Errorf("movies imported = %d watched + %d unwatched, want >=2", len(movies), len(unwatched))
	}
	stats, _ := database.GetUserWatchStats(uid)
	if len(stats) == 0 {
		t.Error("watch stats not imported")
	}
	progress, err := database.GetShowProgress(uid, shows[0].ID)
	if err != nil || progress.ShowID == 0 {
		t.Errorf("show progress = %+v, %v", progress, err)
	}
}

func TestHelpersAndFormatRuntime(t *testing.T) {
	if got := FormatRuntime(30); got != "30m" {
		t.Errorf("FormatRuntime(30) = %q", got)
	}
	if got := FormatRuntime(90); got != "1h 30m" {
		t.Errorf("FormatRuntime(90) = %q", got)
	}
	if got := FormatRuntime(1500); got != "1d 1h" {
		t.Errorf("FormatRuntime(1500) = %q", got)
	}
	if got := extractRating("uuid-1-7"); got != 7 {
		t.Errorf("extractRating = %d", got)
	}
	if got := extractRating("invalid"); got != 0 {
		t.Errorf("extractRating invalid = %d", got)
	}
	if got := parseTime(""); !got.IsZero() {
		t.Errorf("parseTime empty = %v", got)
	}
	if got := parseTime("2024-01-02"); got.Year() != 2024 {
		t.Errorf("parseTime date = %v", got)
	}
	if got := parseTime("bad"); !got.IsZero() {
		t.Errorf("parseTime bad = %v", got)
	}
	idx := indexHeader([]string{" a ", "b"})
	if getField([]string{"x", "y"}, idx, "a") != "x" || getField([]string{"x"}, idx, "missing") != "" {
		t.Error("getField/indexHeader failed")
	}
	if got, err := parseNetflixDate("1/2/24"); err != nil || got.Year() != 2024 || got.Month() != 1 || got.Day() != 2 {
		t.Errorf("parseNetflixDate = %v, %v", got, err)
	}
	if _, err := parseNetflixDate("bad"); err == nil {
		t.Error("parseNetflixDate invalid should fail")
	}
	if _, err := parseNetflixDate("13/40/2024"); err == nil {
		t.Error("parseNetflixDate out of range should fail")
	}
	if got := normalizeTitle("  Hello, World!  "); got != "hello world" {
		t.Errorf("normalizeTitle = %q", got)
	}
}

func TestApplyNetflixChange(t *testing.T) {
	f, _ := os.CreateTemp("", "wl-apply-*.db")
	f.Close()
	defer os.Remove(f.Name())
	database, _ := db.New(f.Name())
	defer database.Close()
	hash, _ := auth.HashPassword("pass1234")
	uid, _ := database.CreateUser("apply", hash)
	showID, _ := database.UpsertShow(models.Show{ExternalID: 1, Name: "Show"})
	database.MarkEpisodeWatched(uid, showID, 1, 1)
	if err := ApplyNetflixChange(database, uid, NetflixChange{Type: "episode", ID: showID, Season: 1, Episode: 1, NewDate: "2024-04-05"}); err != nil {
		t.Fatalf("ApplyNetflixChange episode: %v", err)
	}
	if got := database.GetEpisodeWatchedAt(uid, showID, 1, 1); got != "2024-04-05 12:00:00" {
		t.Errorf("episode date = %q", got)
	}
	movieID, _ := database.UpsertMovie(models.Movie{ExternalID: "m1", Name: "Movie"})
	if err := ApplyNetflixChange(database, uid, NetflixChange{Type: "movie", ID: movieID, NewDate: "2024-04-06"}); err != nil {
		t.Fatalf("ApplyNetflixChange movie: %v", err)
	}
	at, ok := database.GetMovieWatchedAt(uid, movieID)
	if !ok || at.Day() != 6 {
		t.Errorf("movie watched at = %v ok=%v", at, ok)
	}
	if err := ApplyNetflixChange(database, uid, NetflixChange{Type: "episode", ID: showID, Season: 1, Episode: 1, NewDate: "bad"}); err == nil {
		t.Error("expected error for invalid date")
	}
}
