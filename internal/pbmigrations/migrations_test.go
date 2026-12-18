package pbmigrations

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestMigrationsCreateCollectionsViewsAndRules(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()
	if err := app.RunAllMigrations(); err != nil {
		t.Fatalf("RunAllMigrations: %v", err)
	}

	names := []string{
		"users", "shows", "movies", "user_shows", "episodes", "user_movies",
		"watch_stats", "show_progress", "upcoming_cache", "settings", "magic_links",
		"season_episodes", "episode_details", "api_keys", "invitations", "import_batches",
		"import_changes", "import_unmatched", "provider_cache", "dashboard_stats", "timeline_items",
	}
	_ = names
	for _, name := range []string{
		"users", "shows", "movies", "user_shows", "episodes", "user_movies",
		"watch_stats", "show_progress", "upcoming_cache", "settings", "magic_links",
		"season_episodes", "episode_details", "api_keys", "invitations", "import_batches",
		"import_changes", "import_unmatched", "provider_cache", "dashboard_stats", "timeline_items", "upcoming_items",
	} {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Errorf("collection %s missing: %v", name, err)
			continue
		}
		if name == "users" {
			if col.CreateRule == nil || *col.CreateRule != "" {
				t.Error("users create rule should be public (hook-gated)")
			}
			if !strings.Contains(col.ResetPasswordTemplate.Body, "/#/reset-password?token=") {
				t.Error("reset password template should point to SPA")
			}
		}
		if name == "dashboard_stats" || name == "timeline_items" || name == "upcoming_items" {
			if col.Type != core.CollectionTypeView {
				t.Errorf("%s should be a view collection, got %s", name, col.Type)
			}
		}
	}

	// Numeric id pattern safe for JS/int64.
	shows, _ := app.FindCollectionByNameOrId("shows")
	idf, _ := shows.Fields.GetByName("id").(*core.TextField)
	if idf == nil || idf.AutogeneratePattern != `[1-9][0-9]{14}` {
		t.Errorf("unexpected shows id autogenerate pattern: %+v", idf)
	}

	if id, err := findCollectionID(app, "shows"); err != nil || id == "" {
		t.Errorf("findCollectionID = %q, %v", id, err)
	}
	if _, err := findCollectionID(app, "missing_collection"); err == nil {
		t.Error("findCollectionID should fail for missing collection")
	}

	// Down migrations for views remove them.
	if err := downViews(app); err != nil {
		t.Fatalf("downViews: %v", err)
	}
	if _, err := app.FindCollectionByNameOrId("timeline_items"); err == nil {
		t.Error("timeline_items should be removed by downViews")
	}
	// Down migration for views when already removed is a no-op.
	if err := downViews(app); err != nil {
		t.Fatalf("downViews second: %v", err)
	}
	if err := downUpcomingView(app); err != nil {
		t.Fatalf("downUpcomingView: %v", err)
	}
	if err := downUpcomingView(app); err != nil {
		t.Fatalf("downUpcomingView second: %v", err)
	}
	// Full down removes the domain collections.
	if err := down(app); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := app.FindCollectionByNameOrId("shows"); err == nil {
		t.Error("shows should be removed by down")
	}
}
