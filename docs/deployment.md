# Deployment

## Docker Compose

The root `compose.yaml` provides a complete local deployment.

### Prerequisites

- Docker with Compose plugin

### Configuration

Copy `.env.example` to `.env` and adjust values as needed.

Important variables:

- `CHRONOS_PORT` — published host port (bound to `127.0.0.1`)
- `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`
- `MAX_SIM_TICKS`, `WORKER_COUNT`

### Start

```bash
docker compose -p chronos up -d --build
```

### Access

- `http://127.0.0.1:${CHRONOS_PORT:-8080}`

Only the frontend entry point is published. PostgreSQL is not published to the host.

## Deployment contract notes

- One HTTP entry point (frontend Nginx) serves UI and proxies `/api/*` to backend.
- Internal HTTP entry point is port 8080.
- Published port binds to `127.0.0.1` only.
- Database migrations run automatically on backend startup.
- Services use health checks.
- Containers run as non-root users.
- Compose uses project-scoped network/volume (no fixed container names).

## Resource limits

Compose `deploy.resources.limits` are configured as:

- backend: 1 CPU, 512M
- frontend: 0.25 CPU, 128M
- postgres: 0.5 CPU, 512M

Note: some local Docker Compose implementations may ignore `deploy` limits outside Swarm mode; limits are still declared in `compose.yaml`.

## Operations

Check status:

```bash
docker compose -p chronos ps
```

View logs:

```bash
docker compose -p chronos logs -f backend
```

Stop:

```bash
docker compose -p chronos down
```
