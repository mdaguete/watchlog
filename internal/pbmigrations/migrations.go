// Package pbmigrations registers the PocketBase Go migrations that define
// WatchLog's collections (the replacement for the old internal SQLite schema).
package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func init() {
	core.AppMigrations.Register(up, down, "1750000000_watchlog_schema.go")
}

// numericIDs configures a collection so that record ids are numeric strings,
// preserving compatibility with the legacy integer ids used by WatchLog.
func numericIDs(c *core.Collection) {
	f, _ := c.Fields.GetByName("id").(*core.TextField)
	if f == nil {
		return
	}
	f.Min = 1
	f.Max = 18
	f.Pattern = `^[0-9]+$`
	// 15-digit numeric ids starting with 1-9: safe as JS numbers and int64, and
	// compatible with the sequential legacy ids.
	f.AutogeneratePattern = `[1-9][0-9]{14}`
}

func textField(name string) *core.TextField {
	return &core.TextField{Name: name}
}

func longTextField(name string) *core.TextField {
	return &core.TextField{Name: name, Max: 100000}
}

func intField(name string) *core.NumberField {
	return &core.NumberField{Name: name, OnlyInt: true}
}

func boolField(name string) *core.BoolField {
	return &core.BoolField{Name: name}
}

func relationField(name, collectionID string) *core.RelationField {
	return &core.RelationField{
		Name:          name,
		CollectionId:  collectionID,
		MaxSelect:     1,
		CascadeDelete: true,
	}
}

func findCollectionID(app core.App, name string) (string, error) {
	c, err := app.FindCollectionByNameOrId(name)
	if err != nil {
		return "", err
	}
	return c.Id, nil
}

func strPtr(s string) *string { return &s }

// setRules configures PocketBase collection API rules. An empty string means
// public, nil means superuser-only.
func setRules(c *core.Collection, list, view, create, update, delete *string) {
	c.ListRule = list
	c.ViewRule = view
	c.CreateRule = create
	c.UpdateRule = update
	c.DeleteRule = delete
}

func authReadRules(c *core.Collection) {
	setRules(c, strPtr("@request.auth.id != ''"), strPtr("@request.auth.id != ''"), nil, nil, nil)
}

func ownerRules(c *core.Collection) {
	rule := strPtr("user_id = @request.auth.id")
	setRules(c, rule, rule, rule, rule, rule)
}

func ownerReadRules(c *core.Collection) {
	rule := strPtr("user_id = @request.auth.id")
	setRules(c, rule, rule, nil, nil, nil)
}

func up(app core.App) error {
	// --- users (PocketBase auth collection) ---
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	numericIDs(users)
	if emailField, ok := users.Fields.GetByName("email").(*core.EmailField); ok {
		emailField.Required = false
	}
	users.Fields.Add(&core.TextField{Name: "username", Required: true, Max: 255})
	users.Fields.Add(textField("lang"))
	users.Fields.Add(textField("region"))
	users.Fields.Add(textField("theme"))
	users.Fields.Add(boolField("blocked"))
	users.AddIndex("idx_users_username", true, "username", "")
	users.AuthToken.Duration = 30 * 24 * 60 * 60 // 30 days (same as legacy sessions)
	users.PasswordAuth.IdentityFields = []string{"email", "username"}
	// Registration is allowed through the auth collection (the Go hook enforces
	// the auth_registration setting); reads/updates/deletes stay superuser-only
	// (profile updates go through WatchLog's own JSON API).
	users.ListRule = nil
	users.ViewRule = nil
	users.CreateRule = strPtr("")
	users.UpdateRule = nil
	users.DeleteRule = nil
	if err := app.Save(users); err != nil {
		return fmt.Errorf("save users collection: %w", err)
	}

	// --- shows ---
	shows := core.NewBaseCollection("shows")
	numericIDs(shows)
	shows.Fields.Add(intField("external_id"))
	shows.Fields.Add(textField("name"))
	shows.Fields.Add(textField("name_es"))
	shows.Fields.Add(textField("name_en"))
	shows.Fields.Add(intField("tmdb_id"))
	shows.Fields.Add(textField("poster_url"))
	shows.Fields.Add(textField("backdrop_url"))
	shows.Fields.Add(longTextField("overview"))
	shows.Fields.Add(longTextField("overview_en"))
	shows.Fields.Add(longTextField("genres"))
	shows.Fields.Add(longTextField("genres_en"))
	shows.Fields.Add(textField("status"))
	shows.Fields.Add(intField("total_seasons"))
	shows.Fields.Add(longTextField("providers"))
	shows.AddIndex("idx_shows_external_id", true, "external_id", "")
	shows.AddIndex("idx_shows_tmdb_id", false, "tmdb_id", "")
	authReadRules(shows)
	if err := app.Save(shows); err != nil {
		return fmt.Errorf("save shows collection: %w", err)
	}

	// --- movies ---
	movies := core.NewBaseCollection("movies")
	numericIDs(movies)
	movies.Fields.Add(textField("external_id"))
	movies.Fields.Add(textField("name"))
	movies.Fields.Add(textField("name_es"))
	movies.Fields.Add(textField("name_en"))
	movies.Fields.Add(intField("tmdb_id"))
	movies.Fields.Add(textField("poster_url"))
	movies.Fields.Add(longTextField("overview"))
	movies.Fields.Add(longTextField("overview_en"))
	movies.Fields.Add(longTextField("genres"))
	movies.Fields.Add(longTextField("genres_en"))
	movies.Fields.Add(intField("runtime"))
	movies.Fields.Add(textField("release_date"))
	movies.Fields.Add(longTextField("providers"))
	movies.AddIndex("idx_movies_external_id", true, "external_id", "")
	movies.AddIndex("idx_movies_tmdb_id", false, "tmdb_id", "")
	authReadRules(movies)
	if err := app.Save(movies); err != nil {
		return fmt.Errorf("save movies collection: %w", err)
	}

	// --- user_shows ---
	userShows := core.NewBaseCollection("user_shows")
	numericIDs(userShows)
	userShows.Fields.Add(relationField("user_id", users.Id))
	userShows.Fields.Add(relationField("show_id", shows.Id))
	userShows.Fields.Add(boolField("is_followed"))
	userShows.Fields.Add(boolField("is_favorited"))
	userShows.Fields.Add(boolField("is_archived"))
	userShows.Fields.Add(intField("episodes_seen"))
	userShows.Fields.Add(textField("followed_at"))
	userShows.Fields.Add(textField("updated_at"))
	userShows.Fields.Add(textField("snoozed_until"))
	userShows.AddIndex("idx_user_shows_unique", true, "user_id, show_id", "")
	userShows.AddIndex("idx_user_shows_user", false, "user_id", "")
	userShows.AddIndex("idx_user_shows_show", false, "show_id", "")
	ownerRules(userShows)
	if err := app.Save(userShows); err != nil {
		return fmt.Errorf("save user_shows collection: %w", err)
	}

	// --- episodes ---
	episodes := core.NewBaseCollection("episodes")
	numericIDs(episodes)
	episodes.Fields.Add(relationField("user_id", users.Id))
	episodes.Fields.Add(intField("external_id"))
	episodes.Fields.Add(relationField("show_id", shows.Id))
	episodes.Fields.Add(intField("season_number"))
	episodes.Fields.Add(intField("episode_number"))
	episodes.Fields.Add(boolField("watched"))
	episodes.Fields.Add(textField("watched_at"))
	episodes.Fields.Add(intField("runtime"))
	episodes.AddIndex("idx_episodes_unique", true, "user_id, show_id, season_number, episode_number", "")
	episodes.AddIndex("idx_episodes_user_show", false, "user_id, show_id", "")
	episodes.AddIndex("idx_episodes_external_id", false, "external_id", "")
	ownerRules(episodes)
	if err := app.Save(episodes); err != nil {
		return fmt.Errorf("save episodes collection: %w", err)
	}

	// --- user_movies ---
	userMovies := core.NewBaseCollection("user_movies")
	numericIDs(userMovies)
	userMovies.Fields.Add(relationField("user_id", users.Id))
	userMovies.Fields.Add(relationField("movie_id", movies.Id))
	userMovies.Fields.Add(textField("watched_at"))
	userMovies.AddIndex("idx_user_movies_unique", true, "user_id, movie_id", "")
	userMovies.AddIndex("idx_user_movies_user", false, "user_id", "")
	ownerRules(userMovies)
	if err := app.Save(userMovies); err != nil {
		return fmt.Errorf("save user_movies collection: %w", err)
	}

	// --- watch_stats ---
	watchStats := core.NewBaseCollection("watch_stats")
	numericIDs(watchStats)
	watchStats.Fields.Add(relationField("user_id", users.Id))
	watchStats.Fields.Add(textField("period"))
	watchStats.Fields.Add(intField("count"))
	watchStats.Fields.Add(intField("runtime"))
	watchStats.AddIndex("idx_watch_stats_unique", true, "user_id, period", "")
	watchStats.AddIndex("idx_watch_stats_user", false, "user_id", "")
	ownerReadRules(watchStats)
	if err := app.Save(watchStats); err != nil {
		return fmt.Errorf("save watch_stats collection: %w", err)
	}

	// --- show_progress ---
	showProgress := core.NewBaseCollection("show_progress")
	numericIDs(showProgress)
	showProgress.Fields.Add(relationField("user_id", users.Id))
	showProgress.Fields.Add(relationField("show_id", shows.Id))
	showProgress.Fields.Add(textField("show_name"))
	showProgress.Fields.Add(intField("last_season_number"))
	showProgress.Fields.Add(intField("last_episode_number"))
	showProgress.Fields.Add(intField("last_episode_id"))
	showProgress.Fields.Add(textField("updated_at"))
	showProgress.AddIndex("idx_show_progress_unique", true, "user_id, show_id", "")
	ownerReadRules(showProgress)
	if err := app.Save(showProgress); err != nil {
		return fmt.Errorf("save show_progress collection: %w", err)
	}

	// --- upcoming_cache ---
	upcoming := core.NewBaseCollection("upcoming_cache")
	numericIDs(upcoming)
	upcoming.Fields.Add(relationField("show_id", shows.Id))
	upcoming.Fields.Add(textField("show_name"))
	upcoming.Fields.Add(textField("poster_url"))
	upcoming.Fields.Add(textField("episode_name"))
	upcoming.Fields.Add(intField("season_number"))
	upcoming.Fields.Add(intField("episode_number"))
	upcoming.Fields.Add(textField("air_date"))
	upcoming.Fields.Add(longTextField("overview"))
	upcoming.Fields.Add(textField("fetched_at"))
	upcoming.AddIndex("idx_upcoming_cache_show", true, "show_id", "")
	authReadRules(upcoming)
	if err := app.Save(upcoming); err != nil {
		return fmt.Errorf("save upcoming_cache collection: %w", err)
	}

	// --- settings ---
	settings := core.NewBaseCollection("settings")
	numericIDs(settings)
	settings.Fields.Add(textField("key"))
	settings.Fields.Add(longTextField("value"))
	settings.AddIndex("idx_settings_key", true, "key", "")
	if err := app.Save(settings); err != nil {
		return fmt.Errorf("save settings collection: %w", err)
	}

	// --- magic_links ---
	magicLinks := core.NewBaseCollection("magic_links")
	numericIDs(magicLinks)
	magicLinks.Fields.Add(textField("token"))
	magicLinks.Fields.Add(relationField("user_id", users.Id))
	magicLinks.Fields.Add(textField("purpose"))
	magicLinks.Fields.Add(textField("expires_at"))
	magicLinks.AddIndex("idx_magic_links_token", true, "token", "")
	if err := app.Save(magicLinks); err != nil {
		return fmt.Errorf("save magic_links collection: %w", err)
	}

	// --- season_episodes ---
	seasonEpisodes := core.NewBaseCollection("season_episodes")
	numericIDs(seasonEpisodes)
	seasonEpisodes.Fields.Add(relationField("show_id", shows.Id))
	seasonEpisodes.Fields.Add(intField("season_number"))
	seasonEpisodes.Fields.Add(intField("episode_count"))
	seasonEpisodes.AddIndex("idx_season_episodes_unique", true, "show_id, season_number", "")
	authReadRules(seasonEpisodes)
	if err := app.Save(seasonEpisodes); err != nil {
		return fmt.Errorf("save season_episodes collection: %w", err)
	}

	// --- episode_details ---
	episodeDetails := core.NewBaseCollection("episode_details")
	numericIDs(episodeDetails)
	episodeDetails.Fields.Add(relationField("show_id", shows.Id))
	episodeDetails.Fields.Add(intField("season_number"))
	episodeDetails.Fields.Add(intField("episode_number"))
	episodeDetails.Fields.Add(textField("name"))
	episodeDetails.Fields.Add(textField("name_en"))
	episodeDetails.Fields.Add(longTextField("overview"))
	episodeDetails.Fields.Add(longTextField("overview_en"))
	episodeDetails.Fields.Add(textField("air_date"))
	episodeDetails.Fields.Add(intField("runtime"))
	episodeDetails.Fields.Add(textField("still_url"))
	episodeDetails.AddIndex("idx_episode_details_unique", true, "show_id, season_number, episode_number", "")
	authReadRules(episodeDetails)
	if err := app.Save(episodeDetails); err != nil {
		return fmt.Errorf("save episode_details collection: %w", err)
	}

	// --- api_keys ---
	apiKeys := core.NewBaseCollection("api_keys")
	numericIDs(apiKeys)
	apiKeys.Fields.Add(relationField("user_id", users.Id))
	apiKeys.Fields.Add(textField("key_hash"))
	apiKeys.Fields.Add(textField("name"))
	apiKeys.Fields.Add(textField("scopes"))
	apiKeys.Fields.Add(textField("created_at"))
	apiKeys.Fields.Add(textField("last_used_at"))
	apiKeys.AddIndex("idx_api_keys_key_hash", true, "key_hash", "")
	apiKeys.AddIndex("idx_api_keys_user", false, "user_id", "")
	owner := strPtr("user_id = @request.auth.id")
	setRules(apiKeys, owner, owner, nil, nil, owner)
	if err := app.Save(apiKeys); err != nil {
		return fmt.Errorf("save api_keys collection: %w", err)
	}

	// --- invitations ---
	invitations := core.NewBaseCollection("invitations")
	numericIDs(invitations)
	invitations.Fields.Add(textField("email"))
	invitations.Fields.Add(textField("token"))
	invitations.Fields.Add(textField("created_at"))
	invitations.Fields.Add(textField("expires_at"))
	invitations.Fields.Add(textField("accepted_at"))
	invitations.AddIndex("idx_invitations_token", true, "token", "")
	if err := app.Save(invitations); err != nil {
		return fmt.Errorf("save invitations collection: %w", err)
	}

	// --- import_batches ---
	importBatches := core.NewBaseCollection("import_batches")
	numericIDs(importBatches)
	importBatches.Fields.Add(relationField("user_id", users.Id))
	importBatches.Fields.Add(textField("source"))
	importBatches.Fields.Add(textField("filename"))
	importBatches.Fields.Add(textField("status"))
	importBatches.Fields.Add(intField("entries"))
	importBatches.Fields.Add(intField("series_matched"))
	importBatches.Fields.Add(longTextField("unmatched_series"))
	importBatches.Fields.Add(textField("created_at"))
	importBatches.Fields.Add(textField("applied_at"))
	if err := app.Save(importBatches); err != nil {
		return fmt.Errorf("save import_batches collection: %w", err)
	}

	// --- import_changes ---
	importChanges := core.NewBaseCollection("import_changes")
	numericIDs(importChanges)
	importChanges.Fields.Add(relationField("batch_id", importBatches.Id))
	importChanges.Fields.Add(textField("type"))
	importChanges.Fields.Add(intField("target_id"))
	importChanges.Fields.Add(textField("title"))
	importChanges.Fields.Add(intField("season"))
	importChanges.Fields.Add(intField("episode"))
	importChanges.Fields.Add(textField("netflix_title"))
	importChanges.Fields.Add(textField("current_date"))
	importChanges.Fields.Add(textField("new_date"))
	importChanges.Fields.Add(boolField("selected"))
	importChanges.Fields.Add(boolField("applied"))
	importChanges.AddIndex("idx_import_changes_batch", false, "batch_id", "")
	if err := app.Save(importChanges); err != nil {
		return fmt.Errorf("save import_changes collection: %w", err)
	}

	// --- import_unmatched ---
	importUnmatched := core.NewBaseCollection("import_unmatched")
	numericIDs(importUnmatched)
	importUnmatched.Fields.Add(relationField("batch_id", importBatches.Id))
	importUnmatched.Fields.Add(textField("kind"))
	importUnmatched.Fields.Add(textField("netflix_name"))
	importUnmatched.Fields.Add(intField("season"))
	importUnmatched.Fields.Add(textField("netflix_episode"))
	importUnmatched.Fields.Add(textField("watched_date"))
	importUnmatched.Fields.Add(boolField("resolved"))
	importUnmatched.AddIndex("idx_import_unmatched_batch", false, "batch_id", "")
	if err := app.Save(importUnmatched); err != nil {
		return fmt.Errorf("save import_unmatched collection: %w", err)
	}

	// --- provider_cache ---
	providerCache := core.NewBaseCollection("provider_cache")
	numericIDs(providerCache)
	providerCache.Fields.Add(textField("media_type"))
	providerCache.Fields.Add(intField("tmdb_id"))
	providerCache.Fields.Add(textField("region"))
	providerCache.Fields.Add(longTextField("providers"))
	providerCache.Fields.Add(textField("fetched_at"))
	providerCache.AddIndex("idx_provider_cache_unique", true, "media_type, tmdb_id, region", "")
	authReadRules(providerCache)
	if err := app.Save(providerCache); err != nil {
		return fmt.Errorf("save provider_cache collection: %w", err)
	}

	return nil
}

func down(app core.App) error {
	names := []string{
		"provider_cache", "import_unmatched", "import_changes", "import_batches",
		"invitations", "api_keys", "episode_details", "season_episodes",
		"magic_links", "settings", "upcoming_cache", "show_progress",
		"watch_stats", "user_movies", "episodes", "user_shows", "movies", "shows",
	}
	for _, name := range names {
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
