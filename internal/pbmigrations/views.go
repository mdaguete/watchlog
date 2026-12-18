package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Native PocketBase view collections for dashboard aggregates and the watch
// timeline/calendar. The SPA queries these directly with the JS SDK.
func init() {
	core.AppMigrations.Register(upViews, downViews, "1750000002_views.go")
}

const dashboardStatsQuery = `
SELECT
	u.id AS id,
	CAST(u.id AS TEXT) AS user_id,
	CAST((SELECT COUNT(*) FROM user_shows us WHERE us.user_id = u.id) AS INTEGER) AS total_shows,
	CAST((SELECT COUNT(*) FROM user_shows us WHERE us.user_id = u.id AND us.is_followed = 1) AS INTEGER) AS followed_shows,
	CAST((SELECT COUNT(*) FROM episodes e WHERE e.user_id = u.id) AS INTEGER) AS total_episodes,
	CAST((SELECT COUNT(*) FROM user_movies um WHERE um.user_id = u.id) AS INTEGER) AS total_movies,
	CAST((SELECT COALESCE(SUM(ws.runtime), 0) FROM watch_stats ws WHERE ws.user_id = u.id) AS INTEGER) AS total_runtime
FROM users u
`

const timelineItemsQuery = `
SELECT
	CAST(items.id AS TEXT) AS id,
	CAST(items.user_id AS TEXT) AS user_id,
	CAST(items.type AS TEXT) AS type,
	CAST(items.show_id AS INTEGER) AS show_id,
	CAST(items.show_name AS TEXT) AS show_name,
	CAST(items.show_name_es AS TEXT) AS show_name_es,
	CAST(items.show_name_en AS TEXT) AS show_name_en,
	CAST(items.poster_url AS TEXT) AS poster_url,
	CAST(items.season_number AS INTEGER) AS season_number,
	CAST(items.episode_number AS INTEGER) AS episode_number,
	CAST(items.ep_name AS TEXT) AS ep_name,
	CAST(items.ep_name_en AS TEXT) AS ep_name_en,
	CAST(items.movie_name AS TEXT) AS movie_name,
	CAST(items.watched_at AS TEXT) AS watched_at,
	CAST(items.date AS TEXT) AS date
FROM (
	SELECT
		('ep-' || e.id) AS id,
		e.user_id AS user_id,
		'episode' AS type,
		e.show_id AS show_id,
		s.name AS show_name,
		s.name_es AS show_name_es,
		s.name_en AS show_name_en,
		s.poster_url AS poster_url,
		e.season_number AS season_number,
		e.episode_number AS episode_number,
		COALESCE((SELECT ed.name FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') AS ep_name,
		COALESCE((SELECT ed.name_en FROM episode_details ed WHERE ed.show_id = e.show_id AND ed.season_number = e.season_number AND ed.episode_number = e.episode_number), '') AS ep_name_en,
		'' AS movie_name,
		e.watched_at AS watched_at,
		substr(e.watched_at, 1, 10) AS date
	FROM episodes e JOIN shows s ON s.id = e.show_id
	WHERE e.watched_at != ''
	UNION ALL
	SELECT
		('mv-' || um.id) AS id,
		um.user_id AS user_id,
		'movie' AS type,
		m.id AS show_id,
		m.name AS show_name,
		m.name_es AS show_name_es,
		m.name_en AS show_name_en,
		m.poster_url AS poster_url,
		0 AS season_number,
		0 AS episode_number,
		'' AS ep_name,
		'' AS ep_name_en,
		m.name AS movie_name,
		um.watched_at AS watched_at,
		substr(um.watched_at, 1, 10) AS date
	FROM user_movies um JOIN movies m ON m.id = um.movie_id
	WHERE um.watched_at != ''
) AS items
`

func upViews(app core.App) error {
	create := func(name, query string) error {
		fields, err := app.CreateViewFields(query)
		if err != nil {
			return fmt.Errorf("create fields for %s: %w", name, err)
		}
		col := core.NewViewCollection(name)
		col.Fields = fields
		col.ViewQuery = query
		owner := strPtr("user_id = @request.auth.id")
		setRules(col, owner, owner, nil, nil, nil)
		if err := app.Save(col); err != nil {
			return fmt.Errorf("save view %s: %w", name, err)
		}
		return nil
	}
	if err := create("dashboard_stats", dashboardStatsQuery); err != nil {
		return err
	}
	if err := create("timeline_items", timelineItemsQuery); err != nil {
		return err
	}
	return nil
}

func downViews(app core.App) error {
	for _, name := range []string{"timeline_items", "dashboard_stats"} {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			continue
		}
		if err := app.Delete(col); err != nil {
			return err
		}
	}
	return nil
}
