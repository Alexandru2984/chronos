# Chronos — Branching Universe Simulation Engine

Chronos is a deterministic, tick-based simulation platform for constructing fictional universes, defining their laws, branching historical timelines and comparing alternative outcomes.

The authoritative simulation engine runs in Go; PostgreSQL 17 is the persistent source of truth; React + TypeScript provides the interface.

## Features

- Deterministic discrete-tick simulation with signed 64-bit arithmetic, stable entity ordering and explicit PRNG state.
- Declarative simulation rules (resource rates, growth/decline, stability, technology bonuses, conditional rules with AND/OR).
- Scheduled and one-time/repeating conditional events with resource, population, technology, stability and diplomacy effects.
- Root timelines, branching from any committed historical tick, nested branching and full parent/child isolation.
- Transactional snapshots with canonical state serialization and SHA-256 hashes; deterministic replay.
- Bounded asynchronous simulation jobs with progress streaming via Server-Sent Events and cancellation.
- Timeline comparison with absolute and percentage differences (null on zero denominators), divergence detection and historical charts.
- Versioned JSON import/export of complete universe definitions, timelines, snapshots and event histories.
- Account registration, bcrypt password hashing, HttpOnly DB-backed sessions, ownership authorization and read-only sharing.
- Dark/light themes, responsive desktop/mobile layout, interactive React Flow timeline graph and Recharts analytics.

## Quick start (Docker Compose)

```bash
cp .env.example .env
# Edit POSTGRES_PASSWORD in .env
docker compose -p chronos up -d --build
```

Open `http://127.0.0.1:${CHRONOS_PORT:-8080}`. The API is served through the same entry point under `/api/v1`, OpenAPI specification at `/api/v1/openapi.yaml`, probes at `/healthz` and `/readyz`. Migrations run automatically at backend startup.

## Local development

Backend (Go 1.26 + PostgreSQL 17):

```bash
cd backend
CHRONOS_DATABASE_URL='postgres://chronos:chronos@127.0.0.1:5432/chronos?sslmode=disable' go run ./cmd/chronos
```

Frontend (Vite dev server proxies `/api` to `http://127.0.0.1:8081`):

```bash
cd frontend
npm ci
npm run dev
```

## Tests

```bash
cd backend
CHRONOS_TEST_DATABASE_URL='postgres://chronos@127.0.0.1:5432/chronos_test?sslmode=disable' go test ./...

cd frontend
npm run typecheck
npm test
npm run test:e2e   # requires a running Chronos instance at CHRONOS_E2E_URL
```

## Documentation

- [Architecture](docs/architecture.md)
- [Simulation engine and canonical format](docs/simulation-engine.md)
- [REST API](docs/api.md) and [OpenAPI specification](backend/internal/api/openapi.yaml)
- [Deployment](docs/deployment.md)
- [Testing](docs/testing.md)
- [Security](docs/security.md)
- [Limitations](docs/limitations.md)
