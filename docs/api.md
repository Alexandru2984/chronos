# API

Base prefix: `/api/v1`

Authentication uses secure HTTP-only session cookies. The login/register responses also return a bearer token for API clients.

## Error format

```json
{
  "error": {
    "code": "bad_request",
    "message": "description"
  }
}
```

## Endpoints

### Health

- `GET /healthz` — liveness.
- `GET /readyz` — readiness (database ping).

### Auth

- `POST /api/v1/auth/register` — register user.
  - body: `{ "email": string, "display_name": string, "password": string }`
- `POST /api/v1/auth/login` — login.
  - body: `{ "email": string, "password": string }`
- `POST /api/v1/auth/logout` — logout current session.
- `GET /api/v1/auth/me` — current user.

### Universes

- `GET /api/v1/universes` — list universes visible to current user.
- `POST /api/v1/universes` — create universe (also creates root timeline and tick-0 snapshot).
  - body includes `name`, `description`, `seed`, `initial_state`, `rules`.
- `GET /api/v1/universes/:id` — get universe.
- `PATCH /api/v1/universes/:id` — update metadata/state/rules/archive (owner only).
- `DELETE /api/v1/universes/:id` — delete universe (owner only).
- `POST /api/v1/universes/:id/duplicate` — duplicate universe.
- `POST /api/v1/universes/:id/share` — share read-only with user by email.
- `GET /api/v1/universes/:id/shares` — list shares.
- `GET /api/v1/universes/:id/export` — export universe JSON.
- `POST /api/v1/universes/import` — import universe JSON.

### Timelines

- `GET /api/v1/universes/:id/timelines` — list timelines.
- `POST /api/v1/universes/:id/timelines` — create timeline (root-like or fork via parent).
- `GET /api/v1/timelines/:id` — get timeline.
- `PATCH /api/v1/timelines/:id` — rename/archive/update rules (owner only).
- `DELETE /api/v1/timelines/:id` — delete timeline (owner only, fails if it has children).
- `POST /api/v1/timelines/:id/fork` — fork timeline at tick.
  - body: `{ "name": string, "description"?: string, "fork_tick": number }`
- `POST /api/v1/timelines/:id/simulate` — create async simulation job.
  - body: `{ "ticks": number }`
- `GET /api/v1/timelines/:id/snapshots` — list snapshots (optional `from`, `to`, `limit`, `include_state`).
- `GET /api/v1/timelines/:id/snapshots/:tick` — get snapshot at tick.
- `GET /api/v1/timelines/:id/events` — list events.
- `POST /api/v1/timelines/:id/events` — create event.

### Jobs

- `GET /api/v1/jobs/:id` — job status.
- `POST /api/v1/jobs/:id/cancel` — cancel queued/running job.
- `GET /api/v1/jobs/:id/stream` — SSE progress stream (`status` and `progress` events).

### Compare

- `POST /api/v1/compare` — compare two timelines.
  - body: `{ "timeline_a": string, "timeline_b": string, "tick"?: number }`

## Notes

- All protected endpoints require authentication.
- Universe/timeline access is enforced server-side (owner or read share).
- Write operations require owner permission.
- Simulation jobs reject concurrent active jobs for the same timeline.
- See `openapi/openapi.yaml` for schema details.
