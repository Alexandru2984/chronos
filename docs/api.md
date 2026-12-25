# REST & Server-Sent Events API Reference

All application endpoints use the `/api/v1` prefix, plus root liveness/readiness probes. The full machine-readable OpenAPI 3.1.0 contract lives at [`backend/openapi/openapi.yaml`](../backend/openapi/openapi.yaml) and is served live at `GET /api/v1/openapi.yaml`.

## Authentication & CSRF Model

- **Session Cookie**: `POST /api/v1/auth/register` and `POST /api/v1/auth/login` issue an `HttpOnly; SameSite=Lax` cookie named `chronos_session` containing a 256-bit random token. Only the `SHA-256` digest (`token_hash`) is persisted in PostgreSQL.
- **CSRF Header**: State-changing cookie-authenticated requests (`POST`, `PATCH`, `PUT`, `DELETE`, excluding `/auth/register` and `/auth/login`) must include `X-CSRF-Token: <csrf_token>`, matching the HMAC-SHA256 token returned by `/auth/login`, `/auth/register`, and `/auth/me` (and mirrored in the `chronos_csrf` cookie).
- **Bearer Header**: Non-browser API clients may authenticate via `Authorization: Bearer <raw_session_token>`.

## Uniform Error Envelope

All `4xx` and `5xx` responses return a consistent JSON structure:

```json
{
  "error": {
    "code": "validation_error",
    "message": "fork_tick 99 out of committed range [0, 5]"
  }
}
```

## Endpoint Summary

### Health & Metadata
| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/healthz` | Public | Process liveness check (`200 OK`) |
| `GET` | `/readyz` | Public | PostgreSQL connection readiness check (`200 OK` / `503`) |
| `GET` | `/api/v1/openapi.yaml` | Public | Embedded OpenAPI 3.1.0 YAML document |

### Authentication & Profile
| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/api/v1/auth/register` | Public | Create user account and establish session (`201`) |
| `POST` | `/api/v1/auth/login` | Public | Sign in by email or username (`200`) |
| `POST` | `/api/v1/auth/logout` | Protected | Revoke active session and clear cookies (`200`) |
| `GET` | `/api/v1/auth/me` | Protected | Fetch authenticated user profile and CSRF token (`200`) |
| `PATCH` | `/api/v1/auth/me` | Protected | Update display name and color theme (`dark` / `light`) |
| `POST` | `/api/v1/auth/password` | Protected | Change password and revoke other active sessions |

### Universes, Sharing & Import/Export
| Method | Path | Role | Description |
|---|---|---|---|
| `GET` | `/api/v1/universes` | Owner/Viewer | List owned and shared universes (`?include_archived=true`) |
| `POST` | `/api/v1/universes` | Authenticated | Create universe + root timeline + Tick #0 snapshot (`201`) |
| `GET` | `/api/v1/universes/:id` | Owner/Viewer | Retrieve universe metadata and initial configuration |
| `PATCH` | `/api/v1/universes/:id` | Owner | Update metadata, seed, archive/share flags, or initial entities |
| `DELETE` | `/api/v1/universes/:id` | Owner | Permanently delete universe and associated timelines |
| `POST` | `/api/v1/universes/:id/duplicate` | Owner/Viewer | Deep-copy universe blueprint into a new owned universe (`201`) |
| `GET` | `/api/v1/universes/:id/shares` | Owner | List read-only user sharing grants |
| `POST` | `/api/v1/universes/:id/shares` | Owner | Grant read-only access by username or email (`201`) |
| `DELETE` | `/api/v1/universes/:id/shares/:shareId` | Owner | Revoke read-only share |
| `GET` | `/api/v1/universes/:id/export` | Owner/Viewer | Download credential-free versioned JSON export archive |
| `POST` | `/api/v1/universes/import` | Authenticated | Validate and transactionally import universe archive (`201`) |

### Timelines, Branching, Snapshots, Events & Replay
| Method | Path | Role | Description |
|---|---|---|---|
| `GET` | `/api/v1/universes/:id/timelines` | Owner/Viewer | List all timelines in a universe |
| `POST` | `/api/v1/universes/:id/timelines` | Owner | Create an additional root timeline at Tick #0 (`201`) |
| `GET` | `/api/v1/timelines/:id` | Owner/Viewer | Retrieve timeline metadata, rules, and latest state hash |
| `PATCH` | `/api/v1/timelines/:id` | Owner | Rename, archive/restore, or update simulation rules |
| `DELETE` | `/api/v1/timelines/:id` | Owner | Delete leaf timeline (rejects with `409` if child timelines exist) |
| `POST` | `/api/v1/timelines/:id/fork` | Owner | Branch child timeline from historical `fork_tick` (`201`) |
| `POST` | `/api/v1/timelines/:id/simulate` | Owner | Run `1..1000` ticks (`202` async job or `200` with `"sync": true`) |
| `POST` | `/api/v1/timelines/:id/replay` | Owner/Viewer | Recompute deterministic ticks and verify SHA-256 snapshot hashes |
| `GET` | `/api/v1/timelines/:id/snapshots` | Owner/Viewer | List aggregate historical snapshot summaries |
| `GET` | `/api/v1/timelines/:id/snapshots/:tick` | Owner/Viewer | Inspect full canonical world state and SHA-256 hash at `:tick` |
| `GET` | `/api/v1/timelines/:id/events` | Owner/Viewer | List scheduled/conditional events and execution history |
| `POST` | `/api/v1/timelines/:id/events` | Owner | Register scheduled or conditional event (`201`) |
| `DELETE` | `/api/v1/timelines/:id/events/:eventId` | Owner | Delete unexecuted event |

### Simulation Jobs, SSE & Comparison
| Method | Path | Role | Description |
|---|---|---|---|
| `GET` | `/api/v1/jobs/:id` | Owner/Viewer | Inspect simulation job status and tick progress |
| `POST` | `/api/v1/jobs/:id/cancel` | Owner | Cancel queued/running job, preserving last committed tick |
| `GET` | `/api/v1/jobs/:id/stream` | Owner/Viewer | `text/event-stream` SSE stream emitting `progress`, `completed`, `cancelled`, `failed` events |
| `POST` | `/api/v1/compare` | Owner/Viewer | Compare 2..8 timelines (`timeline_ids`, optional `at_tick`) |
