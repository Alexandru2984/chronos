# Architecture

## Overview

Chronos is a single-page React application backed by a Go HTTP service and PostgreSQL.

```
Browser (React/Vite/Tailwind, React Flow, Recharts)
        │  same-origin HTTP + SSE (session cookie)
        ▼
Frontend container: nginx (port 8080, non-root)
  ├── static SPA assets and history fallback
  ├── /api/*, /healthz, /readyz → backend:8081
  └── /api/v1/jobs/*/stream → unbuffered SSE proxy
        │
        ▼
Backend container: Go + Gin (port 8081, non-root, no-new-privileges)
  ├── internal/api       HTTP transport, validation, auth/CSRF/CORS, SSE
  ├── internal/jobs      bounded workers, cancellation, restart recovery, broker
  ├── internal/store     pgx queries, transactions, forks, export/import
  ├── internal/engine    pure deterministic simulation core (no I/O)
  └── migrations         embedded versioned SQL, applied automatically on startup
        │
        ▼
PostgreSQL 17 container (internal network only, named volume)
```

Only the frontend port is published, exclusively on `127.0.0.1:${CHRONOS_PORT}`. The backend and
database communicate over the private Compose network.

## Key design decisions

### Authoritative backend simulation
`internal/engine` contains all simulation logic as pure Go functions over value types. It does not
import HTTP, database, time, or global RNG packages. Both synchronous simulation requests and
asynchronous jobs call the same `engine.AdvanceTick`. The frontend only renders API data and never
computes simulation results.

### Transactional tick persistence
Each committed tick is one PostgreSQL transaction (`store.CommitTick`) that:
1. locks the job row and verifies it is still `running` and not cancel-requested;
2. locks the timeline row and verifies `current_tick` equals the expected previous tick;
3. inserts the immutable snapshot (`timeline_id, tick, state, state_hash`);
4. inserts event execution records with a unique `(timeline_id, event_stable_id, tick)` constraint;
5. advances `timelines.current_tick` and increments `simulation_jobs.ticks_completed`.

Cancellation, conflicts, crashes, or partial errors therefore never leave a tick half-applied. The
last committed tick is always the timeline's `current_tick` and has a matching snapshot.

### Snapshot immutability and branching isolation
Snapshots are append-only rows keyed by `(timeline_id, tick)`. Forking a timeline reads the parent
snapshot at the selected fork tick and creates new snapshot rows (including inherited history
0..fork tick), new event rows, and copied execution history for the child. Nothing in the child
references mutable parent state, so child advancement cannot mutate the parent, siblings, or
shared history. Historical snapshot hashes of the fork tick match the parent exactly.

### Deterministic execution
- Factions are stored and processed in stable identifier order.
- Relationships are ordered by `(source, target)`.
- Scheduled events and conditional events are ordered by stable event ID; conditional rules by
  `(priority, id)`.
- The only randomness is an explicit splitmix64 state stored in the canonical snapshot
  (`rng_state`), seeded from the universe seed or inherited by a fork.
- Core values are signed 64-bit integers with explicit validation bounds and overflow checks.

See [simulation-engine.md](simulation-engine.md) for the complete specification.

### Concurrency and jobs
- A bounded pool of `CHRONOS_WORKERS` goroutines consumes job IDs from a buffered channel.
- A database poller every second re-enqueues queued jobs, providing restart recovery for queued
  work and safety if an in-memory notification is lost.
- A partial unique index on `simulation_jobs(timeline_id) WHERE status IN ('queued','running')`
  allows at most one active job per timeline at the database level.
- `ClaimJob` uses `SELECT ... FOR UPDATE` so an enqueued job ID is claimed by at most one worker.
- On startup, jobs left `running` by a previous process are marked `interrupted` with an error
  message; their last committed tick remains intact. Queued jobs are picked up again.
- Progress is published through an in-process broker to SSE subscribers, with database polling in
  the SSE handler as a fallback.

### Authentication and session model
- Passwords are hashed with bcrypt (cost 12).
- Login creates a random 256-bit token returned only in an `HttpOnly`, `SameSite=Lax`,
  optionally `Secure` cookie. Only its SHA-256 hash is stored in `sessions`.
- Session lifetime defaults to 7 days and is configurable.
- All ownership checks happen server-side. Unauthorized access to another user's resources returns
  `404` to avoid leaking existence.
- Read-only sharing uses random tokens whose SHA-256 hash is stored in `universe_shares`; tokens
  are returned once at creation and never in subsequent API responses or exports. Shared routes
  are strictly read-only and validated against the token's universe.

### Export / import
Exports are versioned JSON documents (`format: "chronos.universe"`, `schema_version: 1`) containing
universe definition, rules, factions, relationships, all timelines with local refs, snapshots,
events, and executions. No credentials or session tokens are included.

Import validates the entire document before persisting anything in a single transaction:
format/version, field ranges, faction references, timeline graph acyclicity, unique refs,
contiguous snapshots, recomputed SHA-256 hashes, tick-0 equivalence with the initial definition,
parent/child fork history equality, event validation, execution bounds, and one-time execution
uniqueness. Any failure rolls back the import.

## Database schema

Versioned migration `backend/migrations/0001_init.sql` creates:

| Table | Purpose | Notable constraints |
|---|---|---|
| `users` | Accounts | unique lowercase email index |
| `sessions` | Server-side sessions | unique token hash, cascades on user delete |
| `universes` | Universe metadata, seed, schema version, initial config JSON (rules) | owner FK |
| `factions` | Faction entities per universe | unique `(universe_id, stable_id)`, range checks |
| `relationships` | Directed relationships | unique `(universe_id, source, target)`, score check, source ≠ target |
| `timelines` | Timeline definitions and config (rules) | one root per universe (partial unique index), parent FK restrict |
| `snapshots` | Committed states and SHA-256 hashes | unique `(timeline_id, tick)` |
| `events` | Scheduled and conditional event definitions | unique `(timeline_id, stable_id)` |
| `event_executions` | Execution history | unique `(timeline_id, event_stable_id, tick)` |
| `simulation_jobs` | Job state and progress | unique active job per timeline (partial index) |
| `universe_shares` | Read-only share token hashes | unique token hash |

Simulation rule sets are stored as structured JSONB (`universes.initial_config.rules`,
`timelines.config`) validated by the rule engine; scheduled/conditional events are normalized rows
in `events` with their condition and effects as JSONB and execution history in a separate table.

`internal/db.Migrate` acquires a PostgreSQL advisory lock, records applied migrations in
`schema_migrations`, and applies each pending SQL file in its own transaction. The server runs
migrations automatically at startup.

## API and frontend layers

- Gin routes are grouped under `/api/v1`; global middleware applies security headers, restricted
  CORS, origin validation for unsafe requests, bounded request bodies, rate limiting on auth
  endpoints, and JSON error envelopes.
- The frontend uses a typed `fetch` wrapper (`src/api/client.ts`) with cookie credentials.
- Authentication state, theme, and toast notifications are React contexts.
- The interactive timeline graph uses React Flow nodes/edges computed from parent relationships.
- Recharts renders historical trends and comparison charts.
- Destructive actions use accessible confirmation dialogs; pages implement loading, empty, and
  error states and are responsive from mobile to desktop widths.
