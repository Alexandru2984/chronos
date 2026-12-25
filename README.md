# CHRONOS — Branching Universe Simulation Engine

Chronos is a full-stack web application for constructing fictional universes, defining deterministic integer simulation laws, evolving civilizations across discrete ticks, branching historical timelines from any committed tick, and comparing diverging outcomes.

## Key Capabilities

- **Authoritative Deterministic Engine (Go 1.26)**: Pure signed 64-bit integer tick engine (`backend/internal/engine`) with overflow-safe 128-bit intermediate arithmetic, explicit serializable SplitMix64 PRNG, stable entity ordering, canonical JSON serialization, and SHA-256 state hashing.
- **Branching Timelines & Snapshots**: Every universe starts with a root timeline at tick `0`. Fork timelines from any historical tick—including nested branches—with full parent/child isolation, historical snapshot inspection, and deterministic replay verification.
- **Declarative Rule & Event Engines**: Configure base physics rates, validated declarative conditional rules (`gt`, `gte`, `lt`, `lte`, `eq`, `neq` with `AND`/`OR`), scheduled events, and one-time idempotent conditional events with zero arbitrary code execution.
- **Bounded Asynchronous Execution & SSE**: Bounded Go worker pool with per-timeline PostgreSQL unique concurrency guard, transactional per-tick persistence, live Server-Sent Events progress streaming, safe cancellation, and crash/restart job recovery.
- **Timeline Comparison Engine**: Compare 2–6 timelines with divergence tick detection, absolute and safe percentage differences (never `NaN`/`Infinity`), multi-timeline Recharts overlays, side-by-side faction diffs, and event logs.
- **Authentication, Authorization & Sharing**: Argon2id password hashing, SHA-256 hashed session tokens, server-verified CSRF tokens, private account isolation, read-only user sharing, and capability share links.
- **Versioned Import & Export**: Credential-free JSON export and strictly validated transactional import with cycle detection and SHA-256 snapshot verification.

## Quick Start (Docker Compose)

```bash
cp .env.example .env
# Edit .env and set a strong POSTGRES_PASSWORD
docker compose -p chronos up -d --build
```

Once healthy, access both the frontend and REST/SSE API through the single localhost entry point:

- Application UI: `http://127.0.0.1:${CHRONOS_PORT:-8080}`
- Health / Readiness: `http://127.0.0.1:${CHRONOS_PORT:-8080}/healthz` and `/readyz`
- OpenAPI 3.1 Spec: `http://127.0.0.1:${CHRONOS_PORT:-8080}/api/v1/openapi.yaml`

## Local Development Commands

### Backend (Go 1.26)
```bash
cd backend
go vet ./...
go test -v -race ./...
go build -o ./chronos-backend ./cmd/chronos
```

### Frontend (React + TypeScript + Vite)
```bash
cd frontend
npm ci
npm run typecheck
npm test
npm run build
```

## Documentation

- [Architecture Overview](docs/architecture.md)
- [Deterministic Simulation Engine & Canonical Serialization](docs/simulation-engine.md)
- [REST & SSE API Reference](docs/api.md) (OpenAPI spec: `backend/openapi/openapi.yaml`)
- [Deployment Guide](docs/deployment.md)
- [Testing Guide](docs/testing.md)
- [Security Architecture](docs/security.md)
- [Known Limitations](docs/limitations.md)
