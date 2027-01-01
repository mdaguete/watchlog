package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/ui"
	"github.com/joho/godotenv"

	"github.com/mdaguete/watchlog/internal/auth"
	"github.com/mdaguete/watchlog/internal/cache"
	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/handlers"
	mcpserver "github.com/mdaguete/watchlog/internal/mcp"
	"github.com/mdaguete/watchlog/internal/pbapp"
	"github.com/mdaguete/watchlog/internal/routeguard"
	"github.com/mdaguete/watchlog/internal/tmdb"
	"github.com/mdaguete/watchlog/internal/worker"
)

// loggingMiddleware logs every HTTP request with method, path, status and duration.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lw := &loggingResponseWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(lw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, lw.status, time.Since(start).Round(time.Millisecond))
	})
}

// legacyHashRedirect redirects pre-SPA email link paths (e.g. /auth/magic or
// /magic-login) to the corresponding SPA hash route, preserving query params.
func legacyHashRedirect(hashPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target := "/#" + hashPath
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
	}
}

// securityHeadersMiddleware adds standard security headers to all responses.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// setupMiddleware redirects to /setup if setup is not complete.
func setupMiddleware(next http.Handler, database *db.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setupDone := database.HasUsers() && database.GetSetting("setup_complete") == "true"
		if !setupDone && r.URL.Path != "/" && r.URL.Path != "/setup" && r.URL.Path != "/import" && r.URL.Path != "/login" && r.URL.Path != "/logout" && !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/static/") && !strings.HasPrefix(r.URL.Path, "/spa/") {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (lw *loggingResponseWriter) WriteHeader(code int) {
	lw.status = code
	lw.ResponseWriter.WriteHeader(code)
}

func (lw *loggingResponseWriter) Flush() {
	if f, ok := lw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// config holds the command-line/environment configuration for the server.
type config struct {
	addr      string
	adminAddr string
	dataDir   string
}

// parseConfig parses server flags, using ADMIN_ADDR from the environment as
// the default for -admin-addr.
func parseConfig(args []string, getenv func(string) string) (config, error) {
	defaultAdminAddr := getenv("ADMIN_ADDR")
	if defaultAdminAddr == "" {
		defaultAdminAddr = ":8091"
	}
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	addr := fs.String("addr", ":8080", "Public HTTP listen address")
	adminAddr := fs.String("admin-addr", defaultAdminAddr, "PocketBase admin listen address (empty disables the admin server)")
	dataDir := fs.String("datadir", ".", "Data directory (database, cache, tmp)")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if *adminAddr != "" && *adminAddr == *addr {
		return config{}, fmt.Errorf("admin-addr (%s) must differ from the public addr (%s)", *adminAddr, *addr)
	}
	return config{addr: *addr, adminAddr: *adminAddr, dataDir: *dataDir}, nil
}

// newAdminMux builds the HTTP handler for the separate PocketBase admin
// listener (admin UI + admin-only PocketBase APIs).
func newAdminMux(app core.App) (http.Handler, error) {
	adminRouter, err := apis.NewRouter(app)
	if err != nil {
		return nil, err
	}
	if ui.DistDirFS != nil {
		adminRouter.GET("/_/{path...}", apis.Static(ui.DistDirFS, false))
		adminRouter.GET("/_", func(e *core.RequestEvent) error {
			return e.Redirect(http.StatusFound, "/_/")
		})
	}
	return adminRouter.BuildMux()
}

func main() {
	// Load .env if present (before flags so ADMIN_ADDR can come from .env).
	godotenv.Load()
	cfg, err := parseConfig(os.Args[1:], os.Getenv)
	if err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}
	addr := cfg.addr
	adminAddr := cfg.adminAddr
	dataDir := cfg.dataDir

	log.Printf("WatchLog starting on %s", addr)
	if adminAddr != "" {
		log.Printf("PocketBase admin server: %s", adminAddr)
	} else {
		log.Printf("PocketBase admin server disabled")
	}
	log.Printf("Data directory: %s", dataDir)

	// Ensure data directory exists
	os.MkdirAll(dataDir, 0755)

	// Embedded PocketBase backend (data.db, collections, auth, router, admin).
	app := pbapp.New(dataDir)
	if err := pbapp.Bootstrap(app); err != nil {
		log.Fatalf("Failed to initialize PocketBase: %v", err)
	}
	// Optional S3 file storage configured from environment before any file is
	// written locally (also works on a fresh installation's first start).
	if err := pbapp.ApplyS3Env(app, os.Getenv); err != nil {
		log.Fatalf("Invalid S3 configuration: %v", err)
	}
	if app.Settings().S3.Enabled {
		log.Printf("S3: file storage enabled (bucket=%s, endpoint=%s)", app.Settings().S3.Bucket, app.Settings().S3.Endpoint)
	}
	// Native PocketBase auto backup cron/retention (stored in the backups
	// filesystem: local <datadir>/backups or the S3 bucket above).
	if err := pbapp.ApplyBackupEnv(app, os.Getenv); err != nil {
		log.Fatalf("Invalid backup configuration: %v", err)
	}
	if cron := app.Settings().Backups.Cron; cron != "" {
		storage := "local"
		if app.Settings().Backups.S3.Enabled {
			storage = "s3"
		}
		log.Printf("Backup: native auto backup scheduled (cron=%s, keep=%d, storage=%s)", cron, app.Settings().Backups.CronMaxKeep, storage)
	} else {
		log.Println("Backup: native auto backup disabled")
	}
	database := db.NewWithApp(app, filepath.Join(dataDir, "data.db"))

	// Auto-import a legacy watchlog.db database on first start.
	if migrated, err := database.MigrateLegacy(filepath.Join(dataDir, "watchlog.db")); err != nil {
		log.Fatalf("Failed to migrate legacy database: %v", err)
	} else if migrated {
		log.Println("Legacy watchlog.db imported into PocketBase collections")
		// Legacy settings may change auth flags; sync them into the users
		// collection now instead of waiting for the next restart.
		oidcCfg := pbapp.OIDCConfigFromSettings(database.GetSetting)
		if err := auth.SyncPocketBase(app, database.GetSetting("auth_registration") != "disabled", database.GetSetting("auth_password") != "disabled", oidcCfg.Enabled); err != nil {
			log.Printf("Warning: failed to sync auth settings after legacy import: %v", err)
		}
		if err := auth.SyncOIDC(app, oidcCfg); err != nil {
			log.Printf("Warning: failed to sync OIDC settings after legacy import: %v", err)
		}
	}

	// TMDB client: env var takes priority, then DB setting
	tmdbKey := os.Getenv("TMDB_API_KEY")
	if tmdbKey != "" {
		// Persist to DB (or update if different)
		stored := database.GetSetting("tmdb_api_key")
		if stored != tmdbKey {
			database.SetSetting("tmdb_api_key", tmdbKey)
			if stored == "" {
				log.Println("TMDB: API key saved to database")
			} else {
				log.Println("TMDB: API key updated in database")
			}
		}
	} else {
		// Try to read from DB
		tmdbKey = database.GetSetting("tmdb_api_key")
		if tmdbKey != "" {
			log.Println("TMDB: using API key from database")
		}
	}
	tmdbClient := tmdb.NewClient(tmdbKey)
	if tmdbKey != "" {
		log.Println("TMDB integration enabled")
	} else {
		log.Println("TMDB integration disabled (set TMDB_API_KEY to enable)")
	}

	// SMTP: env var SMTP_URL takes priority, then DB setting
	// Format: smtps://user:password@host:port/from@example.com
	if smtpURL := os.Getenv("SMTP_URL"); smtpURL != "" {
		stored := database.GetSetting("smtp_url")
		if stored != smtpURL {
			database.SetSetting("smtp_url", smtpURL)
			log.Println("SMTP: URL saved to database")
		}
	}
	if database.GetSetting("smtp_url") != "" {
		log.Println("SMTP: configured")
	}

	// Public URL for magic links
	if watchlogURL := os.Getenv("WATCHLOG_URL"); watchlogURL != "" {
		stored := database.GetSetting("watchlog_url")
		if stored != watchlogURL {
			database.SetSetting("watchlog_url", watchlogURL)
			log.Println("WATCHLOG_URL saved to database")
		}
	}

	// Trust X-Forwarded-For only when explicitly enabled (app behind a trusted
	// reverse proxy). Otherwise the header is ignored to prevent rate-limit
	// evasion via a spoofed X-Forwarded-For.
	if tp := os.Getenv("TRUST_PROXY"); tp != "" {
		if tp == "true" || tp == "1" {
			database.SetSetting("trust_proxy", "true")
			log.Println("TRUST_PROXY enabled: X-Forwarded-For will be trusted")
		} else {
			database.SetSetting("trust_proxy", "false")
		}
	}

	// Schedule background jobs with PocketBase's cron.
	app.Cron().MustAdd("watchlog-upcoming", "0 3 * * *", func() {
		worker.RefreshUpcomingCache(database, tmdbClient)
	})
	app.Cron().MustAdd("watchlog-cleanup-magic-links", "0 * * * *", func() {
		database.CleanExpiredMagicLinks()
	})

	// Run the initial upcoming cache refresh once on startup.
	if tmdbClient.Enabled() {
		go func() {
			log.Println("Worker: initial upcoming cache refresh starting...")
			worker.RefreshUpcomingCache(database, tmdbClient)
		}()
	}

	// Run pending TMDB refresh if a migration flagged it
	if database.TMDBRefreshPending() && tmdbClient.Enabled() {
		go func() {
			log.Println("TMDB: running post-migration refresh...")
			worker.RunTMDBRefresh(database, tmdbClient)
			database.ClearTMDBRefreshPending()
			log.Println("TMDB: post-migration refresh complete")
		}()
	}

	// Image cache backed by PocketBase's filesystem (local storage/ or S3).
	imgCache, err := cache.NewImageCache(app)
	if err != nil {
		log.Printf("Warning: image cache disabled: %v", err)
	} else {
		defer imgCache.Close()
		legacyCacheDir := filepath.Join(dataDir, "cache", "images")
		if n, err := imgCache.ImportLegacyDir(legacyCacheDir); err != nil {
			log.Printf("Warning: legacy image cache import failed: %v", err)
		} else if n > 0 {
			log.Printf("Cache: imported %d legacy images into PocketBase storage", n)
		}
		// When S3 is enabled, also migrate any cached images from a previous
		// local PocketBase storage directory.
		if app.Settings().S3.Enabled {
			localStorageCache := filepath.Join(dataDir, "storage", "cache", "images")
			if n, err := imgCache.ImportLocalStorageDir(localStorageCache); err != nil {
				log.Printf("Warning: local image cache migration to S3 failed: %v", err)
			} else if n > 0 {
				log.Printf("Cache: migrated %d local images to S3 storage", n)
			}
		}
	}

	h := handlers.New(database, tmdbClient, auth.NewSessionStore(database), dataDir)

	mux := http.NewServeMux()

	// SPA (PocketBase JS SDK) + JSON APIs. The legacy HTMX page routes are no
	// longer mounted; setup, auth, imports and admin are handled by the SPA.
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "web/spa/index.html")
	})
	// Legacy email link paths (pre-SPA) and path-based magic links -> SPA routes.
	mux.HandleFunc("GET /magic-login", legacyHashRedirect("/magic-login"))
	mux.HandleFunc("GET /auth/magic", legacyHashRedirect("/magic-login"))
	mux.HandleFunc("GET /reset-password", legacyHashRedirect("/reset-password"))
	mux.HandleFunc("GET /invite", legacyHashRedirect("/invite"))
	spaFS := http.StripPrefix("/spa/", http.FileServer(http.Dir("web/spa")))
	mux.Handle("GET /spa/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		spaFS.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /api/status", h.APIStatus)
	mux.HandleFunc("POST /api/setup", h.APISetup)
	mux.HandleFunc("POST /api/magic-login", h.APIMagicLogin)
	mux.HandleFunc("GET /api/auth/magic", h.APIMagicAuth)
	mux.HandleFunc("GET /api/invite", h.APIInviteGet)
	mux.HandleFunc("POST /api/invite", h.APIInviteAccept)
	mux.HandleFunc("GET /api/me", h.APIMeGet)
	mux.HandleFunc("POST /api/me", h.APIMeSave)
	mux.HandleFunc("POST /api/import", h.APIImportTVTime)
	mux.HandleFunc("GET /api/import/history", h.APIHistoryList)
	mux.HandleFunc("POST /api/import/history", h.APIHistoryAnalyze)
	mux.HandleFunc("GET /api/import/history/{id}", h.APIHistoryGet)
	mux.HandleFunc("POST /api/import/history/{id}/change/{cid}", h.APIHistoryUpdateChange)
	mux.HandleFunc("POST /api/import/history/{id}/apply", h.APIHistoryApply)
	mux.HandleFunc("DELETE /api/import/history/{id}", h.APIHistoryDelete)
	mux.HandleFunc("GET /api/import/history/{id}/tmdb", h.APIHistoryTMDBSearch)
	mux.HandleFunc("POST /api/import/history/{id}/resolve", h.APIHistoryResolve)
	mux.HandleFunc("GET /api/continue-watching/json", h.APIContinueWatchingJSON)
	mux.HandleFunc("GET /api/upcoming", h.APIUpcomingJSON)
	mux.HandleFunc("GET /api/timeline/json", h.APITimelineJSON)
	mux.HandleFunc("GET /api/calendar/json", h.APICalendarJSON)
	mux.HandleFunc("GET /api/tmdb/search", h.APITMDBSearch)
	mux.HandleFunc("GET /api/admin", h.APIAdminGet)
	mux.HandleFunc("POST /api/admin", h.APIAdminSave)
	mux.HandleFunc("POST /api/admin/invites", h.APIAdminInvite)
	mux.HandleFunc("DELETE /api/admin/invites/{id}", h.APIAdminRevokeInvite)
	mux.HandleFunc("POST /api/admin/users/{id}/block", h.APIAdminToggleBlock)
	mux.HandleFunc("DELETE /api/admin/users/{id}", h.APIAdminDeleteUser)

	// API: TMDB and episode actions used by the SPA
	mux.HandleFunc("POST /api/shows/{id}/fetch-tmdb", h.APIFetchTMDB)
	mux.HandleFunc("POST /api/shows/{id}/fill-aired", h.APIFillAired)
	mux.HandleFunc("POST /api/tmdb/fetch-all", h.APIFetchAllTMDB)
	mux.HandleFunc("POST /api/tmdb/add-show", h.APIAddShowFromTMDB)
	mux.HandleFunc("POST /api/tmdb/add-movie", h.APIAddMovieFromTMDB)

	// Static files
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		http.ServeFile(w, r, "web/static/sw.js")
	})
	// Cached images served from PocketBase filesystem
	if imgCache != nil {
		mux.Handle("GET /static/cache/images/", imgCache.Handler())
	} else {
		mux.HandleFunc("GET /static/cache/images/", http.NotFound)
	}

	// API Keys
	mux.HandleFunc("POST /api/keys", h.APICreateKey)
	mux.HandleFunc("DELETE /api/keys/{id}", h.APIDeleteKey)

	// MCP endpoint (registered as a native PocketBase router route)
	mcpSrv := mcpserver.New(database, tmdbClient)

	// Mount the existing app routes on PocketBase's router. Specific
	// PocketBase routes (/api/collections/..., /api/files, ...) take precedence.
	// Admin UI and admin-only PocketBase APIs are blocked on the public port and
	// served only by the optional separate admin listener.
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// The default PB installer link points to /_/ on the public port (blocked
		// here); create the first superuser with watchdog or on the admin port.
		se.InstallerFunc = nil
		se.Router.BindFunc(func(e *core.RequestEvent) error {
			if routeguard.IsAdminPath(e.Request.URL.Path) {
				return e.NotFoundError("Not found", nil)
			}
			return e.Next()
		})
		se.Router.Any("/mcp", apis.WrapStdHandler(mcpSrv.Handler())).
			Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		handler := securityHeadersMiddleware(loggingMiddleware(setupMiddleware(mux, database)))
		se.Router.Any("/{path...}", apis.WrapStdHandler(handler)).
			Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		return se.Next()
	})

	// Optional PocketBase admin listener (separate port; not exposed on the
	// public port). Only PocketBase admin UI/API is served here.
	var adminSrv *http.Server
	if strings.TrimSpace(adminAddr) != "" {
		adminMux, err := newAdminMux(app)
		if err != nil {
			log.Fatalf("Failed to build PocketBase admin router: %v", err)
		}
		adminSrv = &http.Server{
			Addr:              adminAddr,
			Handler:           adminMux,
			ReadTimeout:       5 * time.Minute,
			WriteTimeout:      5 * time.Minute,
			ReadHeaderTimeout: time.Minute,
		}
		go func() {
			log.Printf("PocketBase admin UI listening on %s/_/", adminAddr)
			if err := adminSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("PocketBase admin server error: %v", err)
			}
		}()
	}

	if strings.TrimSpace(adminAddr) != "" {
		log.Printf("Listening on %s (PocketBase admin UI: %s/_)", addr, adminAddr)
	} else {
		log.Printf("Listening on %s (PocketBase admin UI disabled)", addr)
	}

	// Graceful shutdown via PocketBase's terminate hook.
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")
		if adminSrv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = adminSrv.Shutdown(ctx)
			cancel()
		}
		ev := &core.TerminateEvent{App: app}
		_ = app.OnTerminate().Trigger(ev, func(e *core.TerminateEvent) error {
			return e.App.ClearBootstrap()
		})
	}()

	if err := apis.Serve(app, apis.ServeConfig{
		HttpAddr:        addr,
		ShowStartBanner: false,
		AllowedOrigins:  []string{"*"},
	}); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
	log.Println("Server stopped")
}
