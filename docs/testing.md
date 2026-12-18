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

## Current coverage (per package)

| Package | Coverage |
|---------|----------|
| `internal/ratelimit` | 95.2% |
| `internal/i18n` | 94.4% |
| `internal/cache` | 90.6% |
| `internal/tmdb` | 89.2% |
| `internal/importer` | 88.7% |
| `internal/pbmigrations` | 87.0% |
| `internal/db` | 80.1% |
| `internal/auth` | 79.2% |
| `internal/pbapp` | 74.8% |
| `internal/mail` | 74.5% |
| `internal/worker` | 69.0% |
| `internal/handlers` | 67.5% |
| `internal/mcp` | 44.0% |
| **Total** | **77.8%** |

The 95% global coverage target is **not yet reached**; remaining gaps are mostly error branches
and legacy HTML/HTMX handlers in `internal/handlers`, error paths in `internal/db`, and MCP tool
handler branches in `internal/mcp`.

## Test suites

- `internal/db/*_test.go`: collections/migrations, legacy `watchlog.db` importer, repository queries,
  settings/auth tokens/magic links/invitations/API keys, shows/movies/episodes/seasons, timeline/calendar,
  import batches, native PocketBase backups.
- `internal/pbapp/pbapp_test.go`: collection rules, PB REST auth/registration/blocked hooks,
  episode/movie hooks (counters, archive, stats), view collections, native password reset flow,
  startup mail config migration, collection names.
- `internal/pbmigrations/migrations_test.go`: migrations create collections/views/rules/template,
  down migrations, helper lookups.
- `internal/handlers/*_test.go`: SPA JSON API (status/me/dashboard/timeline/calendar/upcoming/search,
  setup, magic link, invitations, imports, admin), legacy API/page handlers, TMDB handlers with a fake
  TMDB server, SSE import.
- `internal/mail/pocketbase_test.go`, `internal/mail/send_test.go`: PocketBase SMTP sync + native
  mailer send (hook intercepted), plain SMTP send with a fake SMTP server, error paths.
- `internal/tmdb/client_test.go`: all TMDB client methods with an `httptest` fake API.
- `internal/worker/worker_test.go`: upcoming cache, show refresh, provider cache, full TMDB refresh,
  refresher lifecycle.
- `internal/mcp/server_test.go`: helper functions, server construction, tool handlers with scopes and
  a fake TMDB server.
- `internal/cache/cache_test.go`: local path/exists/download/cache-all.
- `internal/auth/auth_test.go`: password hashing, token store, cookies, token generation.
- `internal/i18n/i18n_test.go`, `internal/ratelimit/ratelimit_test.go`.
- `web/spa/app.js`: validated with `bun build`.
