# Deployment

## Docker Compose (recommended)

1. Copy environment file:

```bash
cp .env.example .env
```

2. Set a strong `POSTGRES_PASSWORD` in `.env`.

3. Start:

```bash
docker compose -p chronos up -d --build
```

4. Access the app at `http://127.0.0.1:${CHRONOS_PORT:-8080}`.

## Runtime contract

- Single public HTTP entry point: frontend container port 8080, published to `127.0.0.1:${CHRONOS_PORT}`.
- Backend is internal on the Compose network (not published to host).
- PostgreSQL is internal only (no host port).
- DB migrations run automatically on backend startup.
- Health checks: backend `/healthz`, frontend `/`.

## Configuration

See `.env.example`. Key variables:

- `CHRONOS_PORT` (host bind port, default 8080)
- `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`
- `MAX_SIM_TICKS` (default 1000)
- `WORKER_COUNT` (reserved/configured; jobs are bounded per timeline)
- `COOKIE_SECURE` (set `true` when behind HTTPS)

## Operations

```bash
docker compose -p chronos ps
docker compose -p chronos logs -f backend
docker compose -p chronos down
```

Data is stored in the `chronos_pgdata` Docker volume.

## Security notes for deployment

- The compose file binds to localhost only. Do not expose it publicly without TLS and secure cookies.
- Set strong DB credentials.
- Do not mount secrets into images; use environment variables / secret management appropriate to the environment.
