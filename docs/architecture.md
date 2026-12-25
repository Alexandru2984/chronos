# Architecture

```
browser ──HTTP──▶ frontend container (nginx)          127.0.0.1:CHRONOS_PORT
                   ├─ static single-page app
                   └─ /api, /healthz, /readyz ──▶ backend (Go, :8080) ──▶ PostgreSQL 17
```

One origin serves the application and the API. PostgreSQL is reachable only on
an internal Compose network. There are no other services.

## Backend (`backend/`)

| Package | Responsibility |
| --- | --- |
| `cmd/chronos` | `serve` (default), `migrate`, `healthcheck` |
| `internal/sim` | Pure deterministic engine, validation, canonical form |
| `internal/service` | Use cases: auth, universes, timelines, history, jobs, comparison, transfer. Owns authorization and SQL |
| `internal/api` | Gin transport: routing, sessions, CSRF, limits, SSE, error mapping |
| `internal/db` | Connection pool and embedded, versioned SQL migrations |
| `internal/config` | Environment configuration with startup validation |
| `openapi` | OpenAPI 3.1 document, served and checked against the routes |

Dependencies point one way: `api → service → sim`, with `sim` knowing nothing
about HTTP or SQL.

## Data model

- **Universe**: metadata plus the *initial definition* (factions,
  relationships, parameters, rules, events). It is a template.
- **Timeline**: its own seed, parameters, rules, events, faction names, current
  tick and a link to its parent with the fork tick.
- **Snapshot**: canonical state and hash per timeline and tick.
- **Event execution**: what ran, at which tick, and every value it changed.
- **Job**: a request to advance a timeline, with progress.
- **User, session, share**.

The schema is in
[`0001_init.sql`](../backend/internal/db/migrations/0001_init.sql). Database
constraints back the application rules: a parent must be in the same universe,
lineage cannot be updated, snapshots cannot be updated, an event runs at most
once per tick, and a timeline has at most one active job.

Migrations are embedded in the binary and applied at startup inside a
transaction under an advisory lock.

## Key decisions

**Branches copy history.** Forking copies snapshots and executions up to the
fork tick into the child. Every query then reads one timeline, isolation is
trivial and a child never depends on its parent's rows. The cost is storage
proportional to history length per branch.

**A universe edit does not rewrite history.** Root timelines that are still
untouched (tick 0, no branches, no changes of their own, no active job) follow
the edited definition. All others keep theirs. A new root timeline can be
created from the current definition at any time.

**Laws freeze once a timeline advances.** Parameters, rules and seed can be
changed only while a timeline is at its fork tick. Changing them later is done
by branching. Events may be added or cancelled for future ticks, and carry an
activation window so that replay stays exact.

**Branching from the past uses the past's laws.** A fork at tick `t` takes its
configuration from the nearest ancestor (or the timeline itself) that had forked
at or before `t`, so later decisions do not leak backwards.

**Jobs live in PostgreSQL.** Workers claim queued jobs with
`FOR UPDATE SKIP LOCKED`. Each tick is one transaction that locks the timeline,
then the job, computes the step and writes snapshot, executions, tick and
progress together. Cancellation is observed between ticks. On startup, jobs left
`running` are re-queued and continue after the last committed tick; a job
interrupted more than 5 times fails. A tick that cannot be committed is retried
3 times.

**Progress is streamed with SSE.** The stream is woken after each commit and
also polls, so it is correct even if a notification is missed. Streams end after
15 minutes and the browser reconnects.

**Imports are re-simulated.** An import is accepted only if the engine
reproduces every snapshot and execution from the document's initial states and
laws, and it stores what the engine computed.

## Frontend (`frontend/`)

React 19 and TypeScript (strict), built by Vite, styled with Tailwind CSS 4.
React Flow draws the timeline tree; Recharts draws history and comparisons, each
chart with a data table alternative. There is no global state library: pages
load what they show through a small `useLoad` hook. Pages are code-split.
