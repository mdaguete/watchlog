package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const upcomingItemsQuery = `
SELECT
	CAST(items.id AS TEXT) AS id,
	CAST(items.user_id AS TEXT) AS user_id,
	CAST(items.show_id AS INTEGER) AS show_id,
	CAST(items.show_name AS TEXT) AS show_name,
	CAST(items.poster_url AS TEXT) AS poster_url,
	CAST(items.episode_name AS TEXT) AS episode_name,
	CAST(items.season_number AS INTEGER) AS season_number,
	CAST(items.episode_number AS INTEGER) AS episode_number,
	CAST(items.air_date AS TEXT) AS air_date,
	CAST(items.overview AS TEXT) AS overview
FROM (
	SELECT
		('up-' || uc.id) AS id,
		us.user_id AS user_id,
		uc.show_id AS show_id,
		uc.show_name AS show_name,
		uc.poster_url AS poster_url,
		uc.episode_name AS episode_name,
		uc.season_number AS season_number,
		uc.episode_number AS episode_number,
		uc.air_date AS air_date,
		uc.overview AS overview
	FROM upcoming_cache uc
	JOIN user_shows us ON us.show_id = uc.show_id AND us.is_followed = 1
	WHERE uc.air_date != ''
) AS items
`

func init() {
	core.AppMigrations.Register(upUpcomingView, downUpcomingView, "1750000004_upcoming_view.go")
}

func upUpcomingView(app core.App) error {
	fields, err := app.CreateViewFields(upcomingItemsQuery)
	if err != nil {
		return fmt.Errorf("create fields for upcoming_items: %w", err)
	}
	col := core.NewViewCollection("upcoming_items")
	col.Fields = fields
	col.ViewQuery = upcomingItemsQuery
	owner := strPtr("user_id = @request.auth.id")
	setRules(col, owner, owner, nil, nil, nil)
	if err := app.Save(col); err != nil {
		return fmt.Errorf("save view upcoming_items: %w", err)
	}
	return nil
}

func downUpcomingView(app core.App) error {
	col, err := app.FindCollectionByNameOrId("upcoming_items")
	if err != nil {
		return nil
	}
	return app.Delete(col)
}
