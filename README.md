# Chronos — Branching Universe Simulation Engine

Chronos lets users create fictional universes, define their laws, simulate
their deterministic evolution tick by tick, branch alternative timelines from
any historical tick, and compare the outcomes.

- **Backend:** Go 1.26, Gin, pgx (PostgreSQL 17), server-sent events for job
  progress, OpenAPI at `/openapi.yaml`.
- **Frontend:** React + TypeScript (strict), Vite, Tailwind CSS, React Flow
  timeline graph, Recharts comparison charts.
- **Simulation:** a pure, deterministic, integer-only tick engine in
  `backend/internal/sim`. The same initial state, seed, rules and ordered
  event sequence always produce the same state (verified against the
  specification reference scenario).

## Quick start (Docker Compose)

```sh
cp .env.example .env   # adjust values as needed
docker compose -p chronos up -d --build
```

The application is then reachable at `http://127.0.0.1:${CHRONOS_PORT:-8080}`
(default port 8080, bound to localhost only). PostgreSQL is internal-only.
Migrations run automatically on backend startup. See `docs/deployment.md`.

## Quick start (local development)

Prerequisites: Go 1.26, Node 24, PostgreSQL 17.

```sh
# backend (creates tables via migrations on first run)
cd backend
DATABASE_URL="postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable" go run .

# frontend (proxies /api to http://127.0.0.1:18099 by default)
cd ../frontend
npm ci
VITE_BACKEND_URL=http://127.0.0.1:8080 npm run dev
```

## Testing

```sh
cd backend && go test ./...                       # unit tests (sim engine)
TEST_DATABASE_URL=postgres://chronos:chronos@localhost:5432/chronos_test?sslmode=disable \
  go test ./...                                   # + API integration tests
cd ../frontend && npm test                        # Vitest
cd ../frontend && npx playwright test             # Playwright (needs running stack)
```

See `docs/testing.md` for the full matrix.

## Documentation

- `docs/architecture.md` — system design and data model
- `docs/simulation-engine.md` — engine semantics and canonical state format
- `docs/api.md` — REST API reference (also served as OpenAPI at `/openapi.yaml`)
- `docs/deployment.md` — container deployment contract
- `docs/testing.md` — test coverage and commands
- `docs/security.md` — security design
- `docs/limitations.md` — known limitations

## Features

- Registration, login, bcrypt password hashing, hashed session cookies,
  ownership-based authorization, read-only universe sharing.
- Universe CRUD (create wizard with factions/relationships/rules, edit,
  duplicate, archive/restore, confirmed delete), versioned JSON import/export.
- Faction editor (population/resources/technology/stability/modifiers) and
  diplomatic relationships (−100…100 with derived status).
- Declarative rules: base rates plus conditional rules
  (AND/OR predicates with gt/gte/lt/lte/eq/neq, priority-ordered rate effects).
- Events: scheduled and one-time conditional events with persisted,
  idempotent execution history and rich effect types.
- Timelines: root at tick 0, nested branching from any committed tick,
  interactive React Flow graph, independent advancement.
- Asynchronous simulation jobs with SSE progress, cancellation, restart
  recovery, a 1000-tick default job limit, and transactional per-tick commits.
- Snapshots for every committed tick with SHA-256 canonical hashes,
  deterministic replay verification, and a comparison workspace
  (absolute/percentage differences, divergence tick, historical charts).
