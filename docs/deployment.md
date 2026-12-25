# Deployment

## Compose contract

Root `compose.yaml` exposes a single HTTP entry point on `127.0.0.1:${CHRONOS_PORT:-8080}:8080` (frontend nginx). The backend (`8081`) and PostgreSQL (`5432`) are reachable only over the private `chronos_net` bridge network; no host ports are published for them.

```bash
cp .env.example .env
# Set POSTGRES_PASSWORD to a local-only value
docker compose -p PROJECT_NAME up -d --build
docker compose -p PROJECT_NAME ps
```

- Automatic migration: the backend runs embedded versioned SQL migrations on startup before serving requests and before recovering interrupted jobs.
- Health checks: PostgreSQL `pg_isready`, backend `wget /healthz`, frontend `wget /healthz` (proxied to backend `/readyz` is also available through the entry point).
- Non-root containers: backend UID/GID `10001`; nginx runs as UID/GID `10001` with writable `/tmp` temp paths.
- No fixed container names, no host networking, no privileged containers, no Docker socket mounts, no unrelated host directory mounts.
- Persistent data lives in the independent `chronos_pgdata` named volume.

Resource limits (`deploy.resources.limits`):

| Service | CPU | Memory |
| --- | --- | --- |
| backend | 1.0 | 512 MiB |
| frontend | 0.25 | 128 MiB |
| postgres | 0.5 | 512 MiB |

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `CHRONOS_PORT` | `8080` | Published host port (loopback only) |
| `POSTGRES_USER` | `chronos` | Database user inside Compose |
| `POSTGRES_PASSWORD` | (set in `.env`) | Database password inside Compose |
| `POSTGRES_DB` | `chronos` | Database name |
| `CHRONOS_DATABASE_URL` | compose internal DSN | Backend PostgreSQL connection URL |
| `CHRONOS_BACKEND_PORT` | `8081` | Backend listen port inside container |
| `CHRONOS_SESSION_TTL` | `168h` | Session lifetime |
| `CHRONOS_COOKIE_SECURE` | `false` | Set `true` when served over HTTPS |
| `CHRONOS_MAX_JOB_TICKS` | `1000` | Maximum ticks per simulation job |
| `CHRONOS_MAX_CONCURRENT_JOBS` | `4` | Worker concurrency limit |
| `CHRONOS_BCRYPT_COST` | `12` | Password hashing cost |
| `CHRONOS_CORS_ORIGINS` | empty | Comma-separated explicit allowed origins; empty means same-origin only |
| `CHRONOS_MAX_BODY_BYTES` | `2097152` | JSON request size limit |
| `CHRONOS_LOGIN_RATE_LIMIT` | `10` | Failed login attempts per IP+email per 15 minutes |
| `CHRONOS_STATIC_DIR` | empty | Optional directory for backend-served static assets |

## Rollback and data safety

- Backups: `docker compose -p PROJECT_NAME exec postgres pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB" > chronos-backup.sql`.
- To roll back a bad release, rebuild the previous image/tag and `docker compose -p PROJECT_NAME up -d --build` without removing the volume. Migrations are additive in `000001_init.sql`; `schema_migrations` tracks applied versions.
- External TLS/DNS, Cloudflare Tunnel and host NGINX are intentionally out of scope; the deployment team handles external access.
