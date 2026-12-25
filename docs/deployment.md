# Deployment

## Docker Compose

Requirements: Docker Engine with Compose v2.

```bash
docker compose -p chronos up -d --build
curl http://127.0.0.1:8080/readyz
```

Open `http://127.0.0.1:8080`. Set `CHRONOS_PORT` to publish a different host
port. The port is bound to `127.0.0.1` only.

| Service | Image | Limits | Notes |
| --- | --- | --- | --- |
| `secrets` | `postgres:17-alpine` | - | One-shot; writes the database password to a volume, then exits |
| `postgres` | `postgres:17-alpine` | 0.5 CPU, 512 MiB | Internal network only, volume `pgdata` |
| `backend` | built from `backend/` | 1 CPU, 512 MiB | Distroless, non-root, read-only, migrates on start |
| `frontend` | built from `frontend/` | 0.25 CPU, 128 MiB | Unprivileged nginx, the only published port |

`secrets` runs as root inside its container, with all capabilities dropped, no
network and a read-only root filesystem, because it has to create a file in a
new volume. The long-running containers are non-root.

## Configuration

Copy `.env.example` to `.env`; every variable is optional.

| Variable | Default | Meaning |
| --- | --- | --- |
| `CHRONOS_PORT` | 8080 | Published host port |
| `POSTGRES_PASSWORD` | random | Database password, applied at first initialization |
| `CHRONOS_COOKIE_SECURE` | auto | `auto` follows `X-Forwarded-Proto` |
| `CHRONOS_ALLOWED_ORIGINS` | empty | Extra CORS origins |
| `CHRONOS_WORKERS` | 2 | Concurrent simulation jobs |
| `CHRONOS_MAX_JOB_TICKS` | 1000 | Ticks per job |
| `CHRONOS_MAX_TIMELINE_TICK` | 10000 | Ticks per timeline |
| `CHRONOS_SESSION_TTL_HOURS` | 168 | Session lifetime |
| `CHRONOS_AUTH_RATE_PER_MINUTE` | 60 | Sign-in and registration attempts per address |

The backend alone also reads `CHRONOS_DATABASE_URL` (or the libpq `PG*`
variables), `CHRONOS_DATABASE_PASSWORD_FILE` and `CHRONOS_LISTEN_ADDR`
(`:8080`). It refuses to start on invalid configuration.

The frontend's job limit field accepts at most 1000 ticks; raising
`CHRONOS_MAX_JOB_TICKS` affects API clients only.

## TLS

The stack serves plain HTTP on the loopback interface. To expose it, put a TLS
terminating reverse proxy in front that sets `X-Forwarded-Proto: https` and
appends the client address to `X-Forwarded-For`, and set
`CHRONOS_COOKIE_SECURE=true`. This project configures no DNS, tunnel or host
web server.

## Operations

- Logs: `docker compose -p chronos logs -f backend` (JSON, rotated at 3 x 10 MiB).
- Backup: `docker compose -p chronos exec postgres pg_dump -U chronos chronos > chronos.sql`.
- Upgrade: take a backup, then `up -d --build`. Migrations run automatically and
  are forward only; rolling back means restoring the backup.
- Stop: `docker compose -p chronos down`. Adding `-v` also deletes the data.
- Run one backend instance. Job recovery and rate limiting assume it.

## Without Docker

```bash
cd backend
CHRONOS_DATABASE_URL='postgres://user@127.0.0.1:5432/chronos?sslmode=disable' \
CHRONOS_LISTEN_ADDR=127.0.0.1:8080 go run ./cmd/chronos

cd frontend
npm ci
npm run dev   # proxies /api to http://127.0.0.1:8080 (CHRONOS_API_TARGET)
```
