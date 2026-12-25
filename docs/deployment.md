# Deployment

## Docker Compose (supported path)

```sh
cp .env.example .env        # set CHRONOS_PORT and credentials
docker compose -p chronos up -d --build
```

- Single published HTTP entry point: `http://127.0.0.1:${CHRONOS_PORT:-8080}`.
  Only `127.0.0.1` is bound on the host; PostgreSQL is never published.
- Services: `frontend` (unprivileged nginx serving the SPA and proxying
  `/api` to the backend, SSE unbuffered), `backend` (Go, port 8080 internal,
  non-root user, migrations applied automatically at startup), `db`
  (PostgreSQL 17 on its own internal network + named volume).
- Health checks: database `pg_isready`, backend `/healthz`, frontend `/`.
  The frontend starts only after the backend is healthy.
- Resource limits: backend 1 CPU / 512 MiB, frontend 0.25 CPU / 128 MiB,
  PostgreSQL 0.5 CPU / 512 MiB.
- Configuration via environment (see `.env.example`):
  `CHRONOS_PORT`, `POSTGRES_USER/PASSWORD/DB`, `CHRONOS_MAX_JOB_TICKS`
  (default 1000), `CHRONOS_WORKERS` (default 4),
  `CHRONOS_COOKIE_SECURE` (set `true` behind HTTPS).

Validate the configuration without starting anything:

```sh
docker compose config --quiet
```

## Local development (no containers)

```sh
# PostgreSQL 17 reachable at DATABASE_URL, then:
cd backend && go run .        # PORT env, default 8080
cd frontend && npm ci && npm run dev   # Vite proxies /api to VITE_BACKEND_URL (default http://127.0.0.1:18099)
```

## Notes

- The database is the only stateful component; back up the `db_data` volume.
- All simulation progress is durable: jobs interrupted by a restart are
  re-queued and resume from the last committed snapshot.
- No host networking, privileged containers, fixed container names, Docker
  socket mounts, or host directory mounts are used. External exposure
  (reverse proxy / tunnel / DNS) is intentionally out of scope and handled by
  the deployment team; terminate TLS in front of the frontend and set
  `CHRONOS_COOKIE_SECURE=true` accordingly.
