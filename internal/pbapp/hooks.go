package pbapp

import (
	"fmt"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// registerHooks binds PocketBase record hooks that enforce WatchLog's business
// rules natively when records are written through PocketBase's record API
// (admin dashboard, REST API or the SPA JS SDK). Existing SQL-based handlers
// continue to work unchanged because raw SQL does not trigger these hooks.
func registerHooks(app core.App) {
	// Backups uploaded to PocketBase's app filesystem live under
	// storage/backups when local storage is used; exclude that directory from
	// backup zips to avoid recursively embedding previous backups.
	app.OnBackupCreate().BindFunc(func(e *core.BackupEvent) error {
		e.Exclude = append(e.Exclude, "storage/backups")
		return e.Next()
	})
	app.OnRecordAuthWithPasswordRequest("users").BindFunc(func(e *core.RecordAuthWithPasswordRequestEvent) error {
		if e.Record != nil {
			if e.Record.GetBool("blocked") {
				return e.BadRequestError("Account blocked", nil)
			}
			if settingValue(e.App, "auth_password") == "disabled" {
				return e.BadRequestError("Password login is disabled", nil)
			}
		}
		return e.Next()
	})

	app.OnRecordAuthRequest("users").BindFunc(func(e *core.RecordAuthRequestEvent) error {
		if e.Record != nil && e.Record.GetBool("blocked") {
			return e.BadRequestError("Account blocked", nil)
		}
		return e.Next()
	})

	app.OnRecordCreateRequest("users").BindFunc(func(e *core.RecordRequestEvent) error {
		if settingValue(e.App, "auth_registration") == "disabled" {
			return e.BadRequestError("Registration is disabled", nil)
		}
		return e.Next()
	})

	app.OnRecordCreate("users").BindFunc(func(e *core.RecordEvent) error {
		rec := e.Record
		if rec.GetString("lang") == "" {
			rec.Set("lang", "es")
		}
		if rec.GetString("theme") == "" {
			rec.Set("theme", "system")
		}
		rec.Set("blocked", false)
		if rec.Id == "" {
			var next int64
			if err := e.App.NonconcurrentDB().NewQuery("SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM users").Row(&next); err == nil {
				rec.Id = strconv.FormatInt(next, 10)
			}
		}
		return e.Next()
	})

	app.OnRecordAfterCreateSuccess("episodes").BindFunc(func(e *core.RecordEvent) error {
		if err := onEpisodeCreated(e.App, e.Record.GetString("user_id"), e.Record.GetString("show_id")); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("episodes").BindFunc(func(e *core.RecordEvent) error {
		if err := onEpisodeDeleted(e.App, e.Record.GetString("user_id"), e.Record.GetString("show_id")); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("episodes").BindFunc(func(e *core.RecordEvent) error {
		if err := syncStats(e.App, e.Record.GetString("user_id")); err != nil {
			return err
		}
		return e.Next()
	})

	for _, event := range []string{"create", "update", "delete"} {
		event := event
		switch event {
		case "create":
			app.OnRecordAfterCreateSuccess("user_movies").BindFunc(func(e *core.RecordEvent) error {
				if err := syncStats(e.App, e.Record.GetString("user_id")); err != nil {
					return err
				}
				return e.Next()
			})
		case "update":
			app.OnRecordAfterUpdateSuccess("user_movies").BindFunc(func(e *core.RecordEvent) error {
				if err := syncStats(e.App, e.Record.GetString("user_id")); err != nil {
					return err
				}
				return e.Next()
			})
		case "delete":
			app.OnRecordAfterDeleteSuccess("user_movies").BindFunc(func(e *core.RecordEvent) error {
				if err := syncStats(e.App, e.Record.GetString("user_id")); err != nil {
					return err
				}
				return e.Next()
			})
		}
	}
}

func settingValue(app core.App, key string) string {
	var value string
	_ = app.NonconcurrentDB().NewQuery("SELECT value FROM settings WHERE key = {:key}").
		Bind(dbx.Params{"key": key}).Row(&value)
	return value
}

func nowText() string { return time.Now().Format("2006-01-02 15:04:05") }

func onEpisodeCreated(app core.App, userID, showID string) error {
	if userID == "" || showID == "" {
		return nil
	}
	now := nowText()
	if _, err := app.NonconcurrentDB().NewQuery(`UPDATE user_shows
		SET episodes_seen = episodes_seen + 1, updated_at = {:now}, snoozed_until = ''
		WHERE user_id = {:user} AND show_id = {:show}`).
		Bind(dbx.Params{"now": now, "user": userID, "show": showID}).Execute(); err != nil {
		return fmt.Errorf("update user_shows after episode create: %w", err)
	}
	// Auto-archive completed ended/canceled shows (same rule as db.AutoArchiveIfComplete).
	var status string
	_ = app.NonconcurrentDB().NewQuery("SELECT status FROM shows WHERE id = {:show}").
		Bind(dbx.Params{"show": showID}).Row(&status)
	if status == "Ended" || status == "Canceled" {
		var total, watched int
		_ = app.NonconcurrentDB().NewQuery("SELECT COALESCE(SUM(episode_count),0) FROM season_episodes WHERE show_id = {:show}").
			Bind(dbx.Params{"show": showID}).Row(&total)
		_ = app.NonconcurrentDB().NewQuery("SELECT COUNT(*) FROM episodes WHERE user_id = {:user} AND show_id = {:show}").
			Bind(dbx.Params{"user": userID, "show": showID}).Row(&watched)
		if total > 0 && watched >= total {
			_, _ = app.NonconcurrentDB().NewQuery("UPDATE user_shows SET is_archived = 1, updated_at = {:now} WHERE user_id = {:user} AND show_id = {:show}").
				Bind(dbx.Params{"now": now, "user": userID, "show": showID}).Execute()
		}
	}
	return syncStats(app, userID)
}

func onEpisodeDeleted(app core.App, userID, showID string) error {
	if userID == "" || showID == "" {
		return nil
	}
	now := nowText()
	if _, err := app.NonconcurrentDB().NewQuery(`UPDATE user_shows
		SET episodes_seen = MAX(episodes_seen - 1, 0), updated_at = {:now}
		WHERE user_id = {:user} AND show_id = {:show}`).
		Bind(dbx.Params{"now": now, "user": userID, "show": showID}).Execute(); err != nil {
		return fmt.Errorf("update user_shows after episode delete: %w", err)
	}
	var status string
	_ = app.NonconcurrentDB().NewQuery("SELECT status FROM shows WHERE id = {:show}").
		Bind(dbx.Params{"show": showID}).Row(&status)
	if status == "Ended" || status == "Canceled" {
		_, _ = app.NonconcurrentDB().NewQuery("UPDATE user_shows SET is_archived = 0, updated_at = {:now} WHERE user_id = {:user} AND show_id = {:show} AND is_archived = 1").
			Bind(dbx.Params{"now": now, "user": userID, "show": showID}).Execute()
	}
	return syncStats(app, userID)
}

// syncStats mirrors db.SyncWatchStatsFromDB so episodes/movies written through
// the PocketBase SDK keep the monthly watch statistics in sync.
func syncStats(app core.App, userID string) error {
	if userID == "" {
		return nil
	}
	q := app.NonconcurrentDB()
	_, _ = q.NewQuery(`DELETE FROM watch_stats WHERE user_id = {:user} AND period LIKE 'month-%' AND period NOT GLOB 'month-[0-9][0-9][0-9][0-9]-*'`).
		Bind(dbx.Params{"user": userID}).Execute()

	type stat struct {
		Period  string `db:"period"`
		Count   int    `db:"cnt"`
		Runtime int    `db:"rt"`
	}
	var stats []stat
	err := q.NewQuery(`
		SELECT period, SUM(c) AS cnt, SUM(rt) AS rt FROM (
			SELECT 'month-' || substr(watched_at, 1, 7) AS period, COUNT(*) AS c, COALESCE(SUM(runtime), 0) AS rt
			FROM episodes
			WHERE user_id = {:user} AND watched_at != '' AND substr(watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
			GROUP BY substr(watched_at, 1, 7)
			UNION ALL
			SELECT 'month-' || substr(um.watched_at, 1, 7) AS period, COUNT(*) AS c, COALESCE(SUM(m.runtime), 0) AS rt
			FROM user_movies um JOIN movies m ON m.id = um.movie_id
			WHERE um.user_id = {:user} AND um.watched_at != '' AND substr(um.watched_at, 1, 4) GLOB '[0-9][0-9][0-9][0-9]'
			GROUP BY substr(um.watched_at, 1, 7)
		) GROUP BY period`).Bind(dbx.Params{"user": userID}).All(&stats)
	if err != nil {
		return err
	}
	for _, s := range stats {
		if _, err := q.NewQuery(`
			INSERT INTO watch_stats (id, user_id, period, count, runtime)
			VALUES ((SELECT COALESCE(MAX(CAST(id AS INTEGER)),0)+1 FROM watch_stats), {:user}, {:period}, {:count}, {:runtime})
			ON CONFLICT(user_id, period) DO UPDATE SET
				count = MAX(count, excluded.count),
				runtime = MAX(runtime, excluded.runtime)`).
			Bind(dbx.Params{"user": userID, "period": s.Period, "count": s.Count, "runtime": s.Runtime}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
