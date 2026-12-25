# Chronos REST & SSE API Reference

All versioned endpoints are served under `/api/v1`. Machine-readable OpenAPI 3.1 documentation is maintained in `backend/openapi/openapi.yaml` and served live at `GET /api/v1/openapi.yaml`.

## Conventions

- **Authentication**: HttpOnly session cookie (`chronos_session`) or `Authorization: Bearer <token>`.
- **CSRF Protection**: Cookie-authenticated mutating requests (`POST`, `PUT`, `PATCH`, `DELETE`) must supply the `X-CSRF-Token` header matching the active session's server-stored CSRF hash.
- **Error Responses**: All errors return consistent JSON:
  ```json
  {
    "error": {
      "code": "validation_error",
      "message": "Human-readable error description"
    }
  }
  ```

## Endpoint Overview

### System
- `GET /healthz` — Process liveness probe.
- `GET /readyz` — Readiness probe verifying PostgreSQL connectivity.
- `GET /api/v1/openapi.yaml` — OpenAPI 3.1 specification.

### Authentication & Profile
- `POST /api/v1/auth/register` — Register user, hash password (Argon2id), issue session & CSRF cookies.
- `POST /api/v1/auth/login` — Authenticate by email or username and password.
- `POST /api/v1/auth/logout` — Delete session and clear cookies.
- `GET /api/v1/auth/me` — Return current user, CSRF token, and execution limits.
- `PATCH /api/v1/auth/me` — Update display name.
- `POST /api/v1/auth/password` — Verify current password, update hash, revoke other sessions.

### Universes, Entities, Sharing & Import/Export
- `GET /api/v1/universes?include_archived=false` — List owned and shared universes.
- `POST /api/v1/universes` — Create universe with initial factions, relationships, rules, root timeline, and tick-0 snapshot.
- `GET /api/v1/universes/:id` — Fetch full universe details.
- `PATCH /api/v1/universes/:id` — Update metadata, seed, initial config, or archive state.
- `DELETE /api/v1/universes/:id` — Permanently delete universe.
- `POST /api/v1/universes/:id/duplicate` — Transactionally duplicate universe.
- `PUT /api/v1/universes/:id/entities` — Replace initial factions and diplomatic relationships.
- `GET /api/v1/universes/:id/export` — Export credential-free versioned JSON document.
- `POST /api/v1/universes/import` — Validate and transactionally import versioned JSON document.
- `GET /api/v1/universes/:id/shares` — List active read-only shares.
- `POST /api/v1/universes/:id/shares` — Grant read-only user access or generate a capability share link.
- `DELETE /api/v1/universes/:id/shares/:shareId` — Revoke share.
- `GET /api/v1/shared/:token` — Public read-only access via capability token.
- `GET /api/v1/shared/:token/timelines/:id/snapshots` — Read-only snapshot list via capability token.
- `GET /api/v1/shared/:token/timelines/:id/snapshots/:tick` — Read-only snapshot detail via capability token.

### Timelines, Snapshots, Rules & Events
- `GET /api/v1/universes/:id/timelines` — List all timelines in universe.
- `POST /api/v1/universes/:id/timelines` — Create branched timeline in universe.
- `GET /api/v1/timelines/:id` — Retrieve timeline details.
- `PATCH /api/v1/timelines/:id` — Rename, archive/restore, or update timeline `RuleConfig`.
- `DELETE /api/v1/timelines/:id` — Delete non-root leaf timeline.
- `POST /api/v1/timelines/:id/fork` — Fork child timeline from historical `fork_tick`.
- `POST /api/v1/timelines/:id/simulate` — Advance 1 tick synchronously (`async: false`) or enqueue async multi-tick job (`1..MAX_JOB_TICKS`). Returns `409 Conflict` if an active job exists for that timeline.
- `POST /api/v1/timelines/:id/replay` — Replay ticks from `fork_tick` to `current_tick` (or `to_tick`) and verify every canonical SHA-256 snapshot hash.
- `GET /api/v1/timelines/:id/snapshots` — List committed snapshot metadata and summaries.
- `GET /api/v1/timelines/:id/snapshots/:tick` — Retrieve full canonical snapshot state.
- `GET /api/v1/timelines/:id/rules` / `POST /api/v1/timelines/:id/rules` / `DELETE /api/v1/timelines/:id/rules/:ruleId` — Manage validated declarative conditional rules.
- `GET /api/v1/timelines/:id/events` / `POST /api/v1/timelines/:id/events` / `DELETE /api/v1/timelines/:id/events/:eventId` — Manage scheduled/conditional events and view immutable execution history.
- `GET /api/v1/timelines/:id/jobs` — List recent simulation jobs for timeline.

### Jobs & Real-Time SSE
- `GET /api/v1/jobs/:id` — Inspect simulation job state.
- `POST /api/v1/jobs/:id/cancel` — Request graceful cancellation preserving the last committed tick.
- `GET /api/v1/jobs/:id/stream` — Server-Sent Events (`text/event-stream`) emitting `status`, `progress`, `completed`, `cancelled`, and `failed` events plus 15s keep-alive comments.

### Comparison
- `POST /api/v1/compare` — Compare 2–6 timelines (`{ "timeline_ids": [...], "tick": optional }`) returning divergence ticks, absolute and safe percentage diffs (`null` when denominator is 0), time-series points, per-faction diffs, and executed events.
