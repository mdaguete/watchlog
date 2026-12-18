# PocketBase admin separation

The PocketBase admin UI (`/_/`) and admin-only PocketBase APIs are **not** served on the public
WatchLog web port. They are served on a separate optional listener.

## Flags / environment

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `-addr` | — | `:8080` | Public web/API listen address |
| `-admin-addr` | `ADMIN_ADDR` | `:8091` | PocketBase admin listen address; empty `""` disables the admin server |

## What is blocked on the public port

`internal/routeguard.IsAdminPath` blocks:

- `/_` and `/_/...` (PocketBase admin UI)
- `/api/collections` and `/api/collections/{collection}` (collection schema management)
- `/api/collections/_superusers/...`
- `/api/settings`, `/api/logs`, `/api/backups`, `/api/cron`, `/api/sql`, `/api/admins`

Still allowed on the public port (needed by the SPA):

- `/api/collections/{collection}/records...`
- `/api/collections/users/auth-*` and password-reset endpoints
- `/api/files/...`, `/api/realtime`, `/api/health`, SPA/JSON routes, `/mcp`

## Docker

The image listens on `8080` (public) and `8091` (admin, optional). `EXPOSE 8091` does not publish
the port; publish it only if you need admin access:

```bash
# Public web only (admin port not reachable from outside)
docker run -d -p 8080:8080 -v watchlog-data:/data watchlog

# With admin UI exposed on host port 8091
docker run -d -p 8080:8080 -p 8091:8091 -v watchlog-data:/data watchlog

# Disable admin server completely
docker run -d -p 8080:8080 -v watchlog-data:/data watchlog -admin-addr ""
```

For remote admin access without publishing the port, use an SSH tunnel:

```bash
ssh -L 8091:127.0.0.1:8091 server
# then open http://localhost:8091/_/
```

The first superuser can be created with:

```bash
docker exec watchlog watchdog --datadir /data superuser-create admin@example.com <password>
```
