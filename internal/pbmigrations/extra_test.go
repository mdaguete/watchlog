package pbmigrations

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func newBootstrapApp(t *testing.T) *pocketbase.PocketBase {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestNumericIDsWithoutIDField(t *testing.T) {
	c := core.NewBaseCollection("no_id")
	c.Fields.RemoveByName("id")
	numericIDs(c) // should return early without panicking
}

func TestUpSaveErrorBranches(t *testing.T) {
	targets := []string{
		"shows", "movies", "user_shows", "episodes", "user_movies", "watch_stats",
		"show_progress", "upcoming_cache", "settings", "magic_links", "season_episodes",
		"episode_details", "api_keys", "invitations", "import_batches", "import_changes",
		"import_unmatched", "provider_cache",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			app := newBootstrapApp(t)
			defer app.ClearBootstrap()
			conflict := core.NewBaseCollection(target)
			if err := app.Save(conflict); err != nil {
				t.Fatalf("precreate %s: %v", target, err)
			}
			if err := up(app); err == nil {
				t.Errorf("up should fail when %s already exists", target)
			}
		})
	}
}

func TestDownSecondCallAndRulesFindErrors(t *testing.T) {
	app := newBootstrapApp(t)
	defer app.ClearBootstrap()
	// Rules migration on an app without WatchLog collections fails on find.
	if err := applyNativeRulesUp(app); err == nil {
		t.Error("applyNativeRulesUp should fail without WatchLog collections")
	}
	// Views migration fails to create fields when domain tables are missing.
	if err := upViews(app); err == nil {
		t.Error("upViews should fail without domain tables")
	}
	// Native auth succeeds on a fresh bootstrapped app (users exists).
	if err := upNativeAuth(app); err != nil {
		t.Errorf("upNativeAuth: %v", err)
	}
	// down when collections are missing is a no-op and exercises continue.
	if err := down(app); err != nil {
		t.Fatalf("down missing collections: %v", err)
	}
}
