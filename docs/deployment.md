# Chronos Deployment Guide

## Prerequisites

- Docker Engine with Docker Compose v2 (`docker compose`)
- No external infrastructure services (Redis, Kafka, MongoDB, external AI APIs) are required.

## Configuration

Copy `.env.example` to `.env` and review the settings:

```bash
cp .env.example .env
```

Key environment variables:

- `CHRONOS_PORT` (default `8080`): Host port published exclusively on `127.0.0.1`.
- `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`: Internal PostgreSQL 17 credentials. Never publish port `5432` to the host.
- `ALLOWED_ORIGINS`: Comma-separated list of allowed CORS origins (update if serving behind an external HTTPS reverse proxy).
- `COOKIE_SECURE`: Set to `true` when terminating TLS in front of Chronos.
- `MAX_JOB_TICKS` (default `1000`): Maximum ticks allowed per simulation job.
- `SIMULATION_WORKERS` (default `4`): Fixed size of the bounded simulation worker goroutine pool.

## Starting the Application

```bash
docker compose -p chronos up -d --build
```

Startup sequence:
1. `postgres` (PostgreSQL 17 Alpine) starts with a persistent named volume (`chronos_pgdata`) and passes `pg_isready` health check.
2. `backend` (Go 1.26 multi-stage build running as non-root UID `10001` with read-only root filesystem) runs embedded SQL migrations automatically under a PostgreSQL advisory lock, recovers any interrupted simulation jobs, and exposes `/healthz` and `/readyz` on internal port `8080`.
3. `frontend` (`nginxinc/nginx-unprivileged:1.27-alpine` running as non-root UID `101`) serves the compiled SPA and proxies `/api/*`, `/healthz`, and `/readyz` to `backend:8080`, publishing `127.0.0.1:${CHRONOS_PORT:-8080}:8080`.

## Container Resource Limits

Configured in `compose.yaml`:

| Service | CPU Limit | Memory Limit |
| --- | --- | --- |
| `backend` | `1.00` CPU | `512M` |
| `frontend` | `0.25` CPU | `128M` |
| `postgres` | `0.50` CPU | `512M` |

## Stopping & Cleanup

```bash
docker compose -p chronos down        # Stop services, keep PostgreSQL volume
docker compose -p chronos down -v     # Stop services and delete PostgreSQL volume
```
