# Chronos — Branching Universe Simulation Engine

Chronos is a full-stack web application for constructing fictional universes, defining their laws,
running deterministic tick-based simulations, branching alternative timelines from committed
historical states, and comparing outcomes.

The authoritative simulation engine lives in the Go backend. It is deterministic, persistent,
transactional per tick, and independent of HTTP handlers and database internals.

## Stack

- **Backend:** Go 1.26, Gin, pgx/v5, standard Go concurrency primitives, REST + Server-Sent Events, OpenAPI 3.1
- **Frontend:** React 18, TypeScript (strict), Vite, Tailwind CSS, React Flow (`@xyflow/react`), Recharts
- **Database:** PostgreSQL 17 with versioned SQL migrations (embedded and applied automatically on startup)
- **Tests:** Go testing (engine + PostgreSQL API integration), Vitest + Testing Library, Playwright
- **Infrastructure:** Docker, Docker Compose, multi-stage non-root images, GitHub Actions

## Quick start with Docker Compose

```bash
cp .env.example .env
# Edit POSTGRES_PASSWORD and any optional settings in .env
docker compose -p chronos up -d --build
```

Open `http://127.0.0.1:${CHRONOS_PORT:-8080}`. The same single HTTP entry point serves the
frontend, the REST API under `/api/v1`, `/healthz`, and `/readyz`. PostgreSQL is never published
to the host.

Stop with:

```bash
docker compose -p chronos down
```

See [docs/deployment.md](docs/deployment.md) for configuration, health checks, resource limits,
migrations, and rollback notes.

## Local development

Prerequisites: Go 1.26, Node.js 24, PostgreSQL 17 (or compatible), npm.

```bash
# 1. Start PostgreSQL and create a database, e.g.:
#    createdb chronos
#
# 2. Backend (migrations run automatically on startup)
cd backend
DATABASE_URL="postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable" \
  CHRONOS_ADDR=":8081" go run ./cmd/server

# 3. Frontend (Vite proxy forwards /api, /healthz, /readyz to the backend)
cd frontend
npm ci
VITE_API_PROXY="http://127.0.0.1:8081" npm run dev
```

Open `http://127.0.0.1:5173`.

## Tests and checks

```bash
# Backend engine + API integration tests (integration tests require TEST_DATABASE_URL)
cd backend
go vet ./...
TEST_DATABASE_URL="postgres://chronos:chronos@localhost:5432/chronos_test?sslmode=disable" go test ./... -count=1
go build ./cmd/server

# Frontend typecheck, unit tests and production build
cd frontend
npm run typecheck
npm test
npm run build

# Playwright end-to-end tests against a running application
PLAYWRIGHT_BASE_URL="http://127.0.0.1:8080" npx playwright test

# Compose validation
docker compose config
```

The backend integration test harness drops and recreates the `public` schema of the database
pointed to by `TEST_DATABASE_URL`; never point it at a database with data you care about.

## Features

- Account registration, login, logout, server-side sessions with hashed tokens, bcrypt passwords,
  profile and password management, per-owner authorization, and read-only share links.
- Universe creation wizard and editor: metadata, seed, factions, diplomatic relationships,
  production/consumption modifiers, declarative simulation rules, and initial events.
- Universe lifecycle: edit, duplicate (deep copy), archive/restore, delete with confirmation,
  versioned JSON export and transactional import with validation.
- Deterministic simulation engine: signed 64-bit integer values, validated bounds, overflow
  detection, explicit splitmix64 PRNG state, default reference rules, and exact tick ordering.
- Rule engine: configurable base rates plus declarative conditional rules with AND/OR groups,
  comparison operators, stable IDs, priorities and per-tick effects. No code execution.
- Event engine: scheduled (one-time or repeating) and conditional (one-time by default) events with
  resource, population, technology, stability and relationship effects, deterministic chance,
  persisted execution history and idempotent execution.
- Timeline engine: root timeline at tick 0, forking from any committed tick, nested branching,
  independent advancement, immutable inherited snapshots, rename, archive, validated deletion.
- Snapshots and replay: canonical JSON state, SHA-256 hashes, tick inspector, and deterministic
  replay verification from the timeline base tick.
- Simulation jobs: bounded worker pool, one active job per timeline enforced by a unique partial
  index, per-tick transactional commits, SSE live progress, cancellation preserving the last
  committed tick, and restart recovery.
- Comparison engine: 2–8 timelines, aggregate metrics, absolute and percentage differences (null
  when the denominator is zero), historical series, divergence ticks, executed-event differences,
  and side-by-side faction state.
- Polished responsive React interface with light/dark themes, loading/empty/error states,
  accessible dialogs and forms, interactive React Flow timeline graph, and Recharts charts.

## Documentation

- [docs/architecture.md](docs/architecture.md) — system architecture and data model
- [docs/simulation-engine.md](docs/simulation-engine.md) — tick semantics, rules, events, canonical hashing
- [docs/api.md](docs/api.md) — API overview and error conventions (full spec: [docs/openapi.yaml](docs/openapi.yaml))
- [docs/deployment.md](docs/deployment.md) — Docker Compose, configuration, health, rollback
- [docs/testing.md](docs/testing.md) — test commands and coverage map
- [docs/security.md](docs/security.md) — security controls and operational guidance
- [docs/limitations.md](docs/limitations.md) — known limitations and non-goals
- [docs/openapi.yaml](docs/openapi.yaml) — OpenAPI 3.1 specification (also served at `/api/v1/openapi.yaml`)

## Repository layout

```
backend/
  cmd/server/            Go HTTP server entry point
  internal/api/          Gin handlers, middleware, comparison, sharing, OpenAPI embed
  internal/auth/         bcrypt password hashing and token helpers
  internal/config/       environment configuration
  internal/db/           pgx pool and versioned migration runner
  internal/engine/       pure deterministic simulation, rules, events, canonical hashing
  internal/jobs/         bounded worker pool, cancellation, SSE broker
  internal/store/        PostgreSQL persistence, snapshots, forks, exports/imports
  migrations/            embedded versioned SQL migrations
frontend/
  src/                   React + TypeScript application
  e2e/                   Playwright end-to-end tests
  nginx.conf             production reverse proxy and static serving
docs/                    documentation and OpenAPI specification
compose.yaml             deployment contract
```
