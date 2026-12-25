# Chronos Architecture

## High-Level Topology

Chronos consists of three containerized services communicating over a private Docker bridge network (`chronos_internal`):

1. **Frontend / Entry Point (`nginxinc/nginx-unprivileged:1.27-alpine`, port 8080)**:
   - Serves the compiled React/TypeScript/Vite single-page application.
   - Proxies `/api/*`, `/healthz`, and `/readyz` to `http://backend:8080`.
   - Disables proxy buffering (`proxy_buffering off`) on `/api/v1/jobs/*/stream` to support real-time Server-Sent Events (SSE).
   - Bound exclusively to `127.0.0.1:${CHRONOS_PORT:-8080}` on the host.
2. **Backend (`golang:1.26` -> `alpine:3.21`, non-root UID `10001`, port 8080)**:
   - Authoritative simulation engine, REST API (Gin), SSE broker, bounded job worker pool, authentication/authorization layer, and automatic SQL migration runner.
3. **Database (`postgres:17-alpine`, internal only)**:
   - Authoritative persistent data store for users, sessions, universes, factions, relationships, timelines, rules, events, event executions, snapshots, simulation jobs, and read-only shares.
   - Never exposed directly to the host network.

## Backend Layering

```
backend/
├── cmd/chronos/main.go       # Process bootstrap, graceful shutdown, migration & worker startup
├── migrations/               # Embedded versioned SQL migrations (*.up.sql / *.down.sql)
├── openapi/                  # Embedded OpenAPI 3.1 YAML specification
└── internal/
    ├── config/               # Environment variable parsing & bounds validation
    ├── db/                   # pgxpool initialization & advisory-locked migration runner
    ├── domain/               # Core domain entities & canonical simulation state structs
    ├── engine/               # Pure deterministic simulation, rules, events, hashing, comparison (zero HTTP/DB deps)
    ├── auth/                 # Argon2id hashing, SHA-256 token digests, constant-time comparison
    ├── repository/           # Parameterized PostgreSQL queries, transactions, export/import
    ├── jobs/                 # Bounded Go worker pool, SSE pub/sub broker, cancellation, restart recovery
    ├── service/              # Business rules, ownership/share authorization, replay verification
    └── api/                  # Gin router, security/CORS/CSRF/body-limit middleware, HTTP & SSE handlers
```

## Concurrency & Data Isolation

- **Bounded Worker Pool**: `jobs.Runner` launches a fixed number of goroutines (`SIMULATION_WORKERS`, default `4`) consuming from a bounded channel. Unlimited goroutine spawning is avoided.
- **Per-Timeline Execution Guard**: A PostgreSQL partial unique index `idx_simulation_jobs_one_active_per_timeline` on `simulation_jobs(timeline_id) WHERE status IN ('queued', 'running')` guarantees at the database level that two conflicting jobs cannot run simultaneously on the same timeline.
- **Transactional Tick Commits**: Each tick persists its `snapshots` row, any `event_executions` rows, `timeline_events` execution status updates, `timelines.current_tick`, and `simulation_jobs.current_tick` inside a single `FOR UPDATE`-locked transaction.
- **Branch Isolation**: Forking a timeline copies parent snapshots (`tick <= fork_tick`), rules, events (resetting any event executed after `fork_tick` back to `pending`), and historical event executions (`tick <= fork_tick`) inside one transaction. Subsequent mutations on a child timeline never touch its parent or siblings.

## Frontend Architecture

- **React 18 + TypeScript (strict mode)** bundled with **Vite** and styled with **Tailwind CSS** (class-based dark/light theme).
- **React Flow (`@xyflow/react`)** renders interactive branching timeline graphs with automatic tree layout, zoom/pan controls, and minimap.
- **Recharts** renders responsive historical charts for single timelines and multi-timeline comparison overlays.
- **Typed API Client (`src/api/client.ts`)** handles cookie credentials, `X-CSRF-Token` headers on mutating requests, typed error handling, and `EventSource` SSE subscriptions.
