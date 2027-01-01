# WatchLog

Personal TV show and movie tracking app. Self-hosted replacement for TVTime, built with Go and embedded [PocketBase](https://pocketbase.io/docs/) (Go framework: SQLite collections, auth, REST API, admin UI and cron).

## Features

- **Import TVTime data** — migrate your full history from the CSV export
- **Viewing history import** — adjust watched dates from a Netflix export (web + `watchdog` CLI), with TMDB reconciliation of unmatched titles
- **TV show tracking** — mark episodes/seasons as watched
- **Continue watching** — dashboard shows next unwatched episode for recent shows
- **New seasons** — horizontal scroll of shows with new seasons available
- **Auto-archive** — shows archived automatically when fully watched and ended
- **Movies** — watchlist (pending) + watched collection with detail pages
- **Timeline** — infinite scroll history with day-by-day activity and year/month jump
- **TMDB integration** — posters, synopses, genres, airing status and upcoming episodes
- **Streaming availability** — shows which platform(s) each show/movie streams on (TMDB watch providers; region set per user in settings, default ES)
- **Episode details** — names, synopses, and still images from TMDB
- **Add new content** — search TMDB and add shows/movies to your library
- **Upcoming episodes** — see what's airing soon from shows you follow
- **Statistics** — monthly activity, total watch time, calendar heatmap
- **Instant search** — search your library with the SPA
- **i18n** — Spanish and English, auto-detected or user-selected
- **Multi-user** — each user has their own library and preferences
- **OIDC / SSO** — OpenID Connect login (Pocket ID, etc.) with PKCE, group-based admin mapping and email account linking — see [docs/oidc.md](docs/oidc.md)
- **Themes** — system, light, dark, or native iOS look per user
- **MCP server** — AI agent integration with 14 tools and API key auth
- **Email notifications** — styled HTML emails for magic links and password reset
- **PWA** — installable on iOS and Android, works like a native app
- **Admin CLI** (`watchdog`) — user management, config, database operations

## Requirements

- Go 1.27+ (PocketBase v0.43+ and Go 1.22+ mux routing)
- [Optional] Nix (for development shell)
- [Optional] Docker (for containerized deployment)
- [Optional] GoReleaser (for creating releases)

## Quick Start

### With Docker (recommended for deployment)

```bash
docker build -t watchlog .

docker run -d \
  -p 8080:8080 \
  -v watchlog-data:/data \
  -e TMDB_API_KEY=your_api_key_here \
  watchlog
```

The PocketBase database is automatically created at `/data/data.db` on first run. If a legacy `/data/watchlog.db` exists, it is imported automatically into PocketBase collections on startup.

The PocketBase admin dashboard is served on a **separate optional port** (`-admin-addr`, default `:8091`) and is blocked on the public port. Publish it only if needed (`-p 8091:8091` in Docker), or use an SSH tunnel. Create a superuser with `watchdog --datadir /data superuser-create <email> <password>`. See [docs/admin.md](docs/admin.md).

### With Make (development)

```bash
make              # Build bin/server
make run          # Build and start server
make clean        # Clean binaries and DB
```

### With Nix (development shell)

```bash
nix develop       # Shell with go, make, sqlite, goreleaser, gopls
```

### Manual

```bash
go build -o bin/server ./cmd/server/
./bin/server
```

## Configuration

Create a `.env` file in the project root:

```env
TMDB_API_KEY=your_api_key_here
SMTP_URL=smtps://user:password@smtp.example.com:465/noreply@example.com
WATCHLOG_URL=https://watchlog.example.com
```

The server automatically loads `.env` on startup (godotenv). All settings are persisted to the database and can also be configured via the `/admin` page.

| Variable | Required | Description |
|----------|----------|-------------|
| `TMDB_API_KEY` | Optional | TMDB API key for metadata |
| `SMTP_URL` | Optional | SMTP connection for magic links and password recovery |
| `WATCHLOG_URL` | Optional | Public URL for email links |
| `S3_ENABLED` | Optional | `true` enables PocketBase S3 file **and native backup** storage at startup; `false` disables both; unset keeps DB settings |
| `S3_BUCKET` | With S3 | S3 bucket name |
| `S3_REGION` | With S3 | S3 region |
| `S3_ENDPOINT` | With S3 | S3 endpoint URL or host |
| `S3_ACCESS_KEY` | With S3 | S3 access key |
| `S3_SECRET` | With S3 | S3 secret key |
| `S3_FORCE_PATH_STYLE` | Optional | `true` enables path-style S3 addressing (MinIO, Ceph, etc.) |
| `BACKUP_CRON` | Optional | Native PocketBase auto backup schedule (default `0 4 * * *`); `off`/`disabled` disables it |
| `BACKUP_KEEP` | Optional | Number of native auto backups kept (default `7`) |

Example S3 configuration (works on the first start, before any local files are written):

```env
S3_ENABLED=true
S3_BUCKET=watchlog-files
S3_REGION=eu-west-1
S3_ENDPOINT=https://s3.eu-west-1.amazonaws.com
S3_ACCESS_KEY=your-access-key
S3_SECRET=your-secret-key
S3_FORCE_PATH_STYLE=false
```

See [docs/storage.md](docs/storage.md) for the full S3 variable reference, AWS/MinIO examples,
Docker usage and migration behaviour. The same S3 configuration is also used for PocketBase's
**native auto backups** (`Settings → Backups`), scheduled daily at 04:00 (`BACKUP_CRON`) and keeping
the last 7 backups (`BACKUP_KEEP`) by default; they are managed/restored from the PocketBase admin
(`:8091/_/` → Backups). In short: WatchLog migrates its local image cache
(`<datadir>/storage/cache/images` and legacy `<datadir>/cache/images`) to S3 on startup;
PocketBase does not migrate arbitrary collection files between local storage and S3, and the image
cache is disposable and regenerated on demand if needed.

### Getting a TMDB API Key

> ⚠️ **TMDB integration is optional** but required for posters, synopses, genres, and upcoming episodes.

1. Create a free account at [themoviedb.org](https://www.themoviedb.org/signup)
2. Go to [Settings → API](https://www.themoviedb.org/settings/api) (use a desktop browser — the page is not mobile-optimized)
3. Click "Create" → choose "Developer" → accept the [Terms of Use](https://www.themoviedb.org/documentation/api/terms-of-use)
4. Fill in the application form (for personal/non-commercial use, a brief description is enough)
5. Copy your **API Key (v3 auth)** and add it to your `.env` file

More details: [TMDB Getting Started](https://developer.themoviedb.org/docs/getting-started)

## Importing TVTime Data

### 1. Export your TVTime data

Request your GDPR export from TVTime. You'll receive a ZIP with ~50 CSV files.

### 2. Run the import

Start the server and go through the setup wizard. On step 3, upload the ZIP file directly. Alternatively, after setup, go to `/import` to upload at any time.

### 3. Enrich later (if you skipped TMDB)

```bash
curl -X POST http://localhost:8080/api/tmdb/fetch-all
```

### Notes on Imported Data

- **Individual episodes**: TVTime only exports the ~400 most recent episodes with exact dates. The real total count per show is imported separately from `user_tv_show_data.csv`.
- **Movies**: imported from watch history + rated movies. Overlaps are deduplicated.
- **Shows not found on TMDB**: those with year in the name (e.g., "Foundation (2021)") are searched without the year automatically.

## REST API

### Shows
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/shows` | List shows |
| GET | `/api/shows/:id` | Show details |
| POST | `/api/shows/:id/follow` | Toggle follow |
| POST | `/api/shows/:id/favorite` | Toggle favorite |
| POST | `/api/shows/:id/archive` | Toggle archived |
| GET | `/api/shows/:id/episodes` | Episodes for a show |
| POST | `/api/shows/:id/episodes/watched` | Mark episode watched `{season, episode}` |
| DELETE | `/api/shows/:id/episodes/watched` | Unmark episode `{season, episode}` |
| POST | `/api/shows/:id/season/watched` | Mark full season `{season, episodes}` |
| DELETE | `/api/shows/:id/season/watched` | Unmark full season `{season}` |

### Movies
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/movies` | List movies |

### Statistics
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/stats` | Dashboard stats |
| GET | `/api/stats/history` | Monthly history |

### TMDB
| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/tmdb/add-show` | Add show from TMDB `{tmdb_id}` |
| POST | `/api/tmdb/add-movie` | Add movie from TMDB `{tmdb_id}` |
| POST | `/api/shows/:id/fetch-tmdb` | Enrich a single show |
| POST | `/api/tmdb/fetch-all` | Enrich all without metadata |
| POST | `/api/tmdb/refresh-all` | Refresh all metadata (shows + movies + episodes) |

### Continue Watching
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/continue-watching?page=N` | Next unwatched episodes (HTMX partial) |

### Search
| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/search?q=...` | Search your library |

## Project Structure

```
cmd/server/          Web server (API + SPA + PocketBase)
internal/db/         PocketBase-backed data repository + legacy watchlog.db importer
internal/pbapp/      Embedded PocketBase app bootstrap + native record hooks
internal/pbmigrations/ PocketBase Go migrations (collections + API rules)
internal/models/     Domain models
internal/handlers/   HTTP handlers (SPA JSON API)
web/spa/             SPA frontend (PocketBase JS SDK, hash router)
internal/i18n/       Internationalization (ES/EN)
internal/importer/   CSV import logic (TVTime)
internal/tmdb/       TMDB API client
internal/auth/       Password hashing, PocketBase auth tokens/cookies, OIDC config/discovery
internal/mail/       SMTP email sending
internal/ratelimit/  Login rate limiting
internal/cache/      Disk image cache
internal/worker/     Background workers (upcoming episodes)
web/spa/             SPA frontend (PocketBase JS SDK + Tailwind)
web/static/          Static assets
```

## Releases

```bash
# Local snapshot (no tag needed)
make snapshot

# Tagged release
git tag v0.1.0
make release
```

GoReleaser builds for linux/darwin × amd64/arm64 and includes web templates in the archive.

## Tech Stack

- **Backend**: Go + embedded PocketBase (Go framework: router, collections, REST API, admin UI, cron)
- **Database**: PocketBase SQLite (`data.db`) with WAL mode
- **Frontend**: SPA with PocketBase JS SDK + Tailwind CSS (CDN) covering setup, auth, imports, settings/admin and realtime updates
- **Design**: Minimalist editorial style
- **Metadata**: TMDB API v3
- **Build**: Make + GoReleaser
- **Container**: Distroless (nonroot)
- **Dev**: Nix flake (devShell)
- **Auth**: PocketBase auth collection (bcrypt passwords, JWT auth tokens, magic links, native OIDC/OAuth2), cookie session
- **Email**: PocketBase native mailer (`app.NewMailClient`), SMTP migrated from legacy settings on startup
- **i18n**: Spanish/English with browser detection + user preference

## License

Apache 2.0
