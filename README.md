# CHRONOS — Branching Universe Simulation Engine

Chronos is a full-stack web application for constructing fictional universes, configuring civilizations and simulation laws, running deterministic discrete-tick historical simulations, branching alternative timelines from any committed tick, and comparing divergent outcomes.

## Core Capabilities

- **Deterministic Simulation Engine (Go 1.26)**: Pure signed 64-bit integer (`int64`) discrete-tick engine with arbitrary-precision `big.Int` intermediate floor arithmetic, overflow prevention, explicit seed-driven SplitMix64 jitter, canonical UTF-8 JSON state serialization, and SHA-256 snapshot state hashes.
- **Declarative Rule & Event Engines**: Prioritized conditional rules (`gt`, `gte`, `lt`, `lte`, `eq`, `neq` with logical `AND`/`OR` trees) modifying simulation parameters without dynamic code execution, alongside scheduled tick events and non-recursive one-time conditional events with persisted execution ledgers.
- **Historical Branching & Replay**: Root timelines initialized at Tick #0, nested branching from any committed historical tick (`0..current_tick`) with strict parent/child isolation, and cryptographic SHA-256 deterministic replay verification.
- **Bounded Asynchronous Execution & SSE**: Fixed-size Go worker pool with PostgreSQL partial-unique-index timeline job locking, transactional per-tick persistence, mid-run job cancellation preserving committed ticks, restart recovery, and live Server-Sent Events (`/api/v1/jobs/:id/stream`).
- **Comparison & Portable Archives**: Multi-timeline divergence point detection, zero-denominator-safe absolute and percentage differences, overlaid historical Recharts visualizations, interactive React Flow timeline graphs, and transactional credential-free JSON import/export with cycle and SHA-256 tamper rejection.
- **Authentication, Authorization & Sharing**: `bcrypt` password hashing, SHA-256 hashed session credentials (`HttpOnly; SameSite=Lax`), session-bound HMAC-SHA256 CSRF protection, private universe isolation, and read-only user sharing.

## Technology Stack

| Layer | Technologies |
|---|---|
| **Backend** | Go 1.26, Gin HTTP framework, `pgx/v5` (`pgxpool`), standard Go concurrency (`sync`, channels, contexts), REST + SSE, embedded OpenAPI 3.1.0 |
| **Frontend** | React 18, TypeScript (`strict: true`), Vite 6, Tailwind CSS, React Flow (`@xyflow/react`), Recharts |
| **Database** | PostgreSQL 17, versioned embedded SQL migrations (`pg_advisory_lock`), ACID transactional tick commits |
| **Testing** | Go `testing` (`-race`), Vitest + React Testing Library, Playwright headless Chromium E2E |
| **Infrastructure** | Multi-stage rootless Dockerfiles, Docker Compose (`compose.yaml`), GitHub Actions CI |

## Quick Start (Docker Compose)

1. Optionally copy `.env.example` to `.env` and adjust `CHRONOS_PORT` (defaults to `8080`, bound strictly to `127.0.0.1`):
   ```bash
   cp .env.example .env
   ```
2. Build and launch the complete stack:
   ```bash
   docker compose -p chronos up -d --build
   ```
3. Access the single HTTP entry point (serving both the React SPA and `/api/v1/*` endpoints):
   ```text
   http://127.0.0.1:8080
   ```
   - Health check: `http://127.0.0.1:8080/healthz`
   - Readiness check: `http://127.0.0.1:8080/readyz`
   - OpenAPI 3.1.0 specification: `http://127.0.0.1:8080/api/v1/openapi.yaml`

## Local Development & Verification

### Backend
```bash
cd backend
go test -race -v ./...
go build -o bin/chronos ./cmd/chronos
```

### Frontend
```bash
cd frontend
npm ci
npm run typecheck
npm test
npm run build
```

### End-to-End Browser Tests (Playwright)
```bash
cd frontend
npx playwright install chromium
npm run test:e2e
```

## Documentation Index

- [System Architecture](docs/architecture.md)
- [Deterministic Simulation Engine & Canonical Format](docs/simulation-engine.md)
- [REST & SSE API Reference](docs/api.md) — plus [OpenAPI 3.1.0 YAML](backend/openapi/openapi.yaml)
- [Container Deployment Contract](docs/deployment.md)
- [Testing Strategy & Commands](docs/testing.md)
- [Security Model](docs/security.md)
- [Known Limitations](docs/limitations.md)
