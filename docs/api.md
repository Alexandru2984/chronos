# API

The complete machine-readable contract is [`api/openapi.yaml`](../api/openapi.yaml);
it is also served at `/openapi.json` with a human summary at `/api/v1/docs`.

Base path: `/api/v1`.

## Authentication and CSRF

- `POST /auth/register`, `POST /auth/login` return the user and a CSRF token,
  and set two cookies: an HTTP-only `chronos_session` cookie and a readable
  `chronos_csrf` cookie.
- Every mutating request must send `X-CSRF-Token` matching the session token.
- Session tokens are random 256-bit values; only their SHA-256 digest is stored.
- Passwords are Argon2id hashes; plaintext passwords never leave the handler.

## Errors

```json
{"error":{"code":"validation_error","message":"rules.materials_production_divisor out of range"}}
```

Common status codes: `400` malformed body, `401` unauthenticated, `403`
forbidden or missing CSRF, `404` unknown/unauthorized resource, `409` conflict
or confirmation failure, `422` domain validation, `429` login rate limit,
`500` internal.

## Endpoints

| Method | Path | Notes |
|--------|------|-------|
| GET | `/healthz`, `/readyz` | liveness/readiness (readiness pings PostgreSQL) |
| POST | `/auth/register`, `/auth/login`, `/auth/logout` | account sessions |
| GET/PATCH | `/auth/me` | current user / profile |
| GET/POST | `/universes` | list visible universes / create |
| GET/PATCH/DELETE | `/universes/:id` | read, update, delete (`?confirm=<name>`) |
| POST | `/universes/:id/archive`, `/restore`, `/duplicate` | lifecycle |
| GET | `/universes/:id/export` | versioned JSON document |
| POST | `/universes/import` | validate and transactionally import `{document}` |
| GET/POST/DELETE | `/universes/:id/shares` | read-only sharing |
| GET/POST | `/universes/:id/timelines` | list / branch from an existing timeline |
| GET/PATCH/DELETE | `/timelines/:id` | read, rename/archive, delete (`?confirm=<name>`) |
| POST | `/timelines/:id/fork` | `{fork_tick, name?, description?}` |
| POST | `/timelines/:id/simulate` | `{ticks}` → `202 {job}`; one active job per timeline |
| POST | `/timelines/:id/replay` | deterministic reconstruction without persistence |
| GET | `/timelines/:id/snapshots[/:tick]` | history metadata / verified state |
| GET/POST | `/timelines/:id/events` | event definitions |
| PATCH/DELETE | `/timelines/:id/events/:eventId` | edit/delete unexecuted events |
| GET | `/timelines/:id/jobs` | recent jobs |
| GET | `/timelines/:id/stream` | SSE progress for the timeline |
| GET | `/jobs/:id` | job status |
| POST | `/jobs/:id/cancel` | request cancellation |
| GET | `/jobs/:id/stream` | SSE progress for a job |
| POST | `/compare` | `{timeline_ids:[...], tick?}` |

## Comparison semantics

The comparison tick defaults to the smallest current tick among selected
timelines. For each faction the response contains absolute differences and,
when the baseline value is non-zero, percentage differences. Zero denominators
yield `null` — never `NaN` or `Infinity`. `divergence_tick` is the first tick in
the comparable window whose canonical state content differs.

## Event streams

SSE responses emit `event: progress` frames containing JSON
(`job_id`, `timeline_id`, `tick`, `target_tick`, `status`, optional `error`).
The stream ends after a terminal frame (`completed`, `failed`, `cancelled`),
with periodic comment heartbeats while idle.
