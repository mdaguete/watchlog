# File storage (local / S3)

WatchLog uses **PocketBase's native filesystem** (`app.NewFilesystem()`) for its TMDB image cache
and any PocketBase file fields. By default files are stored locally under `<datadir>/storage/`.
PocketBase's S3 storage can be configured either:

1. **From environment variables before the first start** (recommended for fresh Docker deployments),
   or
2. **From the PocketBase admin UI** (`:8091/_/` → Settings → Files storage) at runtime.

## Environment variables

These variables configure PocketBase's **app files S3 storage** and, with the same bucket/credentials,
its **native backup S3 storage** (`Settings.Backups.S3`). They are applied at startup after
`pbapp.Bootstrap` and before the image cache/filesystem is created, so a fresh installation can start
directly on S3 without writing to `<datadir>/storage/`.

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `S3_ENABLED` | No | unset | `true`/`1`/`yes`/`on` enables S3 and applies the variables below. `false`/`0`/`no`/`off` disables S3. Unset leaves the settings stored in PocketBase unchanged. |
| `S3_BUCKET` | When S3 enabled | — | Bucket name. |
| `S3_REGION` | When S3 enabled | — | Bucket region (for MinIO/Ceph this can be any value accepted by the server, e.g. `us-east-1`). |
| `S3_ENDPOINT` | When S3 enabled | — | S3 endpoint URL/host, e.g. `https://s3.eu-west-1.amazonaws.com` or `http://minio:9000`. |
| `S3_ACCESS_KEY` | When S3 enabled | — | Access key ID. |
| `S3_SECRET` | When S3 enabled | — | Secret access key. Never logged by WatchLog. |
| `S3_FORCE_PATH_STYLE` | No | `false` | `true`/`1`/`yes`/`on` enables path-style addressing (`endpoint/bucket/key`), usually required by MinIO, Ceph and some S3-compatible services. |

Variables can be provided via the process environment (Docker `-e`, Compose `environment:`,
systemd `Environment=`) or via the `.env` file in the working directory (loaded with `godotenv`).
Real environment variables take precedence over `.env`.

Invalid or incomplete S3 configuration makes the server exit at startup with
`Invalid S3 configuration: ...` instead of silently falling back to local storage.

### AWS S3 example

```env
S3_ENABLED=true
S3_BUCKET=watchlog-files
S3_REGION=eu-west-1
S3_ENDPOINT=https://s3.eu-west-1.amazonaws.com
S3_ACCESS_KEY=AKIA...
S3_SECRET=...
S3_FORCE_PATH_STYLE=false
```

### MinIO / Ceph example

```env
S3_ENABLED=true
S3_BUCKET=watchlog-files
S3_REGION=us-east-1
S3_ENDPOINT=http://minio:9000
S3_ACCESS_KEY=minioadmin
S3_SECRET=minioadmin
S3_FORCE_PATH_STYLE=true
```

### Docker example

```bash
docker run -d \
  --name watchlog \
  -p 8080:8080 \
  -p 8091:8091 \
  -v watchlog-data:/data \
  -e TMDB_API_KEY=... \
  -e S3_ENABLED=true \
  -e S3_BUCKET=watchlog-files \
  -e S3_REGION=eu-west-1 \
  -e S3_ENDPOINT=https://s3.eu-west-1.amazonaws.com \
  -e S3_ACCESS_KEY=... \
  -e S3_SECRET=... \
  watchlog
```

At startup a successful configuration logs:

```text
S3: file storage enabled (bucket=watchlog-files, endpoint=https://s3.eu-west-1.amazonaws.com)
```

No local `<datadir>/storage/` directory is created on a fresh S3-backed start.

## Admin UI configuration

If you prefer not to use environment variables, create the PocketBase superuser and configure S3 in
the separate admin listener:

```bash
./bin/watchdog --datadir data superuser-create admin@example.com 'password'
./bin/server -datadir data -addr :8080 -admin-addr :8091
# open http://localhost:8091/_/ -> Settings -> Files storage
```

Changing the storage backend in the admin UI requires a **server restart** so the image cache
(`internal/cache.ImageCache`) is recreated with the new filesystem. If `S3_ENABLED` is unset in the
environment, the settings stored through the admin UI are preserved across restarts.

## Migrating existing files

PocketBase itself does **not** migrate arbitrary collection files between local storage and S3.
WatchLog handles its image cache separately on startup:

- If S3 is enabled, cached images from a previous local PocketBase storage
  (`<datadir>/storage/cache/images/...`) are uploaded to S3 under `cache/images/...` by
  `ImageCache.ImportLocalStorageDir`.
  - `.attrs` sidecar files are skipped and removed together with their image.
  - Already-present S3 keys are skipped.
  - Migrated local files and empty directories are removed.
  - Files that fail to upload remain in local storage for retry on the next start.
- The legacy pre-PocketBase cache directory (`<datadir>/cache/images/...`) is also imported into the
  active filesystem (local or S3) by `ImageCache.ImportLegacyDir`.
- TMDB images are disposable/regenerable: any missing image is downloaded on demand when requested
  through `/static/cache/images/...`.

## Native auto backups

Scheduled backups use PocketBase's native auto backup system (`Settings → Backups`):

- `S3_ENABLED=true` copies the same `S3_*` bucket/credentials into `Settings.Backups.S3`, so native
  backups are stored in the same bucket as app files (auto backup keys use the
  `@auto_pb_backup_...` prefix; app files use `cache/...`). `S3_ENABLED=false` disables both.
- `BACKUP_CRON` maps to `Settings.Backups.Cron` (default `0 4 * * *`; `off`/`disabled` disables).
  If unset, an existing admin-configured non-empty cron is preserved.
- `BACKUP_KEEP` maps to `Settings.Backups.CronMaxKeep` (default `7` when the default cron is applied).
- Backups are listed, downloaded and restored natively from the PocketBase admin
  (`:8091/_/` → Backups) or `/api/backups`.

> Note: because native backups share the app S3 bucket, the PocketBase Backups admin lists **all
> objects in the bucket** (including `cache/images/...`). Backup creation/pruning only touches the
> `@auto_pb_backup_` prefix. If you prefer a clean backup list, configure `Settings → Backups → S3`
> manually with a separate bucket instead of `S3_ENABLED` (or leave backups local).

See [docs/database.md](database.md#backup).
