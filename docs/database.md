# Database

WatchLog uses **embedded PocketBase** (`ganigeorgiev.com/pocketbase/pocketbase`, Go framework) as its backend. PocketBase stores everything in SQLite (`data.db` + `auxiliary.db`) in the configured `-datadir`, with WAL mode and the pure Go `modernc.org/sqlite` driver (no CGO).

## Collections

Domain data lives in PocketBase collections created by Go migrations in `internal/pbmigrations/migrations.go`:

| Collection | Purpose |
|------------|---------|
| `users` | PocketBase **auth collection** (email/password, username, lang, region, theme, blocked) |
| `shows` / `movies` | Shared TMDB catalog |
| `user_shows` / `user_movies` | Per-user tracking/watch records |
| `episodes` | Per-user watched episodes |
| `watch_stats` | Monthly watch statistics |
| `show_progress` | Per-user show progress |
| `upcoming_cache` | Next airing episode cache |
| `season_episodes` / `episode_details` | TMDB season/episode metadata cache |
| `provider_cache` | Streaming availability cache per region |
| `settings` | Key/value app configuration |
| `magic_links` | Password reset / magic login tokens |
| `api_keys` | Hashed MCP API keys (`wl_` prefix, SHA-256) |
| `invitations` | User invitations |
| `import_batches` / `import_changes` / `import_unmatched` | Viewing-history import staging |
| `dashboard_stats` (view) | Per-user dashboard aggregates (owner-only rule) |
| `timeline_items` (view) | Per-user watch timeline/calendar rows (owner-only rule) |
| `upcoming_items` (view) | Per-user upcoming episodes (owner-only rule) |

- Relations use PocketBase relation fields named `user_id`, `show_id`, `movie_id`, `batch_id` (with cascade delete).
- Record IDs are **numeric strings** (custom PocketBase ID field pattern `^[0-9]+$`) so the existing int64 handler/model IDs and legacy data IDs remain compatible. New records get `MAX(id)+1`.
- Unique constraints match the old schema (e.g. `episodes(user_id, show_id, season_number, episode_number)`, `user_shows(user_id, show_id)`).
- **API rules** (`internal/pbmigrations/rules.go`): `shows`/`movies`/metadata caches are readable by any authenticated user; `user_shows`/`episodes`/`user_movies` are owner-only (`user_id = @request.auth.id`) for full CRUD; `watch_stats`/`show_progress`/`api_keys` are owner-readable; `settings`/`magic_links`/`invitations`/`import_*` stay superuser-only. `users` allows public create (hook-gated by `auth_registration`), reads/updates/deletes are superuser-only.
- **Record API writes**: `internal/db` writes now go through PocketBase Record API (`FindRecord*`, `Save`, `Delete`, transactions) with hooks/validation active; only complex read queries, `VACUUM`, and the legacy `watchlog.db` bulk importer use raw SQL.
- **Record hooks** (`internal/pbapp/hooks.go`): block/registration/password-login guards for `users`, and episode/movie counters, auto-archive and `watch_stats` sync for PocketBase record writes (SPA/admin/REST).
- PB-generated record IDs use `[1-9][0-9]{14}` (15-digit numeric) so they are safe as int64 and JS numbers; legacy/sequential IDs remain compatible.
- **Native view collections** (`internal/pbmigrations/views.go`, `views_extra.go`): `dashboard_stats`, `timeline_items` and `upcoming_items` expose aggregates/timeline/upcoming directly to the SPA via the PB SDK; the old JSON endpoints remain as fallbacks/tests.
- **Auth settings sync** (`internal/auth/pbconfig.go`): `auth_password` → `users.PasswordAuth.Enabled`; `auth_registration` → `users.CreateRule` (public vs superuser-only), synced on startup and when admin settings change.
- **Password reset template** (`internal/pbmigrations/native_auth.go`): PocketBase reset email links to `{APP_URL}/#/reset-password?token={TOKEN}` in the SPA.
- The PocketBase admin dashboard (`/_/`) and admin-only APIs are served on the separate optional admin listener (`-admin-addr` / `ADMIN_ADDR`, default `:8091`) and blocked on the public port; see [docs/admin.md](admin.md). MCP (`/mcp`) is registered as a native PocketBase router route; the remaining JSON API/SPA routes are mounted on the PocketBase router catch-all.

## Migrations

- PocketBase system + app migrations run automatically on startup (`pbapp.Bootstrap` → `RunAllMigrations`).
- Schema changes are PocketBase Go migrations registered in `core.AppMigrations`.
- PocketBase records its applied migrations in `_migrations`.

## Legacy `watchlog.db` import

- On startup, if `<datadir>/watchlog.db` exists and the `legacy_migrated` setting is not `true`, `db.MigrateLegacy` imports all old tables into PocketBase collections preserving IDs, normalizing dates, hashing plaintext API keys, and creating PocketBase auth records for users (bcrypt hashes preserved).
- The legacy file is left untouched; the marker prevents re-import. Run manually with `watchdog --datadir /data migrate-legacy [path]`.

## Date storage

- `watched_at` and other domain date columns are stored as sortable text in `2006-01-02 15:04:05` (local time, no timezone). `substr(watched_at, 1, 7)` works for monthly grouping.
- PocketBase system timestamps (`users.created`, `users.updated`) use PocketBase's `2006-01-02 15:04:05.000Z` layout; `parseDBTime` accepts both.
- Empty/NULL legacy dates are stored as `''` (PocketBase text fields are `NOT NULL DEFAULT ''`), so queries use `= ''` / `!= ''` instead of `IS NULL`.

## Deadlock Rules

**Critical**: `db.conn` is PocketBase's non-concurrent SQLite pool (single connection). Never hold a `rows` cursor open while calling `Exec` or a PocketBase record operation — read rows into a slice, close the cursor, then execute writes.

## Image cache (PocketBase filesystem)

TMDB images (posters, backdrops, stills, provider logos) are cached in **PocketBase's filesystem**
via `app.NewFilesystem()` — local `<datadir>/storage/` or S3 when configured in PocketBase settings.
Keys are stored under `cache/images/<size>/<file>`.

- `internal/cache.ImageCache` wraps the PocketBase filesystem (`Ensure`, `Exists`, `CacheAll`, `Handler`).
- SPA image URLs point to `/static/cache/images/...`; cache misses are downloaded on demand from TMDB
  and uploaded to PocketBase storage (`filesystem.System.Upload`).
- `/static/cache/images/` is served with `filesystem.System.Serve` (Range/cache headers, MIME handling).
- On startup, existing files from the legacy local `<datadir>/cache/images` directory are copied
  into PocketBase filesystem (`cache/images/...`) by `ImageCache.ImportLegacyDir` (idempotent,
  skips symlinks and files >10MB). Imported or already-present legacy files are removed and empty
  legacy directories are pruned; failed/skipped files remain for retry/inspection.
- S3 can be configured **before first start** with `S3_ENABLED=true` plus `S3_BUCKET`, `S3_REGION`,
  `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET` and optional `S3_FORCE_PATH_STYLE`
  (see [docs/storage.md](storage.md) for the full reference and examples).
  `pbapp.ApplyS3Env` writes PocketBase's native S3 settings right after bootstrap and before the
  image cache/filesystem is created; invalid config aborts startup. Unset `S3_ENABLED` leaves the
  settings stored in PocketBase unchanged; `false` disables S3.
- When S3 is enabled, `ImageCache.ImportLocalStorageDir` migrates cached images from a previous
  local PocketBase storage (`<datadir>/storage/cache/images`) to S3 (skips `.attrs`, removes
  migrated local files and empty directories; failed files remain for retry). PocketBase does not
  migrate arbitrary collection files between local storage and S3; the image cache is disposable
  and regenerated on demand.
- The cache is disposable/regenerable.

## Backup

- `db.Backup(label)` uses **PocketBase's native `app.CreateBackup(name)`**, producing a zip archive with a timestamped `watchlog-<label>-<ts>.zip` name (used by destructive operations such as history imports).
- Scheduled backups use **PocketBase's native auto backup system** (`Settings → Backups`), including its native cron job (`__pbAutoBackup__`), retention and admin UI/API list/restore:
  - `BACKUP_CRON` maps to `Settings.Backups.Cron` (default `0 4 * * *`, server local time; `off`/`disabled` clears it). If unset, existing admin-configured cron is preserved; a fresh/empty cron gets the daily default.
  - `BACKUP_KEEP` maps to `Settings.Backups.CronMaxKeep` (default `7` when the cron default is applied; unset preserves admin values).
  - Destination is PocketBase's **backups filesystem**: local `<datadir>/backups/` by default, or S3 when `S3_ENABLED=true` (the same `S3_*` variables configure both app files and `Settings.Backups.S3`). Backups are named `@auto_pb_backup_<app>_<timestamp>.zip`.
  - Manage, download and restore native backups from the PocketBase admin (`:8091/_/` → Backups) or `/api/backups` (blocked on the public port).
- `storage/backups` is excluded from backup zips via an `OnBackupCreate` hook (protects against legacy/auxiliary backups stored under app storage).

## Email

- SMTP config (`settings.smtp_url`) and public URL (`settings.watchlog_url`) are migrated on startup into PocketBase's native `SMTP`/`Meta` app settings (`internal/mail/pocketbase.go`).
- Emails (reset, magic link, invitations) are sent through `app.NewMailClient().Send(...)` (PocketBase mailer). See [docs/mail.md](mail.md).

## Auth

- PocketBase auth collection `users` with bcrypt password hashes.
- Login/register/magic link/invitation flows issue PocketBase auth JWTs (`record.NewAuthToken()`) stored in the `watchlog_session` cookie (30-day token duration).
- `auth.SessionStore` validates tokens via `app.FindAuthRecordByToken`; blocked users are rejected.
- Logout clears the cookie (JWTs are stateless). Password changes rotate the PocketBase token key, invalidating old tokens.

## Watch Stats

- `watch_stats` is incremented in real time when marking episodes via web.
- Stats imported from CSV are merged/recalculated from actual episodes + movies `watched_at`.

## CSV Importer

- TVTime export has ~50 CSV files, only ~9 are used.
- `tracking-prod-records-v2.csv` (watch-episode-*): main episode source with dates.
- `user_tv_show_data.csv` field `nb_episodes_seen` is the real total episode count per show.
- Individual imported episodes are a subset (TVTime only exports recent tracking).
- Movies come from two sources: watch history + ratings.
- Watch stats are imported from CSV then recalculated from actual DB data to cover periods not in the CSV.

## Episodes & Seasons

- Users can mark/unmark individual episodes (toggle).
- "Mark all" button on a season toggles: marks all if any unwatched, unmarks all if all watched.
- Episode count per season comes from TMDB (fallback: max episode number seen).
- **Auto-archive**: when all episodes are watched and show status is "Ended"/"Canceled", the show is automatically archived.
- **Auto-unarchive**: unmarking an episode on a completed+archived show unarchives it.

## Security (DB-related)

- bcrypt password hashing (DefaultCost, PocketBase password field)
- API keys stored hashed in `api_keys`, prefixed `wl_`
- Rate limiting: max 5 failed login attempts per IP / 15-minute window (in-memory)
- User blocking: blocked users cannot login and their auth tokens are rejected

## Key Files

| File | Responsibility |
|------|---------------|
| `internal/pbapp/pbapp.go` | PocketBase app creation/bootstrap |
| `internal/pbapp/hooks.go` | Native PocketBase record/auth hooks |
| `internal/pbmigrations/migrations.go` | Collection schema migrations |
| `internal/pbmigrations/rules.go` | Collection API rules + ID pattern upgrade |
| `internal/db/db.go` | Repository queries over PocketBase collections |
| `internal/db/import_batches.go` | Viewing-history import staging queries |
| `internal/db/legacy.go` | Legacy `watchlog.db` importer |
| `internal/models/models.go` | Domain structs |
| `internal/importer/importer.go` | CSV parsing logic for TVTime export |
| `internal/auth/auth.go` | PocketBase auth tokens, password hashing, cookies |
