package pbapp

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	pbauth "ganigeorgiev.com/pocketbase/pocketbase/tools/auth"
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

	// OIDC auto-registration: PocketBase creates the user through its internal
	// record create endpoint (RequestInfoContextOAuth2), which must bypass the
	// regular registration gate when only OIDC sign-up is allowed.
	app.OnRecordAuthWithOAuth2Request("users").BindFunc(func(e *core.RecordAuthWithOAuth2RequestEvent) error {
		if err := prepareOAuth2Auth(e); err != nil {
			return err
		}
		return e.Next()
	})

	app.OnRecordCreateRequest("users").BindFunc(func(e *core.RecordRequestEvent) error {
		if ctx, _ := e.Get(core.RequestEventKeyInfoContext).(string); ctx == core.RequestInfoContextOAuth2 {
			return e.Next()
		}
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

// prepareOAuth2Auth enforces WatchLog's OIDC rules, links existing accounts by
// email, syncs admin status from the configured groups claim and fills a
// fallback username for newly provisioned OIDC users.
func prepareOAuth2Auth(e *core.RecordAuthWithOAuth2RequestEvent) error {
	if e.ProviderName != "oidc" {
		return e.BadRequestError("Unsupported OAuth2 provider", nil)
	}
	if settingValue(e.App, "auth_oidc") != "enabled" {
		return e.BadRequestError("OIDC login is disabled", nil)
	}

	email := oidcEmail(e.OAuth2User)

	// Link existing WatchLog accounts by email even when the IdP doesn't mark
	// the email as verified (PocketBase only auto-links verified emails).
	if e.Record == nil && email != "" {
		if rec, err := findUserByEmail(e.App, email); err == nil && rec != nil {
			e.Record = rec
			e.IsNewRecord = false
		}
	}
	if e.Record != nil {
		if e.Record.GetBool("blocked") {
			return e.BadRequestError("Account blocked", nil)
		}
		// Preserve the existing password on the first OIDC link: PocketBase
		// resets it for unverified records as anti-hijack protection, but here
		// the email has been matched against the IdP account.
		if !e.Record.Verified() && email != "" && strings.EqualFold(e.Record.Email(), email) {
			e.Record.SetVerified(true)
			if err := e.App.SaveNoValidate(e.Record); err != nil {
				return err
			}
		}
	}

	admin := oidcAdminFromGroups(e.App, e.OAuth2User)
	if e.IsNewRecord {
		if e.CreateData == nil {
			e.CreateData = map[string]any{}
		}
		if v, _ := e.CreateData["username"].(string); strings.TrimSpace(v) == "" {
			e.CreateData["username"] = oidcUsername(e.App, e.OAuth2User)
		}
		e.CreateData["is_admin"] = admin
	} else if e.Record != nil {
		wantAdmin := admin || e.Record.Id == "1"
		if e.Record.GetBool("is_admin") != wantAdmin {
			e.Record.Set("is_admin", wantAdmin)
			if err := e.App.SaveNoValidate(e.Record); err != nil {
				return err
			}
		}
	}
	return nil
}

// oidcEmail returns the verified or raw email claim from the OIDC user.
func oidcEmail(user *pbauth.AuthUser) string {
	if user == nil {
		return ""
	}
	if e := strings.TrimSpace(user.Email); e != "" {
		return e
	}
	if raw, ok := user.RawUser["email"].(string); ok {
		return strings.TrimSpace(raw)
	}
	return ""
}

func findUserByEmail(app core.App, email string) (*core.Record, error) {
	var id string
	err := app.NonconcurrentDB().NewQuery("SELECT id FROM users WHERE lower(email) = lower({:email}) LIMIT 1").
		Bind(dbx.Params{"email": email}).Row(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return app.FindRecordById("users", id)
}

// oidcAdminFromGroups reports whether the user's groups claim matches any of
// the configured admin groups (comma-separated setting).
func oidcAdminFromGroups(app core.App, user *pbauth.AuthUser) bool {
	if user == nil {
		return false
	}
	wanted := parseGroupList(settingValue(app, "oidc_admin_groups"))
	if len(wanted) == 0 {
		return false
	}
	claim := strings.TrimSpace(settingValue(app, "oidc_groups_claim"))
	if claim == "" {
		claim = "groups"
	}
	for _, group := range claimStringList(user.RawUser[claim]) {
		if _, ok := wanted[group]; ok {
			return true
		}
	}
	return false
}

func parseGroupList(raw string) map[string]struct{} {
	groups := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		if g := strings.TrimSpace(part); g != "" {
			groups[g] = struct{}{}
		}
	}
	return groups
}

func claimStringList(value any) []string {
	switch v := value.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, s := range v {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case string:
		return strings.FieldsFunc(v, func(r rune) bool {
			return r == ',' || unicode.IsSpace(r)
		})
	default:
		return nil
	}
}

func settingValue(app core.App, key string) string {
	var value string
	_ = app.NonconcurrentDB().NewQuery("SELECT value FROM settings WHERE key = {:key}").
		Bind(dbx.Params{"key": key}).Row(&value)
	return value
}

// oidcUsername picks a unique, non-empty username for a newly provisioned
// OIDC user (the users collection requires it).
func oidcUsername(app core.App, user *pbauth.AuthUser) string {
	var candidates []string
	if user != nil {
		if v := strings.TrimSpace(user.Username); v != "" {
			candidates = append(candidates, v)
		}
		if at := strings.IndexByte(user.Email, '@'); at > 0 {
			candidates = append(candidates, user.Email[:at])
		}
		if v := strings.TrimSpace(user.Name); v != "" {
			candidates = append(candidates, v)
		}
		if v := strings.TrimSpace(user.Id); v != "" {
			candidates = append(candidates, "oidc_"+v)
		}
	}
	if len(candidates) == 0 {
		candidates = append(candidates, "oidc_user")
	}
	for _, raw := range candidates {
		base := sanitizeUsername(raw)
		if base == "" {
			continue
		}
		if !usernameTaken(app, base) {
			return base
		}
		for i := 2; i < 1000; i++ {
			cand := fmt.Sprintf("%s%d", base, i)
			if !usernameTaken(app, cand) {
				return cand
			}
		}
	}
	return "oidc_" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func sanitizeUsername(s string) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), "_")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func usernameTaken(app core.App, username string) bool {
	var exists int
	err := app.NonconcurrentDB().NewQuery("SELECT 1 FROM users WHERE username = {:u} COLLATE NOCASE LIMIT 1").
		Bind(dbx.Params{"u": username}).Row(&exists)
	return err == nil && exists == 1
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
