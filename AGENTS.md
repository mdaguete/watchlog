# AGENTS.md

Project context for AI agents and developers.

## Overview

WatchLog is a self-hosted replacement for TVTime. Multi-user TV show and movie tracking app. Data imported from TVTime CSV export, enriched with TMDB metadata.

## Architecture

```
┌─────────────┐     ┌──────────────────────┐     ┌────────────────────┐
│   Browser   │────▶│ Go Server            │────▶│ Embedded PocketBase│
│  HTMX+TW   │◀────│ net/http mux + PB    │◀────│ SQLite collections │
└─────────────┘     │ router/admin/cron    │     └────────────────────┘
                    └──────────┬───────────┘
                               │
                        ┌──────▼───────┐
                        │   TMDB API   │
                        │   (v3 REST)  │
                        └──────────────┘
```

- **Go monolith**: single binary (HTTP server + API + frontend), embedded PocketBase v0.43+ (Go framework) for collections, auth, REST API, admin UI (`/_/` on separate `-admin-addr` port) and cron
- **Database**: PocketBase `data.db` (SQLite WAL, pure Go driver, no CGO). Domain collections are defined by PocketBase Go migrations in `internal/pbmigrations`; numeric string record IDs preserve the legacy int64 IDs
- **Legacy data**: `watchlog.db` is auto-imported into PocketBase collections on first start (`internal/db/legacy.go`)
- **Frontend**: SPA in `web/spa/` using the PocketBase JS SDK (vendored) + Tailwind CDN, hash router, no build step. Legacy HTMX templates and page handlers have been removed.
- **Templates**: none — all UI is in `web/spa/` (Go HTML templates removed)
- **Auth**: PocketBase `users` auth collection; SPA uses `authWithPassword`/`create` from the JS SDK and sends the PB token as `Authorization: Bearer` (legacy cookie `watchlog_session` still accepted). Go hooks enforce blocked users/registration/password-login settings.
- **Collection rules + hooks**: per-user collection rules allow the SPA SDK direct access (`user_id = @request.auth.id`); episode/movie hooks update counters, auto-archive and watch stats. See `internal/pbapp/hooks.go`, `internal/pbmigrations/rules.go`, `docs/spa.md`.

## Conventions

- **Module**: `github.com/mdaguete/watchlog`
- **Errors**: `log.Printf`, no panic
- **API**: JSON for `/api/*`, HTML for web pages; handlers detect `HX-Request` for fragments
- **JS fetch**: episode mark/unmark uses `fetch()` with JSON body (not htmx.ajax)
- **Logs**: middleware logs (method, path, status, duration), actions prefixed `ACTION:`
- **Tests**: stdlib `testing`, temp PocketBase data dirs, no external test frameworks
- **Input validation**: `parsePathID` helper on all path IDs (returns 400)
- **Authorization**: `requireAuth` on every handler, ownership checks on list/item operations

## Key Files

| File | Responsibility |
|------|---------------|
| `cmd/server/main.go` | Entrypoint, routes, middleware, template loading |
| `cmd/watchdog/main.go` | Admin CLI (user/config/db management) |
| `internal/pbapp/pbapp.go` | Embedded PocketBase app bootstrap |
| `internal/pbapp/hooks.go` | Native PocketBase hooks (auth guards, episode/movie counters, stats) |
| `internal/pbmigrations/migrations.go` | PocketBase Go migrations (collections schema) |
| `internal/pbmigrations/rules.go` | Collection API rules + numeric ID pattern upgrade |
| `internal/pbmigrations/views.go` | Native view collections (`dashboard_stats`, `timeline_items`) |
| `internal/pbmigrations/native_auth.go` | PocketBase native password-reset email template |
| `internal/handlers/spa_import.go` | SPA JSON import endpoints (TVTime ZIP + Netflix history) |
| `web/spa/` | SPA frontend (PocketBase JS SDK, hash router) |
| `internal/handlers/spa_api.go` | JSON endpoints used by the SPA |
| `internal/db/db.go` | Repository queries over PocketBase collections |
| `internal/db/legacy.go` | Auto-import of legacy `watchlog.db` |
| `internal/models/models.go` | Domain structs |
| `internal/handlers/handlers.go` | HTTP handlers (API + pages) |
| `internal/tmdb/client.go` | TMDB API v3 client |
| `internal/auth/auth.go` | PocketBase auth tokens, password hashing, cookies |
| `internal/mail/pocketbase.go` | Sync SMTP to PocketBase settings + send via PocketBase mailer |
| `internal/worker/upcoming.go` | Background worker (upcoming episodes) |
| `internal/mcp/server.go` | MCP server + auth |
| `web/spa/` | SPA shell, app.js, styles, PocketBase JS SDK |
| `Dockerfile` | Multi-stage distroless container |
| `.goreleaser.yaml` | Release builds (linux/darwin × amd64/arm64) |
| `Makefile` | Dev commands, build, release |

## Useful Commands

```bash
nix develop                              # Dev shell
make run                                 # Build and start server
go test ./internal/...                   # Run tests
make snapshot                            # GoReleaser local snapshot
docker build -t watchlog .               # Build image
./bin/watchdog --datadir /data users     # Admin CLI
```

## Deployment

```bash
# Docker (recommended)
docker run -d -p 8080:8080 -v watchlog-data:/data -e TMDB_API_KEY=key watchlog

# Binary — expects web/ directory in working directory
./bin/server
```

## Detailed Documentation

| Document | Topics |
|----------|--------|
| [docs/database.md](docs/database.md) | Schema, migrations, deadlock rules, backup, post-migration refresh, CSV importer |
| [docs/spa.md](docs/spa.md) | SPA frontend, PocketBase JS SDK, collection rules, hooks, JSON API |
| [docs/frontend.md](docs/frontend.md) | Historical frontend/design notes (HTMX pages removed; SPA in docs/spa.md) |
| [docs/tmdb.md](docs/tmdb.md) | API client, fetch/refresh operations, episode details, search, worker |
| [docs/mail.md](docs/mail.md) | Email: PocketBase native mailer, SMTP startup migration |
| [docs/oidc.md](docs/oidc.md) | OIDC/OpenID Connect login (Pocket ID), settings, hooks and flow |
| [docs/testing.md](docs/testing.md) | Test suites, commands and current coverage |
| [docs/admin.md](docs/admin.md) | Separate PocketBase admin port, route guard, Docker exposure |
| [docs/storage.md](docs/storage.md) | File storage: local vs S3 env vars, migration, admin UI |
| [docs/MCP.md](docs/MCP.md) | MCP server, tools, API key auth, agent configuration |
| [docs/CLI.md](docs/CLI.md) | watchdog admin CLI documentation |

## What It Does NOT Have

- Push notifications for new episodes
- CSRF tokens (mitigated by SameSite=Lax cookie)
