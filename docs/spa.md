# SPA frontend (PocketBase JS SDK)

The web UI at `/` is a single page app (`web/spa/`) built with vanilla ES modules and the
[PocketBase JS SDK](https://github.com/pocketbase/js-sdk) (vendored at `web/spa/pocketbase.es.js`).
It talks directly to PocketBase's native REST API for auth and per-user collections, and uses
WatchLog's JSON API only for features that require TMDB/aggregation logic.

The legacy Go-template + HTMX pages/handlers remain in `web/templates/` and `internal/handlers/`
for backwards compatibility and existing tests, but the primary frontend is the SPA.

## Files

| File | Purpose |
|------|---------|
| `web/spa/index.html` | SPA shell (Tailwind CDN, manifest/icons, loads `app.js`) |
| `web/spa/app.js` | Hash router + pages + actions using PocketBase JS SDK |
| `web/spa/styles.css` | Editorial styles + dark mode overrides |
| `web/spa/pocketbase.es.js` | Vendored PocketBase JS SDK v0.29.0 |
| `web/spa/` | Served by Go at `/spa/`; `/` serves `index.html` |

## Routes (hash router)

- `#/` — dashboard: continue watching, new seasons, quick stats
- `#/shows` — library with filters (all/favorites/archived) and sorting (recent/name)
- `#/shows/:id` — show detail, seasons/episodes, mark/unmark episodes/seasons, favorite/archive,
  refresh TMDB metadata, fill aired, streaming providers
- `#/movies` — watchlist + watched movies
- `#/movies/:id` — movie detail, mark watched/unwatch, watched date, providers
- `#/timeline` — watched history grouped by day
- `#/stats` — summary counters + monthly activity
- `#/calendar?month=YYYY-MM` — monthly calendar
- `#/upcoming` — upcoming episodes
- `#/search` — unified local + TMDB search, add shows/movies
- `#/settings` — language/theme/region/email, API keys (MCP), links to imports/magic login/PB admin
- `#/admin` — admin settings, users (block/delete), invitations (create/revoke)

First-run setup still uses the existing `/setup` wizard; `/` redirects there until
`setup_complete=true`.

## Native PocketBase usage

### Auth (PB JS SDK)

- Login: `pb.collection('users').authWithPassword(identity, password)` (identity accepts email or username).
- Register: `pb.collection('users').create({username, email, password, passwordConfirm})`
  - `users` auth collection has `createRule = ""`; a Go hook enforces `auth_registration` and assigns
    sequential numeric IDs/default fields.
- Token: stored by the SDK in `localStorage`; every SDK request sends `Authorization: <token>`.
- Custom JSON API calls in `app.js` send `Authorization: Bearer <token>`; `auth.GetSessionToken`
  accepts both the bearer header and the legacy `watchlog_session` cookie.
- Blocked users are rejected by Go hooks on `OnRecordAuthWithPasswordRequest` and
  `OnRecordAuthRequest` (and by `db.ValidateAuthToken`).

### Collection API rules

Defined in `internal/pbmigrations/migrations.go` and re-applied/upgraded by
`internal/pbmigrations/rules.go`:

| Collection | Rules |
|------------|-------|
| `shows`, `movies`, `upcoming_cache`, `season_episodes`, `episode_details`, `provider_cache` | list/view: `@request.auth.id != ''`; writes: superuser |
| `user_shows`, `episodes`, `user_movies` | full CRUD: `user_id = @request.auth.id` |
| `watch_stats`, `show_progress` | list/view: `user_id = @request.auth.id`; writes: superuser/hooks |
| `api_keys` | list/view/delete: `user_id = @request.auth.id`; writes: custom API |
| `settings`, `magic_links`, `invitations`, `import_*` | superuser only |
| `users` | create: public (hook-gated); read/update/delete: superuser |

Record IDs are numeric strings; PB-generated IDs use fixed 15-digit numbers starting with 1–9
(`[1-9][0-9]{14}`) so they are safe as int64 and JavaScript numbers, while legacy/sequential IDs
remain compatible.

### Go record hooks (`internal/pbapp/hooks.go`)

Registered when the embedded PocketBase app bootstraps:

- `OnRecordCreateRequest("users")` — blocks registration when `auth_registration=disabled`.
- `OnRecordCreate("users")` — defaults `lang=es`, `theme=system`, `blocked=false`, sequential numeric ID.
- `OnRecordAuthWithPasswordRequest("users")` / `OnRecordAuthRequest("users")` — reject blocked users
  and password login when `auth_password=disabled`.
- `OnRecordAfterCreateSuccess("episodes")` — increments `user_shows.episodes_seen`, updates
  `updated_at`, clears `snoozed_until`, auto-archives completed ended/canceled shows, syncs
  `watch_stats`.
- `OnRecordAfterDeleteSuccess("episodes")` — decrements `episodes_seen`, auto-unarchives, syncs stats.
- `OnRecordAfterUpdateSuccess("episodes")` — syncs stats.
- `OnRecordAfter{Create,Update,Delete}Success("user_movies")` — syncs stats.

Because hooks only run for PocketBase record API writes, legacy raw-SQL handlers keep working
unchanged.

### SPA direct SDK writes

The SPA uses the SDK directly for:

- listing `shows`, `movies`, `user_shows`, `user_movies`, `episodes`, `season_episodes`,
  `episode_details`, `provider_cache`;
- marking/unmarking episodes (`episodes` create/delete) and seasons (bulk create/delete);
- favorite/archive/follow (`user_shows` create/update);
- watchlist/watched movie state and watched dates (`user_movies` create/update);
- login/register/logout.

## JSON API used by the SPA

Custom endpoints in `internal/handlers/spa_api.go` (all require auth via PB bearer token except
`/api/status`):

| Method | Endpoint | Purpose |
|--------|----------|---------|
| GET | `/api/status` | setup/auth/TMDB flags |
| GET | `/api/me` | profile, preferences, API keys, is_admin |
| POST | `/api/me` | update lang/theme/region/email |
| GET | `/api/continue-watching/json?page=N` | continue watching + new seasons |
| GET | `/api/upcoming` | upcoming episodes cache |
| GET | `/api/timeline/json` | timeline items (`before`, `from`, `to`, `limit`) |
| GET | `/api/calendar/json?month=YYYY-MM` | watched items in a month |
| GET | `/api/tmdb/search?q=...` | local library + TMDB results |
| GET/POST | `/api/admin` | admin settings |
| POST | `/api/admin/invites` | create invitation |
| DELETE | `/api/admin/invites/{id}` | revoke invitation |
| POST | `/api/admin/users/{id}/block` | toggle user block |
| DELETE | `/api/admin/users/{id}` | delete user |
| GET/POST | `/api/keys` | list/create API keys (existing) |
| DELETE | `/api/keys/{id}` | delete API key (existing) |
| POST | `/api/tmdb/add-show`, `/api/tmdb/add-movie`, `/api/shows/{id}/fetch-tmdb`, `/api/shows/{id}/fill-aired` | existing TMDB actions |

## Tests

- `internal/pbapp/pbapp_test.go` — native collection rules, PB REST auth/registration/blocked hooks,
  episode/movie record hooks updating counters/archive/stats.
- `internal/handlers/spa_api_test.go` — JSON SPA endpoints, bearer-token auth, profile update,
  dashboard/timeline/calendar/upcoming/search, admin settings/users/invites.
- `internal/db` tests — PocketBase collections/migrations, legacy `watchlog.db` import, repository
  queries.
- `bun build web/spa/app.js --external '/spa/pocketbase.es.js'` — SPA JS syntax/bundle check.

## Notes / legacy

- Old HTML pages (`/login`, `/setup`, `/forgot-password`, `/magic-login`, `/invite`, `/import`,
  `/import/history`, `/admin` server-rendered) still exist and are linked from the SPA where
  needed (setup wizard, magic link/reset flows, imports).
- The old server-rendered `/admin` and HTMX pages are not the primary UI anymore.
- MCP (`/mcp`), TMDB worker/cron, importer and watchdog CLI are unchanged.
