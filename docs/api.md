# API

Base prefix: `/api/v1` (except `/healthz` and `/readyz`).
Full OpenAPI 3.1 schemas: [openapi.yaml](openapi.yaml), also served at `GET /api/v1/openapi.yaml`.

## Conventions

### Authentication

Protected endpoints require the `chronos_session` cookie set by register/login. The cookie is
`HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` when `CHRONOS_COOKIE_SECURE=true`. Requests
without a valid session receive `401 Unauthorized`.

Read-only shared endpoints under `/api/v1/shared/:token` require no cookie.

### CSRF / Origin validation

Unsafe methods (`POST`, `PATCH`, `DELETE`) whose `Origin` header is present must match the request
host (or a configured `CHRONOS_CORS_ORIGINS` entry); otherwise the server returns `403` with code
`csrf_rejected`. Non-browser clients without an `Origin` header are allowed. Combined with
`SameSite=Lax` cookies, this blocks cross-site browser mutations.

### Error envelope

All errors use:

```json
{
  "error": {
    "code": "validation_error",
    "message": "validation failed",
    "details": [{ "field": "factions[0].stability", "message": "must be between 0 and 1000" }]
  }
}
```

`details` is present for field validation failures. Common status codes: `400` validation/invalid
request, `401` unauthenticated, `403` origin rejected, `404` not found or not owned (existence is
not leaked), `409` state conflict (archived, active job, locked initial state, duplicate),
`413` body too large, `422` replay failure, `429` auth rate limit, `500` internal error.

### Request limits and strict JSON

Request bodies are decoded with `DisallowUnknownFields` and must contain a single JSON object.
Default limit is 2 MiB; universe import allows 10 MiB. Oversized `Content-Length` requests return
`413`. Auth endpoints are rate-limited per client IP (30 requests/minute).

### IDs and stable identifiers

Resource IDs are UUIDs in URL paths. Factions and events additionally have stable string IDs
(`^[a-z0-9][a-z0-9_-]{0,63}$`). Event endpoints address events by their stable ID within the
timeline path.

## Endpoint summary

### Health

| Method | Path | Auth | Notes |
|---|---|---|---|
| GET | `/healthz` | none | liveness, always `200 {"status":"ok"}` |
| GET | `/readyz` | none | pings DB; `200` ready or `503` not ready |

### Authentication

| Method | Path | Notes |
|---|---|---|
| POST | `/api/v1/auth/register` | `{email,password,display_name}` → `201 {user}` + session cookie |
| POST | `/api/v1/auth/login` | `{email,password}` → `200 {user}` + session cookie |
| POST | `/api/v1/auth/logout` | revokes current session, clears cookie → `204` |
| GET | `/api/v1/auth/me` | current user |
| PATCH | `/api/v1/auth/me` | `{display_name}` |
| POST | `/api/v1/auth/me/password` | `{current_password,new_password}`; revokes other sessions |

### Universes

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/universes?include_archived=true` | owned universes |
| POST | `/api/v1/universes` | create universe + root timeline + tick-0 snapshot. Accepts `name`, `description`, `seed`, `schema_version`, `rules`, `factions`, `relationships`, `events`. Requires at least one faction. |
| GET | `/api/v1/universes/:id` | `{universe, factions, relationships, timelines}` |
| PATCH | `/api/v1/universes/:id` | optional `name`, `description`, `seed`, `archived`, `rules`. Seed/rules changes require the initial state to be unlocked. |
| DELETE | `/api/v1/universes/:id` | cascade delete → `204` |
| POST | `/api/v1/universes/:id/duplicate` | deep copy including timelines, snapshots, events, executions; optional `{name}` → `201` |
| GET | `/api/v1/universes/:id/export` | complete export document with `Content-Disposition` |
| POST | `/api/v1/universes/import` | validated transactional import → `201` universe |

Initial state is editable only while exactly one timeline exists and its root `current_tick == 0`
and the universe is not archived. Attempts after simulation start return `409`. Archived universes
reject structural mutations and simulations until restored.

### Factions and relationships

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/universes/:id/factions` | list |
| POST | `/api/v1/universes/:id/factions` | add while initial state editable |
| PATCH | `/api/v1/factions/:id` | update while initial state editable; stable ID immutable |
| DELETE | `/api/v1/factions/:id` | remove (cascades its relationships) while editable |
| GET | `/api/v1/universes/:id/relationships` | list |
| POST | `/api/v1/universes/:id/relationships` | `{source,target,score}` |
| PATCH | `/api/v1/relationships/:id` | `{score}` |
| DELETE | `/api/v1/relationships/:id` | remove |

Status (`cooperation`/`hostility`/`neutral`) is always derived from score sign.

### Timelines

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/universes/:id/timelines` | list timelines |
| POST | `/api/v1/universes/:id/timelines` | create branch; `parent_timeline_id` defaults to root and `fork_tick` defaults to parent's current tick |
| GET | `/api/v1/timelines/:id` | timeline with config (rules) and status |
| PATCH | `/api/v1/timelines/:id` | name/description/archived/config. Config changes only while `current_tick == base_tick`, no active job, active timeline, non-archived universe. |
| DELETE | `/api/v1/timelines/:id` | only non-root leaf timelines without an active job; root and parents with children return `409` |
| POST | `/api/v1/timelines/:id/fork` | `{name, description?, fork_tick?}`; fork tick must be `0..current_tick` and have a committed snapshot |
| POST | `/api/v1/timelines/:id/simulate` | `{ticks, sync?}`; async returns `202 {job}` with `Location`, `sync:true` runs inline and returns `200 {job}`. `ticks` bounded by `CHRONOS_MAX_JOB_TICKS` (default 1000). One active job per timeline (`409` otherwise). |
| POST | `/api/v1/timelines/:id/replay` | optional `{to_tick}`; replays from base tick and returns matches/mismatches/final hash |

Forking copies snapshots 0..fork tick, events created at or before the fork tick, and executions up
to the fork tick into new child rows. Parent/sibling data is never mutated.

### Snapshots and events

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/timelines/:id/snapshots?from=&to=&limit=&include_state=` | range max 5000 ticks, `limit` max 5000; default `from=0`, `to=current_tick`, no state |
| GET | `/api/v1/timelines/:id/snapshots/:tick` | full state, hash, timestamp |
| GET | `/api/v1/timelines/:id/events` | events with derived `status` (`pending`/`executed`/`missed`/`disabled`), `execution_ticks`, `execution_count` |
| POST | `/api/v1/timelines/:id/events` | create scheduled/conditional event; blocked while active job or archived |
| PATCH | `/api/v1/timelines/:id/events/:stableId` | name/description/enabled; enabled change blocked after execution (`409`) |
| DELETE | `/api/v1/timelines/:id/events/:stableId` | only events with no execution records (`409` otherwise) |

Event creation validates trigger configuration, target faction existence, condition faction
references, stable ID, numeric ranges, chance (0–10000 basis points) and relationship deltas.
Scheduled events require `scheduled_tick > current_tick`. New events record
`created_at_tick = current_tick` and are effective for later ticks.

### Jobs and SSE

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/jobs/:id` | status, progress, timestamps, error message |
| POST | `/api/v1/jobs/:id/cancel` | queued → cancelled immediately; running → `cancel_requested` and worker stops after last committed tick |
| GET | `/api/v1/jobs/:id/stream` | `text/event-stream`; named `progress` events carry Job JSON, terminal `done` event closes stream; heartbeats every 15s; DB poll fallback every 1s |

Job statuses: `queued`, `running`, `completed`, `cancelled`, `failed`, `interrupted`. On server
startup, `running` jobs are marked `interrupted` with their last committed tick preserved; `queued`
jobs are resumed by the worker poller.

### Comparison

`POST /api/v1/compare` with `{timeline_ids: [2..8 unique UUIDs], tick?}` (owner of every timeline's
universe). Response includes:

- `compare_tick` (explicit tick or minimum current tick; capped at 5000 history ticks),
- `timelines[]`: metadata, `at_compare_tick` metrics and executed event count, `current` metrics,
  faction states at compare tick,
- `comparisons[]` (baseline = first timeline): metric deltas (`baseline`, `other`,
  `absolute_difference`, `percentage_difference` or `null` when baseline is 0) for compare tick and
  current state, `divergence_tick`, executions only in baseline/other, entity side-by-side diffs,
- `divergence_points[]`, `series[]` (ticks 0..compare_tick per-timeline aggregate metrics).

### Sharing

| Method | Path | Notes |
|---|---|---|
| GET | `/api/v1/universes/:id/share` | list active share links (no tokens) |
| POST | `/api/v1/universes/:id/share` | `{label?}` → `201 {share, token, path}`; token returned once |
| DELETE | `/api/v1/universes/:id/share/:shareId` | revoke |
| GET | `/api/v1/shared/:token` | universe detail read-only |
| GET | `/api/v1/shared/:token/timelines/:timelineId` | timeline |
| GET | `/api/v1/shared/:token/timelines/:timelineId/snapshots` | snapshots (same query params) |
| GET | `/api/v1/shared/:token/timelines/:timelineId/snapshots/:tick` | snapshot |
| GET | `/api/v1/shared/:token/timelines/:timelineId/events` | events |
| POST | `/api/v1/shared/:token/compare` | compare timelines belonging to the shared universe |

Revoked or unknown share tokens return `404`.

### Export format

```json
{
  "format": "chronos.universe",
  "schema_version": 1,
  "exported_at": "2026-01-01T00:00:00Z",
  "universe": {
    "name": "...", "description": "...", "seed": 42, "schema_version": 1,
    "rules": { "...": 0 },
    "factions": [ /* FactionInput */ ],
    "relationships": [ /* RelationshipInput */ ]
  },
  "timelines": [
    {
      "ref": "root", "parent_ref": null, "fork_tick": 0, "base_tick": 0,
      "name": "Root Timeline", "description": "", "current_tick": 2,
      "config": { /* Rules */ }, "status": "active",
      "events": [ /* events */ ],
      "executions": [{ "event_stable_id": "...", "tick": 2, "executed_at": "..." }],
      "snapshots": [{ "tick": 0, "state": { /* canonical State */ }, "state_hash": "..." }]
    }
  ]
}
```

Import rejects malformed documents, unsupported format/version, unknown or cyclic timeline refs,
missing/non-contiguous snapshots, hash mismatches, tick-0 states that differ from the universe
definition, fork history that differs from parent history, invalid rule/faction/event values,
unknown faction references in events/conditions, duplicate execution records, and one-time events
executed more than once.
