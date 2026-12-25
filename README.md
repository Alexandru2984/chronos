# Chronos — Branching Universe Simulation Engine

Chronos is a deterministic, persistent, full-stack web application for constructing fictional universes, configuring civilizations and laws, advancing discrete tick-based simulations, branching historical timelines, and comparing alternative outcomes.

## Core Capabilities

- **Authoritative Deterministic Simulation Engine (Go)**: Pure, database-independent tick engine using overflow-checked signed 64-bit integer arithmetic (`int64`), SplitMix64 deterministic PRNG state, declarative conditional rules (`AND`/`OR`, validated field/operator allowlists), and scheduled/conditional events.
- **Branching Timeline Engine (PostgreSQL 17)**: Root timelines starting at tick 0, historical or live timeline forking (`fork_tick <= current_tick`), nested branching, strict database & application-level isolation between parent, child, and sibling timelines, and cycle prevention.
- **Snapshots & Replay Verification**: Every committed tick persists a full JSON snapshot and a canonical SHA-256 state hash (excluding DB identifiers, wall-clock timestamps, and operational metadata). Timelines can be deterministically replayed from initial state to verify hash consistency.
- **Bounded Asynchronous Job Runner & SSE**: Concurrent worker pool with database-enforced single-active-job-per-timeline locking (`idx_sim_jobs_active_timeline`), transactional per-tick commits, graceful cancellation, restart recovery, and live Server-Sent Events (`/api/v1/jobs/:id/stream`).
- **Authentication, Authorization & Sharing**: `bcrypt` password hashing, hashed session tokens (`SHA-256`) in `HttpOnly` cookies, `X-CSRF-Token` validation, account-level isolation, private universes, and read-only user sharing.
- **Interactive Frontend (React + TypeScript + Vite + Tailwind CSS)**: Universe creation wizard, React Flow interactive timeline DAG, Recharts statistical trajectories, faction/diplomacy/rule/event editors, snapshot inspector, timeline comparison workspace, JSON import/export, and dark/light themes.

## Quick Start (Docker Compose)

1. Copy `.env.example` to `.env` and set strong credentials:
   ```bash
   cp .env.example .env
   ```
2. Build and start the stack:
   ```bash
   docker compose -p chronos up -d --build
   ```
3. Open `http://127.0.0.1:8080` (or `http://127.0.0.1:${CHRONOS_PORT}`).

## Local Development

- **Backend**:
  ```bash
  cd backend
  go build ./...
  go test -v ./...
  ```
- **Frontend**:
  ```bash
  cd frontend
  npm ci
  npm run typecheck
  npm test
  npm run build
  ```

## Documentation

- [Architecture](docs/architecture.md)
- [Simulation Engine & Canonical Serialization](docs/simulation-engine.md)
- [REST API & OpenAPI](docs/api.md) | [OpenAPI Spec](docs/openapi.yaml)
- [Deployment](docs/deployment.md)
- [Testing](docs/testing.md)
- [Security](docs/security.md)
- [Known Limitations](docs/limitations.md)
