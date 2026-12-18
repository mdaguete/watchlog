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

**Total: 98.2% of statements** (all internal packages >= 95%).

| Package | Coverage |
|---------|----------|
| `internal/handlers` | 99.3% |
| `internal/db` | 98.2% |
| `internal/cache` | 98.1% |
| `internal/importer` | 95.8% |
| `internal/mcp` | 99.3% |
| `internal/mail` | 99.3% |
| `internal/worker` | 97.5% |
| `internal/pbapp` | 96.1% |
| `internal/pbmigrations` | 96.6% |
| `internal/auth` | 95.8% |
| `internal/tmdb` | 99.3% |
| `internal/i18n` | 100.0% |
| `internal/ratelimit` | 95.2% |

## Test suites

- `internal/db/*_test.go`: collections/migrations, legacy `watchlog.db` importer, repository queries,
  settings/auth tokens/magic links/invitations/API keys, shows/movies/episodes/seasons, timeline/calendar,
  import batches, native PocketBase backups, error paths.
- `internal/pbapp/pbapp_test.go`, `extra_test.go`: collection rules, PB REST auth/registration/blocked hooks,
  episode/movie hooks (counters, archive, stats), view collections, native password reset flow,
  startup mail config migration, hook/error branches.
- `internal/pbmigrations/*_test.go`: migrations create collections/views/rules/template, down
  migrations, helper lookups, error paths.
- `internal/handlers/*_test.go`: SPA JSON API (status/me/dashboard/timeline/calendar/upcoming/search,
  setup, magic link, invitations, imports, admin), legacy API/page handlers, TMDB handlers with a fake
  TMDB server, SSE import, error/HX branches.
- `internal/mail/*_test.go`: PocketBase SMTP sync + native mailer send (hook intercepted), plain SMTP
  send with a fake SMTP server, TLS/STARTTLS and error paths.
- `internal/tmdb/client_test.go`, `extra_test.go`: all TMDB client methods with an `httptest` fake API.
- `internal/worker/*_test.go`: upcoming cache, show refresh, provider cache, full TMDB refresh,
  refresher lifecycle, error branches.
- `internal/mcp/*_test.go`: helper functions, server construction, tool handlers with scopes and a
  fake TMDB server, error paths.
- `internal/cache/cache_test.go`: local path/exists/download/cache-all and error branches.
- `internal/auth/*_test.go`: password hashing, token store, cookies, token generation, error paths.
- `internal/i18n/*_test.go`, `internal/ratelimit/*_test.go`.
- `web/spa/app.js`: validated with `bun build`.

## Legacy HTMX cleanup

The duplicate legacy Netflix-history HTMX handlers (`internal/handlers/history_import.go` and
`history_reconcile.go` handler methods) were removed; the SPA JSON equivalents live in
`internal/handlers/spa_import.go`. Legacy templates/handlers still used by existing API compatibility
tests remain in the repository but are not mounted as page routes.
