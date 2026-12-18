package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Second migration: expose collection API rules so the SPA can use the
// PocketBase JS SDK directly with per-user auth (also upgrades databases
// created by the first version of the migration).
func init() {
	core.AppMigrations.Register(applyNativeRulesUp, nil, "1750000001_native_rules.go")
}

func applyNativeRulesUp(app core.App) error {
	apply := func(name string, fn func(*core.Collection)) error {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			return fmt.Errorf("find %s: %w", name, err)
		}
		numericIDs(col)
		fn(col)
		return app.Save(col)
	}
	// Ensure all existing WatchLog collections use the safe numeric id pattern.
	for _, name := range []string{"shows", "movies", "user_shows", "episodes", "user_movies", "watch_stats", "show_progress", "upcoming_cache", "settings", "magic_links", "season_episodes", "episode_details", "api_keys", "invitations", "import_batches", "import_changes", "import_unmatched", "provider_cache"} {
		if err := apply(name, func(*core.Collection) {}); err != nil {
			return err
		}
	}
	if err := apply("users", func(c *core.Collection) {
		// Users are created via PB API registration (sequential ids are assigned
		// by the Go hook) or the legacy importer.
		c.ListRule = nil
		c.ViewRule = nil
		c.CreateRule = strPtr("")
		c.UpdateRule = nil
		c.DeleteRule = nil
	}); err != nil {
		return err
	}
	for _, name := range []string{"shows", "movies", "upcoming_cache", "season_episodes", "episode_details", "provider_cache"} {
		if err := apply(name, authReadRules); err != nil {
			return err
		}
	}
	for _, name := range []string{"user_shows", "episodes", "user_movies"} {
		if err := apply(name, ownerRules); err != nil {
			return err
		}
	}
	for _, name := range []string{"watch_stats", "show_progress"} {
		if err := apply(name, ownerReadRules); err != nil {
			return err
		}
	}
	if err := apply("api_keys", func(c *core.Collection) {
		owner := strPtr("user_id = @request.auth.id")
		setRules(c, owner, owner, nil, nil, owner)
	}); err != nil {
		return err
	}
	return nil
}
