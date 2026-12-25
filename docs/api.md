# API

Base URL prefix: `/api/v1` (unless noted). All protected endpoints require an authenticated session cookie (`chronos_session` by default).

## Health

- `GET /healthz` — liveness.
- `GET /readyz` — readiness (DB ping).

## Auth

- `POST /api/v1/auth/register` body: `{ "email", "password", "displayName" }`
- `POST /api/v1/auth/login` body: `{ "email", "password" }`
- `POST /api/v1/auth/logout`
- `GET /api/v1/auth/me`

## Universes

- `GET /api/v1/universes`
- `POST /api/v1/universes` body includes name/description/seed/config/factions
- `GET /api/v1/universes/:id`
- `PATCH /api/v1/universes/:id`
- `DELETE /api/v1/universes/:id`
- `GET /api/v1/universes/:id/timelines`
- `POST /api/v1/universes/:id/timelines`
- `GET /api/v1/universes/:id/export`
- `POST /api/v1/universes/import`

## Timelines

- `GET /api/v1/timelines/:id`
- `PATCH /api/v1/timelines/:id`
- `DELETE /api/v1/timelines/:id`
- `POST /api/v1/timelines/:id/fork` body: `{ "name", "description", "forkTick" }`
- `POST /api/v1/timelines/:id/simulate` body: `{ "ticks": 10 }` (202 Accepted, returns job)
- `GET /api/v1/timelines/:id/snapshots?from=&to=`
- `GET /api/v1/timelines/:id/snapshots/:tick`
- `GET /api/v1/timelines/:id/events`
- `POST /api/v1/timelines/:id/events`
- `GET /api/v1/timelines/:id/factions`

## Jobs

- `GET /api/v1/jobs/:id`
- `POST /api/v1/jobs/:id/cancel`
- `GET /api/v1/jobs/:id/stream` (SSE, `event: job`)

## Compare

- `POST /api/v1/compare` body: `{ "leftTimelineId", "rightTimelineId", "tick" }`

## Errors

Errors return JSON:

```json
{ "error": { "message": "..." } }
```

Common statuses: 400 invalid input, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict, 500 internal error.
