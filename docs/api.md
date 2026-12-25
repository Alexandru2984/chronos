# REST API Reference

Base prefix: `/api/v1` (except liveness/readiness probes `/healthz`, `/readyz`, and `/openapi.yaml`).

Full OpenAPI 3.0.3 specification: [backend/internal/api/openapi.yaml](../backend/internal/api/openapi.yaml) (also served at `GET /openapi.yaml`).

## Authentication & CSRF

- `POST /api/v1/auth/register` and `POST /api/v1/auth/login` set an `HttpOnly`, `SameSite=Lax` session cookie (`chronos_session`) and a readable `chronos_csrf` cookie, and return `{ "user": ..., "csrf_token": "..." }`.
- All protected endpoints require a valid session cookie.
- All mutating requests (`POST`, `PUT`, `PATCH`, `DELETE`) on authenticated routes require `X-CSRF-Token` matching the session's CSRF token.

## Endpoints Summary

- **Health**: `GET /healthz`, `GET /readyz`
- **Auth**: `POST /api/v1/auth/register`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/me`, `PATCH /api/v1/auth/me`
- **Universes**: `GET/POST /api/v1/universes`, `GET/PATCH/DELETE /api/v1/universes/:id`, `POST /api/v1/universes/:id/duplicate`, `GET/POST /api/v1/universes/:id/shares`, `DELETE /api/v1/universes/:id/shares/:userId`, `GET /api/v1/universes/:id/export`, `POST /api/v1/universes/import`
- **Timelines**: `GET/POST /api/v1/universes/:id/timelines`, `GET/PATCH/DELETE /api/v1/timelines/:id`, `POST /api/v1/timelines/:id/fork`, `POST /api/v1/timelines/:id/simulate`, `GET /api/v1/timelines/:id/jobs`
- **Entities, Rules & Events**: `PUT/POST /api/v1/timelines/:id/factions`, `DELETE /api/v1/timelines/:id/factions/:key`, `PUT/POST /api/v1/timelines/:id/relationships`, `DELETE /api/v1/timelines/:id/relationships/:relId`, `PUT/POST /api/v1/timelines/:id/rules`, `DELETE /api/v1/timelines/:id/rules/:key`, `GET/POST /api/v1/timelines/:id/events`
- **Snapshots & Replay**: `GET /api/v1/timelines/:id/snapshots`, `GET /api/v1/timelines/:id/snapshots/:tick`, `POST /api/v1/timelines/:id/replay`
- **Jobs & SSE**: `GET /api/v1/jobs/:id`, `POST /api/v1/jobs/:id/cancel`, `GET /api/v1/jobs/:id/stream`
- **Comparison**: `POST /api/v1/compare`

## Error Format

All errors return JSON:
```json
{
  "error": {
    "code": "validation_error",
    "message": "human-readable error detail"
  }
}
```
