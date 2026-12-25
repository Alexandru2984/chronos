# Architecture

## Components

| Layer | Location | Responsibility |
| --- | --- | --- |
| Simulation core | `backend/internal/sim` | Pure deterministic state transition, rules/predicates/effects, canonical serialization, SHA-256 hashing. No I/O, no DB, no HTTP, no wall-clock time, no global randomness. |
| Persistence | `backend/internal/store` | pgx connection pool, embedded versioned SQL migrations, transactional repositories for users, sessions, universes, factions, relationships, rules, timelines, events, snapshots, jobs, shares, comparison history and import/export. |
| Comparison | `backend/internal/compare` | Pure pairwise and N-way timeline comparison: metric deltas, divergence tick, event differences, chart series. |
| Job runner | `backend/internal/jobs` | Bounded worker semaphore, per-tick transactional commits, cancellation, SSE progress hub, restart recovery. |
| HTTP API | `backend/internal/api` | Gin router, middleware (security headers, CSRF, auth, body limit, restricted CORS), validation, error mapping, embedded OpenAPI spec. |
| Entrypoint | `backend/cmd/chronos` | Configuration from environment, migrations, restart job recovery, graceful shutdown, optional static asset serving. |
| Frontend | `frontend/src` | React + TypeScript strict mode, Vite, Tailwind CSS, React Flow timeline graph, Recharts charts, typed API client. |
| Proxy | `frontend/nginx.conf` | Single published HTTP entry point (port 8080), static assets, `/api` reverse proxy and SSE pass-through. |

## Data flow

1. A user registers and receives an HttpOnly session cookie backed by a SHA-256-hashed token in PostgreSQL.
2. Creating a universe transactionally writes its blueprint (factions, relationships, rules, events) and a root timeline at tick 0 with its canonical SHA-256 snapshot.
3. `POST /api/v1/timelines/:id/simulate` inserts a job into `simulation_jobs`. The partial unique index on `(timeline_id) WHERE status IN ('queued','running')` rejects conflicting jobs. A bounded worker goroutine starts.
4. For each tick, the worker loads the committed snapshot, calls `sim.Step(state, config)` and commits the new snapshot, event execution records, event status updates, timeline tick and job progress in a single PostgreSQL transaction holding a row lock on the timeline.
5. Progress is published to the in-process SSE hub; clients subscribe to `GET /api/v1/jobs/:id/stream`.
6. Forking copies the exact committed snapshot at `fork_tick`, the parent's rules and pending/executed event configuration into a new independent timeline.
7. Comparison loads committed snapshot series and event execution histories and computes deterministic deltas.

## Isolation rules

- Every protected endpoint resolves `universe_id` and checks ownership or read-only share on the backend.
- Timeline endpoints resolve their universe before checking authorization; job and comparison endpoints do likewise.
- Child timelines never write to parent snapshots or parent event history. Blueprint edits only apply while the root timeline is still at tick 0.

## Concurrency

- At most `CHRONOS_MAX_CONCURRENT_JOBS` simulation workers run at once (default 4).
- At most one active job per timeline is permitted (database partial unique index + `SELECT ... FOR UPDATE` on the timeline row during tick commits).
- On restart, queued/running jobs are marked `failed` with `Interrupted by server restart`; every timeline remains at its last committed tick.
