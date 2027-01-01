// Package pbapp initializes the embedded PocketBase application used as
// WatchLog's backend (database, collections, auth, router and admin UI).
package pbapp

import (
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/mail"
	_ "github.com/mdaguete/watchlog/internal/pbmigrations"
)

// New creates an unbootstrapped PocketBase app using dataDir as its data
// directory (data.db, auxiliary.db, storage, backups).
func New(dataDir string) *pocketbase.PocketBase {
	return pocketbase.NewWithConfig(pocketbase.Config{
		DefaultDataDir:  dataDir,
		HideStartBanner: true,
	})
}

// Bootstrap initializes the app database and applies system + WatchLog
// migrations. It is safe to call multiple times; PB ignores that.
func Bootstrap(app *pocketbase.PocketBase) error {
	if err := app.Bootstrap(); err != nil {
		return err
	}
	if err := app.RunAllMigrations(); err != nil {
		_ = app.ClearBootstrap()
		return err
	}
	if err := app.ReloadCachedCollections(); err != nil {
		_ = app.ClearBootstrap()
		return err
	}
	registerHooks(app)
	// Migrate WatchLog's legacy SMTP/URL settings into PocketBase's native
	// mailer/meta settings on every startup (idempotent).
	if err := mail.SyncPocketBase(app, settingValue(app, "smtp_url"), settingValue(app, "watchlog_url")); err != nil {
		app.Logger().Warn("failed to sync mail settings to PocketBase", "error", err)
	}
	oidcCfg := OIDCConfigFromSettings(func(key string) string { return settingValue(app, key) })
	if err := auth.SyncPocketBase(app, settingValue(app, "auth_registration") != "disabled", settingValue(app, "auth_password") != "disabled", oidcCfg.Enabled); err != nil {
		app.Logger().Warn("failed to sync auth settings to PocketBase", "error", err)
	}
	if err := auth.SyncOIDC(app, oidcCfg); err != nil {
		app.Logger().Warn("failed to sync OIDC settings to PocketBase", "error", err)
	}
	return nil
}

// OIDCConfigFromSettings builds the OIDC config from WatchLog settings keys.
func OIDCConfigFromSettings(get func(key string) string) auth.OIDCConfig {
	return auth.OIDCConfig{
		Enabled:      get("auth_oidc") == "enabled",
		Issuer:       get("oidc_issuer"),
		ClientID:     get("oidc_client_id"),
		ClientSecret: get("oidc_client_secret"),
		DisplayName:  get("oidc_display_name"),
	}
}

// Open creates and bootstraps a PocketBase app for the given data directory.
func Open(dataDir string) (*pocketbase.PocketBase, error) {
	app := New(dataDir)
	if err := Bootstrap(app); err != nil {
		return nil, err
	}
	return app, nil
}

// CollectionNames lists the WatchLog collections created by pbmigrations.
func CollectionNames() []string {
	return []string{
		"users", "shows", "movies", "user_shows", "episodes", "user_movies",
		"watch_stats", "show_progress", "upcoming_cache", "settings",
		"magic_links", "season_episodes", "episode_details", "api_keys",
		"invitations", "import_batches", "import_changes", "import_unmatched",
		"provider_cache",
	}
}

var _ core.App = (*pocketbase.PocketBase)(nil)
