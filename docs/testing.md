# Testing & coverage

## Commands

```bash
# all tests
make test
# or
go test ./internal/... ./cmd/...

# coverage profile + total
make coverage
# or
go test -coverprofile=coverage.out ./internal/...
go tool cover -func=coverage.out | tail -1

# SPA syntax/bundle check
bun build web/spa/app.js --outfile /tmp/app-check.js --external '/spa/pocketbase.es.js'
```

## Current coverage

**Total: 98.0% of statements** (all internal packages >= 95%).

| Package | Coverage |
|---------|----------|
| `internal/handlers` | 98.4% |
| `internal/db` | 98.7% |
| `internal/cache` | 98.6% |
| `internal/backup` | 97.4% |
| `internal/importer` | 95.8% |
| `internal/mcp` | 99.3% |
| `internal/mail` | 99.3% |
| `internal/worker` | 97.5% |
| `internal/pbapp` | 95.5% |
| `internal/pbmigrations` | 96.3% |
| `internal/auth` | 97.1% |
| `internal/tmdb` | 99.3% |
| `internal/i18n` | 100.0% |
| `internal/ratelimit` | 95.2% |
| `internal/routeguard` | 100.0% |

## Test suites

- `internal/db/*_test.go`: collections/migrations, legacy `watchlog.db` importer, repository queries,
  settings/auth tokens/magic links/invitations/API keys, shows/movies/episodes/seasons, timeline/calendar,
  import batches, native PocketBase backups, error paths.
- `internal/pbapp/pbapp_test.go`, `extra_test.go`, `s3_test.go`: collection rules, PB REST
  auth/registration/blocked hooks, S3 env config, backup exclusion hook, episode/movie hooks
  (counters, archive, stats), view collections, native password reset flow, startup mail config
  migration, hook/error branches.
- `internal/pbmigrations/*_test.go`: migrations create collections/views/rules/template, down
  migrations, helper lookups, error paths.
- `internal/handlers/*_test.go`: SPA JSON API (status/me/dashboard/timeline/calendar/upcoming/search,
  setup, magic link, invitations, imports, admin), TMDB handlers with a fake TMDB server, error
  branches. Legacy HTMX handlers/templates/tests have been removed.
- `internal/mail/*_test.go`: PocketBase SMTP sync + native mailer send (hook intercepted), plain SMTP
  send with a fake SMTP server, TLS/STARTTLS and error paths.
- `internal/tmdb/client_test.go`, `extra_test.go`: all TMDB client methods with an `httptest` fake API.
- `internal/worker/*_test.go`: upcoming cache, show refresh, provider cache, full TMDB refresh,
  refresher lifecycle, error branches.
- `internal/mcp/*_test.go`: helper functions, server construction, tool handlers with scopes and a
  fake TMDB server, error paths.
- `internal/backup/backup_test.go`: daily backup creation/upload to PocketBase filesystem, pruning,
  recursion exclusion and error branches.
- `internal/cache/cache_test.go`: PocketBase filesystem cache (Ensure/Exists/CacheAll/Handler), on-demand
  serving, legacy local cache import + cleanup, local-storage-to-S3 migration, and error branches.
- `cmd/server/main_test.go`: server config flags/env (`-addr`, `-admin-addr`, `ADMIN_ADDR`, `-datadir`)
  and the separate PocketBase admin listener mux (`/_/`, `/_`, admin API, health).
- `internal/routeguard/routeguard_test.go`: admin path classification (blocked vs allowed routes).
- `internal/auth/*_test.go`: password hashing, token store, cookies, token generation, error paths.
- `internal/i18n/*_test.go`, `internal/ratelimit/*_test.go`.
- `web/spa/app.js`: validated with `bun build`.

## Legacy HTMX cleanup

All legacy HTML templates (`web/templates/`), page/form handlers and old HX/HTML API routes have
been removed. The SPA JSON equivalents live in `internal/handlers/spa_api.go` and `spa_import.go`.
