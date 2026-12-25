# Deployment

## Requirements

- Docker Engine with the Compose plugin.
- No other services are required; PostgreSQL runs as a container.

## Start

```bash
cp .env.example .env
# edit POSTGRES_PASSWORD and CHRONOS_PORT if desired
docker compose -p chronos up -d --build
```

The only published endpoint is:

```
http://127.0.0.1:${CHRONOS_PORT:-8080}
```

Stop with `docker compose -p chronos down`; keep data by retaining the
`chronos_pgdata` volume. Remove everything with `docker compose -p chronos down -v`
(destructive: deletes all simulation data).

## Topology

| Service | Image/build | Networks | Published |
|---------|-------------|----------|-----------|
| `db` | `postgres:17-alpine` | `internal` | none |
| `backend` | `backend/Dockerfile` (Go multi-stage) | `internal`, `edge` | none |
| `frontend` | `web/Dockerfile` (Node build + nginx runtime) | `edge` | `127.0.0.1:${CHRONOS_PORT}:8080` |

The frontend nginx serves the SPA and reverse-proxies `/api`, `/healthz`,
`/readyz`, `/openapi.json` and `/api/v1/docs` to the backend. SSE streaming is
enabled (`proxy_buffering off`). PostgreSQL is unreachable from the host.

Both application containers run as non-root users (`chronos` uid 10001 and
`nginx`). No fixed container names, host networking, privileged mode or Docker
socket mounts are used.

## Configuration

| Variable | Default | Purpose |
|----------|---------|---------|
| `CHRONOS_PORT` | `8080` | Host port published on `127.0.0.1`. |
| `POSTGRES_PASSWORD` | `chronos_change_me` | Database password; change in production. |
| `SIM_WORKERS` | `4` | Bounded backend worker pool. |
| `SESSION_TTL_HOURS` | `168` | Session lifetime. |
| `COOKIE_SECURE` | `false` | Set `true` behind HTTPS. |
| `CORS_ORIGINS` | empty | Comma-separated allowed origins; same-origin by default. |
| `MAX_REQUEST_BYTES_MB` | `8` | Request body limit (imports/exports). |

Backend internals may also be configured with `DATABASE_URL`, `MIGRATIONS_DIR`,
`PORT` (internal, fixed at 8080) and `OPENAPI_PATH`.

## Health checks and migrations

- `db`: `pg_isready -U chronos -d chronos`.
- `backend`: HTTP `GET /healthz` from inside the container.
- `frontend`: HTTP `GET /healthz` through nginx.

The backend applies every migration in `migrations/` exactly once at startup,
inside `schema_migrations` transactions, before serving traffic. `depends_on`
conditions wait for the database health check and then for backend readiness.

## Resource limits

| Service | CPU | Memory |
|---------|----:|-------:|
| backend | 1.0 | 512 MiB |
| frontend | 0.25 | 128 MiB |
| PostgreSQL | 0.5 | 512 MiB |

## Data persistence

All durable state lives in the named volume `chronos_pgdata` mounted at
`/var/lib/postgresql/data`. Snapshots and event history are rows in that
database; no essential state exists only in memory. The SSE broker and worker
queue are operational caches reconstructed after restarts.

## Rollback

Re-running `docker compose -p chronos up -d --build` with a previous image tag
or commit leaves the volume untouched. Because schema migrations are additive
and versioned, roll back by deploying the previous image against the same
volume only if that image supports the applied migration set; otherwise restore
a database backup taken before upgrading.
