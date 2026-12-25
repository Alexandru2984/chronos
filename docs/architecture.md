# Chronos System Architecture

## High-Level Topology

Chronos is structured as a three-tier containerized web application exposed through a single HTTP entry point on internal port `8080` (published exclusively on `127.0.0.1:${CHRONOS_PORT:-8080}`):

```text
127.0.0.1:${CHRONOS_PORT}
        │
        ▼
┌──────────────────────────────┐
│  frontend (Nginx non-root)   │  0.25 CPU / 128 MiB RAM
│  - Serves compiled React SPA │
│  - Proxies /api/*, /healthz, │
│    /readyz (SSE unbuffered)  │
└──────────────┬───────────────┘
               │ internal bridge network (chronos_internal)
               ▼
┌──────────────────────────────┐
│  backend (Go 1.26 / Gin)     │  1.00 CPU / 512 MiB RAM
│  - Automatic SQL migrations  │
│  - Auth, CSRF, RBAC, REST    │
│  - Bounded Job Worker Pool   │
│  - Pure Deterministic Engine │
│  - Comparison & Import/Export│
└──────────────┬───────────────┘
               │ pgxpool (parameterized SQL + ACID transactions)
               ▼
┌──────────────────────────────┐
│  postgres (PostgreSQL 17)    │  0.50 CPU / 512 MiB RAM
│  - Unexposed internal DB     │
│  - Named volume persistence  │
└──────────────────────────────┘
```

## Backend Package Responsibilities

- `cmd/chronos`: Process entrypoint, environment configuration loading, `pgxpool` initialization, automatic advisory-locked migration execution, bounded worker pool startup with interrupted-job recovery, and graceful `SIGINT`/`SIGTERM` HTTP shutdown.
- `internal/domain`: Pure data transfer and domain structs shared across engine, persistence, comparison, import/export, and HTTP handlers.
- `internal/engine`: Pure deterministic discrete-tick simulation engine, declarative rule and condition evaluator, scheduled/conditional event processor, canonical JSON serializer, SHA-256 state hasher, and deterministic replay verifier. Completely decoupled from HTTP and database drivers.
- `internal/store`: Persistence interface (`Store`), embedded SQL migrations (`internal/store/migrations`), authoritative PostgreSQL 17 implementation (`internal/store/postgres`), and ACID-equivalent test double (`internal/store/teststore`) for unit and sandbox tests.
- `internal/jobs`: Bounded Go worker pool (`SIMULATION_WORKERS`), per-timeline mutex locking, cooperative job cancellation (`context.CancelFunc` + transactional DB status check), restart recovery (`RecoverIncompleteJobs`), and non-blocking Server-Sent Events pub/sub broker.
- `internal/compare`: Multi-timeline divergence point detection, zero-denominator-safe `MetricDelta` computation, side-by-side entity alignment, and historical chart series aggregation.
- `internal/imex`: Portable versioned JSON export/import validator featuring 3-color DFS cycle detection, fork-tick lineage verification, rule/event validation, and snapshot SHA-256 integrity checks.
- `internal/auth` & `internal/api`: `bcrypt` password hashing, SHA-256 session token hashing, HMAC-SHA256 CSRF verification, HTTP security headers, body size caps, and Gin REST/SSE handlers.

## Database Schema Overview

All 13 core domain models are normalized in `000001_init.up.sql`:

1. `users`: Accounts, `bcrypt` password hashes, display preferences.
2. `sessions`: `token_hash` (SHA-256 digest of bearer/cookie token; plaintext tokens are never stored), expiry, revocation timestamp.
3. `universes`: Universe metadata, owner FK, deterministic `seed`, archive and sharing flags.
4. `universe_shares`: Read-only account-to-account sharing grants (`UNIQUE(universe_id, shared_with_user_id)`).
5. `factions`: Initial civilization definitions, stockpiles, technology/stability bounds, and basis-point modifiers.
6. `relationships`: Directed diplomatic stances (`score BETWEEN -100 AND 100`, `cooperative` / `neutral` / `hostile`).
7. `timelines`: Root and branched timelines with self-referencing `parent_timeline_id REFERENCES timelines(id) ON DELETE RESTRICT` and `CHECK (current_tick >= fork_tick)`.
8. `simulation_rules`: JSONB base rules and prioritized declarative conditional rules scoped to universe defaults or individual timelines.
9. `scheduled_events`: Tick-targeted timeline events (`UNIQUE(timeline_id, event_key)`).
10. `conditional_events`: Predicate-triggered timeline events with `one_time` guarantee.
11. `event_executions`: Immutable execution audit records (`UNIQUE(timeline_id, event_key, executed_tick)`).
12. `snapshots`: Canonical `state_json` and 64-character lowercase hex SHA-256 `state_hash` (`UNIQUE(timeline_id, tick)`).
13. `simulation_jobs`: Job lifecycle tracking with partial unique index `WHERE status IN ('queued', 'running')` enforcing at most one active simulation job per timeline at the database level.

## Frontend Architecture

- Built with React 18, TypeScript strict mode, Tailwind CSS (`darkMode: 'class'`), React Router, `@xyflow/react`, and `recharts`.
- `src/api/client.ts` centralizes all REST calls, automatically attaches `X-CSRF-Token` on mutating requests, and manages authenticated `EventSource` SSE subscriptions for live job progress.
- `UniverseWorkspacePage` coordinates six specialized workspaces: interactive DAG visualization + live simulator & historical snapshot inspector, faction & diplomacy editor, declarative rule editor, event editor & execution ledger, multi-timeline comparison workspace, and universe settings/sharing/export.
