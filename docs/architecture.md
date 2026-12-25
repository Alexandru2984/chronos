# Architecture

## Overview

```
Browser (React SPA, nginx)
   │  /            static assets
   │  /api/v1/*    reverse-proxied (SSE unbuffered)
   ▼
Backend (Go/Gin, port 8080 internal)
   ├── auth (bcrypt + opaque session cookies, tokens hashed at rest)
   ├── REST handlers (authorization on every protected route)
   ├── simulation worker pool (bounded, claims jobs with SKIP LOCKED)
   └── simulation engine (pure package, no I/O)
   │
   ▼
PostgreSQL 17 (system of record)
```

## Backend packages

- `backend/main.go` — embedded migrations + OpenAPI, wiring, worker startup,
  job recovery on boot.
- `backend/internal/sim` — pure deterministic engine (`types.go`, `engine.go`).
  No HTTP or database knowledge; fully unit-testable.
- `backend/internal/store` — pgx persistence (`store.go`) and the job worker +
  SSE hub (`worker.go`).
- `backend/internal/api` — Gin handlers (`api.go`, `timelines.go`,
  `transfer.go` for import/export/duplicate).

## Data model

Migrations live in `backend/migrations/` (versioned, tracked in
`schema_migrations`, applied transactionally at startup).

| Table | Purpose |
|---|---|
| `users` | accounts (email unique, bcrypt hash) |
| `sessions` | opaque session tokens stored as SHA-256 hashes, with expiry |
| `universes` | owner, name, description, seed, schema version, archive flag |
| `factions` | universe-level initial-state definitions + production/consumption modifiers |
| `relationships` | diplomatic score −100…100 between factions (status derived) |
| `timelines` | parent/fork tick, current tick, status, rules JSONB |
| `events` | per-timeline event definitions (JSONB trigger/effects) |
| `event_executions` | one-time execution records, `UNIQUE(event_id, timeline_id)` |
| `snapshots` | canonical state JSON + SHA-256 hash per `(timeline_id, tick)` |
| `jobs` | async simulation jobs (status, progress, cancel flag, error) |
| `shares` | read-only sharing grants |

Key invariants:

- A snapshot is authoritative for its tick: advancing a timeline always
  starts from the latest committed snapshot, never from mutable definitions.
  Faction/relationship definition edits only refresh the root timeline's
  tick-0 snapshot while it is still at tick 0 (and future timelines).
- Forking copies the exact snapshot at the fork tick, the parent's rules, and
  event *definitions* (not execution history) into the child. Parent, siblings
  and history are never mutated by child simulation (separate rows).
- Each tick commits in one transaction: snapshot insert, timeline tick update,
  execution records (idempotent `ON CONFLICT DO NOTHING`), job progress.
- Jobs are claimed atomically (`FOR UPDATE SKIP LOCKED`); a timeline may have
  at most one queued/running job (enforced at creation → HTTP 409). On
  restart, `running` jobs are reset to `queued` and resume from the last
  committed snapshot; one-time events cannot refire because executions are
  reloaded and uniqueness is enforced in the database.

## Authorization model

Every protected handler resolves the universe → caller role (`owner` or
`reader` via `shares`) on the server. Readers may GET but not mutate or
simulate. Unknown universes/timelines/jobs return 404 (no existence leak).

## Frontend

Single-page React app (`frontend/src/App.tsx`) with state-based views:
authentication, dashboard + creation wizard, universe workspace tabs
(overview, timelines/simulation with React Flow graph and SSE progress,
factions/relationships, rules & events, snapshot inspector with replay,
comparison with Recharts, sharing/import/export), and user settings.
Dark/light themes, loading/empty/error states, and confirmation dialogs for
destructive actions are included. The authoritative simulation runs only in
the backend.
