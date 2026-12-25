# Deployment

## Compose contract

The root `compose.yaml` defines three services on an isolated bridge network (`chronos`) and one
named volume (`pgdata`). Start everything with:

```bash
cp .env.example .env
docker compose -p PROJECT_NAME up -d --build
```

The application exposes exactly one published host port:

```
127.0.0.1:${CHRONOS_PORT:-8080} -> frontend container port 8080
```

The frontend nginx container serves the static SPA, proxies `/api/` to `backend:8081`, proxies
`/healthz` and `/readyz`, and disables buffering for the SSE route
`/api/v1/jobs/*/stream`. The backend listens on internal port 8081. PostgreSQL listens only on the
private Compose network and is never published to the host.

## Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `CHRONOS_PORT` | `8080` | Host port published on `127.0.0.1` |
| `POSTGRES_USER` | `chronos` | Database role |
| `POSTGRES_PASSWORD` | `chronos` | Database password; change for real use |
| `POSTGRES_DB` | `chronos` | Database name |
| `CHRONOS_SESSION_TTL_HOURS` | `168` | Session lifetime in hours |
| `CHRONOS_COOKIE_SECURE` | `false` | Set `true` when public access is HTTPS through a trusted proxy |
| `CHRONOS_MAX_JOB_TICKS` | `1000` | Maximum ticks per simulation job (1..100000) |
| `CHRONOS_WORKERS` | `4` | Bounded worker concurrency (1..64) |
| `CHRONOS_CORS_ORIGINS` | empty | Comma-separated extra allowed origins; empty means same-origin only |

Backend-only variables available when running the binary directly:

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | local dev DSN | PostgreSQL connection string |
| `CHRONOS_ADDR` | `:8081` | Backend listen address |

`.env.example` documents the Compose variables with placeholder values. Real `.env` files are
ignored by Git.

## Containers and builds

Both application images are multi-stage builds:

- **Backend** (`backend/Dockerfile`): Go 1.26 Alpine builder → Alpine runtime with ca-certificates
  and wget, dedicated non-root user `10001:10001`, binary entrypoint, healthcheck against
  `/readyz`. The binary embeds the SQL migrations and applies them automatically at startup before
  listening.
- **Frontend** (`frontend/Dockerfile`): Node 24 Alpine builder (`npm ci && npm run build`) →
  `nginxinc/nginx-unprivileged:1.27-alpine` (non-root) serving `dist/` on port 8080 with the
  reverse proxy configuration in `frontend/nginx.conf`.
- **PostgreSQL**: `postgres:17-alpine` with a persistent named volume.

No fixed container names, host networking, privileged mode, Docker socket mounts, or unrelated
host bind mounts are used. Containers set `no-new-privileges:true`.

### Runtime resource limits

| Service | CPU limit | Memory limit |
|---|---|---|
| backend | 1.0 | 512 MiB |
| frontend | 0.25 | 128 MiB |
| db | 0.5 | 512 MiB |

Defined in `compose.yaml` using `deploy.resources.limits`.

## Health checks

- Database: `pg_isready -U $POSTGRES_USER -d $POSTGRES_DB` every 5s.
- Backend: `wget -qO- http://127.0.0.1:8081/readyz` every 10s; `/readyz` pings PostgreSQL.
- Frontend: `wget -qO- http://127.0.0.1:8080/healthz` every 10s, which proxies to the backend.
- Compose dependencies use `condition: service_healthy` so migrations and serving start only
  after PostgreSQL is ready.

## Migrations

Versioned SQL files live in `backend/migrations` (`0001_init.sql`, ...). They are embedded in the
Go binary via `go:embed`. On startup `db.Migrate`:

1. acquires PostgreSQL advisory lock `741852963` (safe for concurrent starts),
2. ensures `schema_migrations` exists,
3. applies each unapplied migration in its own transaction,
4. records `(version, name, applied_at)`.

Inspect applied migrations with:

```sql
SELECT version, name, applied_at FROM schema_migrations ORDER BY version;
```

## Security headers and TLS

The nginx layer sets `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`,
`Permissions-Policy`, and a restrictive `Content-Security-Policy`. The backend also sets
`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, and `Strict-Transport-Security`
when `CHRONOS_COOKIE_SECURE=true`.

The benchmark deployment contract keeps the entry point on loopback HTTP. When exposing the app
through an external HTTPS reverse proxy or tunnel managed by the deployment team, set
`CHRONOS_COOKIE_SECURE=true` and ensure the proxy forwards `Host` and `X-Forwarded-Proto`.

## Rollback and operations

- **Application rollback:** rebuild/redeploy the previous Git revision with
  `docker compose -p PROJECT_NAME up -d --build`; the database schema changes are additive in
  migration `0001`. Backward-incompatible future migrations should add a new numbered SQL file
  plus an explicit rollback plan.
- **Data backup:** back up the `pgdata` volume before schema changes or destructive maintenance
  (for example `pg_dump` from inside the database service). The application never drops tables
  automatically.
- **Stop/start:** `docker compose -p PROJECT_NAME down` stops containers and preserves the volume;
  avoid `down -v` unless intentionally deleting all data.
- **Job recovery:** if the backend restarts while jobs are running, startup recovery marks those
  jobs `interrupted` (error message explains that the last committed tick was preserved) and
  resumes queued jobs. No snapshot or event execution record is lost.
- **Logs:** backend emits structured JSON logs to stdout; nginx logs to its standard streams.
  Logs include request method/path/status/duration but never request bodies, passwords, cookies,
  or tokens.

## Verification in this environment

`docker compose -p <project> config` was run successfully against `compose.yaml` during
development. An isolated Docker daemon was not available in the benchmark sandbox, so containers
were not started here; the CI workflow in `.github/workflows/ci.yml` builds the stack, waits for
health, and runs the Playwright suite against it.
