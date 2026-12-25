# Chronos

Chronos is a deterministic, branching-universe simulation web application. Users can create fictional universes, configure factions and initial conditions, simulate tick-based evolution, fork timelines at historical ticks, and compare alternate outcomes.

## Stack

- Backend: Go 1.26, Gin, pgx, PostgreSQL 17
- Frontend: React, TypeScript (strict), Vite, Tailwind CSS, React Flow, Recharts
- Infra: Docker Compose (multi-stage builds), GitHub Actions

## Features (implemented)

- User registration/login/logout with bcrypt password hashing and HttpOnly session cookies
- Ownership-based authorization for universes/timelines
- Universe CRUD (create/list/get/update/delete), archive flag, seed/config, initial factions
- Timeline creation, forking from historical tick, listing, rename/archive/delete (with child protection)
- Deterministic tick-based simulation engine (backend-authoritative) with canonical JSON state hashing (SHA-256)
- Scheduled and conditional events with persistent execution records and idempotent application
- Snapshot persistence per committed tick and historical inspection
- Asynchronous simulation jobs with polling and SSE stream endpoint, cancellation, and restart recovery
- Timeline comparison endpoint and UI
- Import/export (JSON, versioned) for universe definitions
- Containerized deployment with a single HTTP entry point

## Quick start (Docker)

```bash
cp .env.example .env
# edit POSTGRES_PASSWORD if desired
docker compose -p chronos up -d --build
```

The app will be available at `http://127.0.0.1:${CHRONOS_PORT:-8080}` (frontend + API through the same entry point).

## Local development

### Backend

Requirements: Go 1.26+, PostgreSQL.

```bash
export DATABASE_URL='postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable'
cd backend
go run ./cmd/server
```

The backend listens on `:8080` by default and runs migrations automatically on startup.

### Frontend

```bash
cd frontend
npm install
npm run dev
```

Vite proxies `/api`, `/healthz`, and `/readyz` to `http://localhost:8080`.

## Tests

Backend:

```bash
cd backend
go test ./...
```

Frontend:

```bash
cd frontend
npm run test
npm run build
```

## API

Base prefix: `/api/v1`. See `docs/api.md` and `docs/openapi.yaml`.

## Documentation

- `docs/architecture.md`
- `docs/simulation-engine.md`
- `docs/api.md`
- `docs/deployment.md`
- `docs/testing.md`
- `docs/security.md`
- `docs/limitations.md`

## Notes

- Simulation is deterministic for the same initial state, seed/rules, and ordered event sequence.
- The default maximum job length is 1000 ticks (`MAX_SIM_TICKS`).
- Do not expose this benchmark deployment publicly without reviewing security settings (TLS termination, cookie secure flag, CORS/origin policy).
