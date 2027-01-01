# SPA frontend (PocketBase JS SDK)

The web UI at `/` is a single page app (`web/spa/`) built with vanilla ES modules and the
[PocketBase JS SDK](https://github.com/pocketbase/js-sdk) (vendored at `web/spa/pocketbase.es.js`).
It talks directly to PocketBase's native REST API for auth and per-user collections, and uses
WatchLog's JSON API only for features that require TMDB/aggregation logic.

Legacy Go-template + HTMX pages/handlers and `web/templates/` have been removed; the SPA is the only frontend.

## Files

| File | Purpose |
|------|---------|
| `web/spa/index.html` | SPA shell (Tailwind CDN, manifest/icons, loads `app.js`) |
| `web/spa/app.js` | Hash router + pages + actions using PocketBase JS SDK |
| `web/spa/styles.css` | Editorial styles + dark mode overrides |
| `web/spa/pocketbase.es.js` | Vendored PocketBase JS SDK v0.29.0 |
| `web/spa/` | Served by Go at `/spa/`; `/` serves `index.html` |

## Routes (hash router)

- `#/setup` (rendered automatically while `setup_complete=false`) — SPA first-run setup wizard
- `#/forgot-password` — native PocketBase password reset (`pb.collection('users').requestPasswordReset`)
- `#/reset-password?token=...` — native PocketBase confirm reset (`confirmPasswordReset`)
- `#/magic-login` — magic-link request/consume (custom magic_links collection + PB mailer)
- `#/invite?token=...` — invitation acceptance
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
- `#/import` — TVTime ZIP import (`POST /api/import`)
- `#/import/history` — Netflix history upload + batch list
- `#/import/history/:id` — batch review: toggle/date changes, apply/delete, TMDB reconciliation

The legacy HTMX page routes and handlers/templates have been removed from `cmd/server/main.go`
and `internal/handlers`; the SPA handles setup, auth, imports, settings and admin.

## Images / cache

All TMDB image URLs in the SPA are routed through `/static/cache/images/...` (helper `imgUrl` in
`app.js`). The server serves them from PocketBase's filesystem and downloads/caches cache misses on
demand into PocketBase storage (`<datadir>/storage/cache/images/` or S3 if configured). See
[docs/database.md](database.md#image-cache-pocketbase-filesystem).

## Themes

Settings → Theme offers `system`, `light`, `dark` and **`ios`**. The `ios` theme applies a native
iOS "Liquid Glass" look (SF system typography, soft gradient wallpaper, translucent layered glass
cards with frosted blur/saturation, specular edges, floating glass controls, gradient iOS blue
buttons, frosted sticky navigation bar, rounded bottom-sheet mobile nav and safe-area padding)
and follows the system light/dark appearance. It is stored in `users.theme` and applied via the
`theme-ios` class in `web/spa/styles.css`; `index.html` applies it before first paint from
`localStorage`. SPA assets are served with `Cache-Control: no-cache` and versioned query strings
to avoid stale CSS/JS after updates.

## Native PocketBase usage

### Auth (PB JS SDK)

- Login: `pb.collection('users').authWithPassword(identity, password)` (identity accepts email or username).
  The login screen honors `/api/status` (`auth_default_login`, `auth_password`, `auth_magic_link`):
  magic link is the primary form when it is the default or password login is disabled; password is
  only shown when enabled.
- Register: `pb.collection('users').create({username, email, password, passwordConfirm})`
  - `users` auth collection has `createRule = ""`; a Go hook enforces `auth_registration` and assigns
    sequential numeric IDs/default fields.
- Password reset: **native PocketBase** `requestPasswordReset(email)` + `confirmPasswordReset(token, password, passwordConfirm)`;
  the collection's `ResetPasswordTemplate` points to `{APP_URL}/#/reset-password?token={TOKEN}`
  (`internal/pbmigrations/native_auth.go`) and email is sent by the PocketBase mailer.
- Magic login: custom `magic_links` collection, JSON endpoints `/api/magic-login` + `/api/auth/magic`,
  email sent through the PocketBase mailer. The emailed link uses a path-based
  `/magic-login?token=...` URL (absolute from `watchlog_url`, falling back to the request host/proto)
  which redirects to `/#/magic-login?token=...`; legacy `/auth/magic?token=...` links are also
  redirected. Magic login accepts a username or email as identity.
- Invitations: custom `invitations` collection, JSON endpoints `/api/invite` (GET/POST).
- OIDC (OpenID Connect): native PocketBase OAuth2 provider `oidc` configured from
  the admin settings (`auth_oidc`, `oidc_issuer`, `oidc_client_id`,
  `oidc_client_secret`, `oidc_display_name`). `internal/auth/oidc.go` performs
  issuer discovery and syncs the provider into the `users` collection. The SPA
  login button calls `pb.collection('users').authWithOAuth2({ provider: 'oidc' })`
  (PKCE, redirect URI `/api/oauth2-redirect`). New users are auto-provisioned via
  OIDC only; existing users are linked by email (case-insensitive, even when the
  IdP does not mark it verified); admin status can be mapped from a groups claim
  (`users.is_admin`); blocked users are rejected by
  `OnRecordAuthWithOAuth2Request`. When OIDC is the only login method, the
  login/register tabs are hidden. See [oidc.md](oidc.md).
- Setup: SPA wizard posts `/api/setup` step 1 (admin account) and step 2 (server/auth config).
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
- `OnRecordAuthWithOAuth2Request("users")` — rejects disabled OIDC / non-`oidc` providers / blocked
  users; links existing accounts by email (case-insensitive), syncs `is_admin` from the configured
  groups claim/admin groups, and assigns a unique fallback `username` for new OIDC accounts.
- `OnRecordCreateRequest("users")` — allows PocketBase's internal OAuth2 user creation
  (`RequestInfoContextOAuth2`) and blocks regular registration when `auth_registration=disabled`.
- `OnRecordAfterCreateSuccess("episodes")` — increments `user_shows.episodes_seen`, updates
  `updated_at`, clears `snoozed_until`, auto-archives completed ended/canceled shows, syncs
  `watch_stats`.
- `OnRecordAfterDeleteSuccess("episodes")` — decrements `episodes_seen`, auto-unarchives, syncs stats.
- `OnRecordAfterUpdateSuccess("episodes")` — syncs stats.
- `OnRecordAfter{Create,Update,Delete}Success("user_movies")` — syncs stats.

Because hooks only run for PocketBase record API writes, legacy raw-SQL handlers keep working
unchanged.

### SPA direct SDK writes and reads

The SPA uses the SDK directly for:

- listing `shows`, `movies`, `user_shows`, `user_movies`, `episodes`, `season_episodes`,
  `episode_details`, `provider_cache`;
- marking/unmarking episodes (`episodes` create/delete) and seasons (bulk create/delete);
- favorite/archive/follow (`user_shows` create/update);
- watchlist/watched movie state and watched dates (`user_movies` create/update);
- dashboard aggregates via **view collection `dashboard_stats`**;
- timeline and calendar via **view collection `timeline_items`**;
- upcoming episodes via **view collection `upcoming_items`**;
- monthly stats via `watch_stats` collection;
- login/register/logout/password reset;
- realtime subscriptions to `episodes`, `user_movies`, `user_shows`, `shows`, `movies`,
  `season_episodes`, `episode_details` and `upcoming_cache` to refresh the current view.

## JSON API used by the SPA

Custom endpoints in `internal/handlers/spa_api.go` (all require auth via PB bearer token except
`/api/status`):

| Method | Endpoint | Purpose |
|--------|----------|---------|
| GET | `/api/status` | setup/auth/OIDC/TMDB flags (`auth_oidc`, `oidc_display_name`) |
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
| POST | `/api/setup` | SPA setup wizard (step 1 admin, step 2 config) |
| POST | `/api/magic-login`, GET `/api/auth/magic` | magic login request/consume |
| GET/POST | `/api/invite` | invitation info/accept |
| POST | `/api/import` | TVTime ZIP import |
| GET/POST | `/api/import/history` | Netflix history batch list/analyze |
| GET/DELETE | `/api/import/history/{id}` | batch detail/delete |
| POST | `/api/import/history/{id}/change/{cid}` | toggle/date a change |
| POST | `/api/import/history/{id}/apply` | apply batch (native PB backup first) |
| GET/POST | `/api/import/history/{id}/tmdb`, `/resolve` | TMDB search/reconcile unmatched |

## Tests

- `internal/pbapp/pbapp_test.go` — native collection rules, PB REST auth/registration/blocked hooks,
  episode/movie record hooks updating counters/archive/stats, view collections, native password reset,
  startup mail config migration.
- `internal/pbmigrations/migrations_test.go` — migrations create collections/views/rules/template.
- `internal/mail/pocketbase_test.go` — SMTP sync + PocketBase mailer send via `OnMailerSend`.
- `internal/handlers/spa_api_test.go` — JSON SPA endpoints, bearer-token auth, profile update,
  dashboard/timeline/calendar/upcoming/search, setup, magic link, invite, imports (TVTime ZIP + Netflix
  history + native backup), admin settings/users/invites.
- `internal/cache/cache_test.go` — image cache.
- `internal/db` tests — PocketBase collections/migrations, legacy `watchlog.db` import, repository
  queries, native backups.
- `bun build web/spa/app.js --external '/spa/pocketbase.es.js'` — SPA JS syntax/bundle check.

## Notes / legacy

- All former HTML pages (login/setup/reset/magic/invite/import/history/admin) are now SPA hash
  routes; no server-rendered HTML templates remain.
- MCP (`/mcp`), TMDB worker/cron, importer and watchdog CLI are unchanged.
