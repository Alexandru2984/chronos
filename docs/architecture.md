# Architecture

## Overview

Chronos is a three-tier application: a React SPA, a Go REST/SSE API and
PostgreSQL. The API is the authoritative simulation engine; the frontend only
visualizes state and issues commands.

```
Browser ──HTTP──▶ nginx (frontend container, 127.0.0.1:${CHRONOS_PORT})
                    │  static assets + /api reverse proxy
                    ▼
                 Go API (backend container)
                    │  pgx connection pool
                    ▼
                 PostgreSQL 17 (internal network, not published)
```

## Backend packages (`backend/internal`)

| Package      | Responsibility |
|--------------|----------------|
| `sim`        | Pure deterministic simulation engine: types, rules, events, arithmetic, canonical hashing. No HTTP, DB or clock dependencies. |
| `store`      | PostgreSQL persistence: migrations, users/sessions, universes, timelines, snapshots, events, jobs, export/import. All queries are parameterized. |
| `runner`     | Bounded worker pool that executes queued simulation jobs transactionally and publishes progress. |
| `bus`        | Small in-memory pub/sub broker backing Server-Sent Events. |
| `auth`       | Argon2id password hashing and opaque session/CSRF token generation. |
| `api`        | Gin handlers, middleware (auth, CSRF, CORS, security headers, request limits), SSE, comparison and import/export. |
| `config`     | Environment-driven configuration with safe defaults. |

### Request lifecycle

1. Security headers, body size limit and restricted CORS are applied globally.
2. The auth middleware resolves the `chronos_session` cookie to a user through
   a SHA-256 token digest lookup.
3. For unsafe methods the CSRF double-submit token is verified.
4. Handlers load the resource and verify ownership or read-only share access;
   mutations require ownership.
5. Domain operations run inside transactions where they span rows.

### Concurrency model

- A fixed worker pool (default 4, hard maximum 16) claims jobs with
  `SELECT ... FOR UPDATE SKIP LOCKED`.
- A partial unique index guarantees at most one pending/running job per
  timeline.
- Every tick commits in its own transaction, so cancellation, failure and
  process restarts always preserve the last committed tick.
- In-memory structures (worker queue ownership, SSE broker, login rate
  limiter) are process-local; PostgreSQL remains the source of truth.

### Persistence

Migrations are versioned SQL files in `migrations/` and applied exactly once in
filename order inside `schema_migrations`. Snapshots are immutable; history is
reconstructed from them plus event execution records.

## Frontend structure (`web/src`)

| Path | Responsibility |
|------|----------------|
| `api/client.ts` | Typed API client, CSRF handling, SSE helper. |
| `api/types.ts` | Shared DTO types and default configuration builders. |
| `context/` | Authentication and theme providers. |
| `components/` | Layout, protected routes, UI primitives, faction/condition/effect editors. |
| `pages/` | Login/register, dashboard, creation wizard, universe detail and tab views. |
| `pages/tabs/` | Overview, factions, rules, events, timelines, compare, settings. |

The UI communicates only with `/api/v1`; there are no mock responses or fake
statistics. Loading, empty, error and confirmation states are explicit.

## Deployment topology

Two isolated Compose networks: `edge` (frontend ↔ backend) and `internal`
(database ↔ backend). Only the frontend publishes a host port, bound to
`127.0.0.1`. Both application containers run as non-root users.
