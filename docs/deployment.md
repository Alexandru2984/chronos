# Container Deployment Contract

Chronos ships a root-level [`compose.yaml`](../compose.yaml) adhering to strict isolation, rootless execution, and resource ceiling requirements.

## Startup & Lifecycle Commands

```bash
# Start full stack (PostgreSQL 17 + Go 1.26 Backend + Nginx/React Frontend)
docker compose -p PROJECT_NAME up -d --build

# Check container health status
docker compose -p PROJECT_NAME ps

# Tail application logs
docker compose -p PROJECT_NAME logs -f

# Stop and remove containers while retaining persistent PostgreSQL volume
docker compose -p PROJECT_NAME down
```

## Network & Port Binding

- **Single Entry Point**: Only the `frontend` Nginx container publishes a host port, bound **exclusively to `127.0.0.1`**:
  ```yaml
  ports:
    - "127.0.0.1:${CHRONOS_PORT:-8080}:8080"
  ```
- **Internal Port**: Both `frontend` and `backend` listen internally on port `8080` across the isolated bridge network `chronos_internal`.
- **Database Isolation**: `postgres` (`postgres:17-alpine`) is attached solely to `chronos_internal` and publishes **no host ports**.
- **Server-Sent Events**: `frontend/nginx.conf` disables proxy buffering (`proxy_buffering off; proxy_cache off;`) on `/api/` so `/api/v1/jobs/:id/stream` delivers real-time SSE frames without latency.

## Security & Resource Limits

- **No fixed `container_name`**, no `network_mode: host`, no `privileged: true`, no Docker socket mounts, and no host bind mounts (only the named `postgres_data` volume).
- **Non-Root Containers**:
  - `backend/Dockerfile`: Multi-stage `golang:1.26-alpine` build into minimal `alpine:3.21` running as UID/GID `10001:10001`.
  - `frontend/Dockerfile`: Multi-stage `node:24-alpine` build into `nginx:1.27-alpine` configured with `/tmp` PID/temp directories and running as UID/GID `101:101`.
- **Runtime Resource Ceilings**:
  - `backend`: `1.00` CPU, `512M` RAM
  - `frontend`: `0.25` CPU, `128M` RAM
  - `postgres`: `0.50` CPU, `512M` RAM
- **Automatic Migrations & Recovery**: On startup, `backend` waits for `postgres` healthcheck (`pg_isready`), acquires a PostgreSQL advisory lock, runs all pending versioned SQL migrations in `internal/store/migrations`, reconciles any interrupted simulation jobs (`RecoverIncompleteJobs`), and exposes `/readyz` once ready.

## Environment Variables (`.env.example`)

| Variable | Default | Purpose |
|---|---|---|
| `CHRONOS_PORT` | `8080` | Host port on `127.0.0.1` mapped to internal port `8080` |
| `POSTGRES_DB` | `chronos` | PostgreSQL database name |
| `POSTGRES_USER` | `chronos` | PostgreSQL username |
| `POSTGRES_PASSWORD` | `chronos_local_db_secret` | PostgreSQL password (override in `.env`) |
| `CSRF_SECRET` | Generated / Compose default | 32+ byte HMAC key for session-bound CSRF tokens |
| `COOKIE_SECURE` | `false` | Set `true` when reverse-proxied over TLS |
| `SESSION_TTL_HOURS` | `168` | Session lifetime in hours |
| `SIMULATION_WORKERS` | `4` | Fixed Go worker goroutine count (`1..32`) |
| `MAX_JOB_TICKS` | `1000` | Maximum ticks permitted in a single simulation job |
| `CORS_ALLOWED_ORIGINS` | *(empty)* | Optional comma-separated allowed origins |
