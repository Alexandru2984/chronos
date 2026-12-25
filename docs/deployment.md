# Deployment Guide

## Container Topology

`compose.yaml` defines three services connected via an isolated bridge network (`chronos_net`) with a named volume (`chronos_pgdata`):

1. `postgres` (`postgres:17-alpine`):
   - Internal network only (no published host ports).
   - Resource limits: `0.50` CPU, `512M` RAM.
   - Health check via `pg_isready`.
2. `backend` (multi-stage Go 1.26 -> Alpine 3.21 non-root UID `10001`):
   - Internal port `8080` (not published to host).
   - Runs embedded SQL migrations (`001_init.sql`) automatically on startup and recovers interrupted `running` simulation jobs.
   - Resource limits: `1.00` CPU, `512M` RAM.
   - Health check via `GET /readyz`.
3. `frontend` (multi-stage Node 24 -> `nginxinc/nginx-unprivileged:1.27-alpine` non-root UID `101`):
   - Exposes the single HTTP entry point at `127.0.0.1:${CHRONOS_PORT:-8080}:8080`.
   - Proxies `/api/`, `/healthz`, `/readyz`, and `/openapi.yaml` to `backend:8080` with SSE buffering disabled.
   - Resource limits: `0.25` CPU, `128M` RAM.

## Startup Commands

```bash
cp .env.example .env
# Edit .env to set POSTGRES_PASSWORD and CHRONOS_PORT if needed
docker compose -p chronos up -d --build
```

Verify health:
```bash
curl -fsS "http://127.0.0.1:${CHRONOS_PORT:-8080}/readyz"
```

## Reverse Proxy / TLS Note

Because Chronos binds exclusively to `127.0.0.1:${CHRONOS_PORT}`, external TLS termination (such as NGINX or Cloudflare Tunnel) should forward traffic to `127.0.0.1:${CHRONOS_PORT}` and set `COOKIE_SECURE=true` and `CORS_ALLOWED_ORIGINS` to your public origin in `.env`.
