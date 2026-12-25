# Chronos — Branching Universe Simulation Engine

Chronos is a self-contained web application for creating fictional universes,
defining their laws, simulating deterministic tick-based histories, branching
those histories into independent timelines, and comparing alternative outcomes.

- **Backend:** Go 1.26, Gin, pgx (PostgreSQL), REST + Server-Sent Events,
  transactional persistence, bounded asynchronous worker pool.
- **Frontend:** React 18, TypeScript strict mode, Vite, Tailwind CSS,
  React Flow (timeline graph), Recharts (statistics).
- **Database:** PostgreSQL 17 with versioned SQL migrations applied
  automatically on startup.
- **Infrastructure:** multi-stage Docker builds and a single-entry-point
  Compose deployment.

## Quick start (containerized)

```bash
cp .env.example .env
# adjust POSTGRES_PASSWORD and CHRONOS_PORT if needed
docker compose -p chronos up -d --build
```

Open <http://127.0.0.1:${CHRONOS_PORT:-8080}>.

The frontend container publishes `127.0.0.1:${CHRONOS_PORT}` and proxies
`/api` to the backend on the internal Compose network. PostgreSQL is never
published. Migrations run automatically before the API starts serving.

## Local development

Backend:

```bash
cd backend
export DATABASE_URL="postgres://chronos:chronos@127.0.0.1:5432/chronos?sslmode=disable"
export MIGRATIONS_DIR=../migrations
go test ./...
go run ./cmd/server
```

Frontend:

```bash
cd web
npm ci
npm run dev        # http://127.0.0.1:5173, proxies /api to 127.0.0.1:8080
npm run typecheck
npm test
npm run build
```

## Feature overview

- User registration, login/logout, profile, Argon2id password hashing,
  cookie sessions with CSRF protection.
- Private universes with read-only sharing and account-level isolation.
- Universe create/edit/duplicate/archive/restore/delete, JSON import/export.
- Factions, resources, production/consumption modifiers and diplomatic
  relationships.
- Declarative rules: resource production/consumption rates, growth/decline,
  stability penalty/recovery, technology growth and conditional rules with
  `gt/gte/lt/lte/eq/neq` plus AND/OR composition.
- Scheduled and conditional events with resource, population, technology,
  stability and relationship effects; idempotent execution history.
- Tick-based deterministic simulation with exact reference behaviour,
  integer saturation, canonical SHA-256 state hashes and replay.
- Timeline branching from any committed tick, nested branches, independent
  advancement, archived/deleted lifecycle and an interactive React Flow graph.
- Asynchronous jobs over a bounded worker pool with progress SSE, cancellation,
  restart recovery and per-timeline concurrency rejection.
- Comparison workspace with absolute/percentage differences, historical
  charts, executed-event histories and divergence ticks.
- Dark/light themes and responsive desktop/mobile layouts.

## Reference scenario

With the default rules, a faction at `population=100, food=100, energy=100,
materials=100, technology=10, stability=500` evolves as follows:

| tick | population | food | energy | materials | technology | stability |
|------|-----------:|-----:|-------:|----------:|-----------:|----------:|
| 1    | 101        | 200  | 100    | 110       | 10         | 505       |
| 2    | 102        | 301  | 100    | 120       | 10         | 510       |

This scenario is asserted exactly by both the engine tests and HTTP integration
tests.

## Documentation

- [Architecture](docs/architecture.md)
- [Simulation engine](docs/simulation-engine.md)
- [API](docs/api.md) and the machine-readable [OpenAPI specification](api/openapi.yaml)
- [Deployment](docs/deployment.md)
- [Testing](docs/testing.md)
- [Security](docs/security.md)
- [Limitations](docs/limitations.md)

## Repository layout

```
api/openapi.yaml        OpenAPI 3.0 specification
backend/                Go module (cmd/server + internal packages)
deploy/nginx.conf       Frontend reverse proxy configuration
docs/                   Technical documentation
migrations/             Versioned PostgreSQL migrations
web/                    React/TypeScript frontend (Vite)
compose.yaml            Single-entry-point container deployment
```
