# REST API

Base prefix: `/api/v1`. Full schemas and request/response definitions are in [OpenAPI 3.1](backend/internal/api/openapi.yaml), served live at `GET /api/v1/openapi.yaml`.

## Conventions

- All responses are JSON except `/api/v1/openapi.yaml` (`application/yaml`) and `/api/v1/jobs/:id/stream` (`text/event-stream`).
- Errors use `{"error": {"code": "...", "message": "..."}}` with appropriate status codes: `400` invalid input/JSON, `401` unauthenticated, `403` forbidden/CSRF, `404` not found, `409` conflict/active job, `413` payload too large, `429` login rate limit, `500` internal error.
- Unknown JSON fields and trailing data are rejected.
- Authentication uses the HttpOnly `chronos_session` cookie (SHA-256-hashed token stored in `sessions`).
- State-changing requests (`POST`, `PATCH`, `PUT`, `DELETE`) must include `X-Chronos-Request: chronos` and an Origin/Referer matching the host or an explicitly allowed CORS origin.

## Endpoints

| Method | Path | Access | Description |
| --- | --- | --- | --- |
| GET | `/healthz` | public | Liveness |
| GET | `/readyz` | public | Readiness (database ping) |
| GET | `/api/v1/openapi.yaml` | public | OpenAPI spec |
| POST | `/api/v1/auth/register` | public | Register account and start session |
| POST | `/api/v1/auth/login` | public | Log in and start session |
| POST | `/api/v1/auth/logout` | auth | Revoke session |
| GET | `/api/v1/auth/me` | auth | Current profile |
| PATCH | `/api/v1/auth/me` | auth | Update display name and/or password |
| GET | `/api/v1/universes` | auth | List owned and shared universes (`?archived=true`) |
| POST | `/api/v1/universes` | auth | Create universe with root timeline |
| GET | `/api/v1/universes/:id` | owner/read | Full universe, timelines and (for owner) shares |
| PATCH | `/api/v1/universes/:id` | owner | Update name, description, seed |
| PUT | `/api/v1/universes/:id` | owner | Replace blueprint (root timeline must be at tick 0) |
| DELETE | `/api/v1/universes/:id?confirm=<name>` | owner | Delete universe with confirmation |
| POST | `/api/v1/universes/:id/duplicate` | owner | Duplicate blueprint |
| POST | `/api/v1/universes/:id/archive` | owner | Archive or restore |
| GET | `/api/v1/universes/:id/export` | owner/read | Versioned JSON export |
| POST | `/api/v1/universes/import` | auth | Transactional import |
| GET/POST | `/api/v1/universes/:id/shares` | owner | List / grant read-only share |
| DELETE | `/api/v1/universes/:id/shares/:userId` | owner | Revoke share |
| GET/POST | `/api/v1/universes/:id/timelines` | read / owner | List timelines / create additional root timeline |
| GET/PATCH/DELETE | `/api/v1/timelines/:id` | read / owner | Inspect, rename/archive, delete leaf |
| PUT | `/api/v1/timelines/:id/rules` | owner | Update timeline rules |
| POST | `/api/v1/timelines/:id/fork` | owner | Fork from committed `fork_tick` |
| POST | `/api/v1/timelines/:id/simulate` | owner | Start async job to `target_tick` (omit for +1 tick) |
| GET | `/api/v1/timelines/:id/snapshots` | read | List snapshots (`limit`, `offset`) |
| GET | `/api/v1/timelines/:id/snapshots/:tick` | read | Exact committed state and hash |
| GET/POST | `/api/v1/timelines/:id/events` | read / owner | List / create events |
| PATCH/DELETE | `/api/v1/timelines/:id/events/:eventId` | owner | Modify / delete pending event |
| GET | `/api/v1/timelines/:id/executions` | read | Event execution history |
| GET | `/api/v1/jobs/:id` | read | Job status and progress |
| POST | `/api/v1/jobs/:id/cancel` | owner | Cancel job, preserving last committed tick |
| GET | `/api/v1/jobs/:id/stream` | read | SSE `progress` / `done` frames |
| POST | `/api/v1/compare` | auth (per-timeline read) | Compare 2–8 timelines |

## Example: create a universe and simulate two ticks

```bash
curl -c cookies.txt -H 'X-Chronos-Request: chronos' -H 'Content-Type: application/json' \
  -d '{"email":"a@example.com","display_name":"Alice","password":"password123"}' \
  http://127.0.0.1:8080/api/v1/auth/register

curl -b cookies.txt -H 'X-Chronos-Request: chronos' -H 'Content-Type: application/json' \
  -d '{
    "name":"Reference",
    "seed":42,
    "factions":[{"id":"sol","name":"Sol","population":100,"food":100,"energy":100,
      "materials":100,"technology":10,"stability":500,
      "production_modifiers":{"food":0,"energy":0,"materials":0},
      "consumption_modifiers":{"food":0,"energy":0,"materials":0}}],
    "relationships":[],
    "rules":{
      "food_production_per_population":2,
      "food_consumption_per_population":1,
      "energy_production_per_population":1,
      "energy_consumption_per_population":1,
      "materials_production_per_ten_population":1,
      "population_growth_basis_points":100,
      "shortage_population_decline_basis_points":200,
      "shortage_stability_penalty":20,
      "normal_stability_recovery":5
    }
  }' \
  http://127.0.0.1:8080/api/v1/universes

# Use the root timeline id from the response:
curl -b cookies.txt -H 'X-Chronos-Request: chronos' -H 'Content-Type: application/json' \
  -d '{"target_tick":2}' \
  http://127.0.0.1:8080/api/v1/timelines/<timeline-id>/simulate

curl -b cookies.txt http://127.0.0.1:8080/api/v1/timelines/<timeline-id>/snapshots/2
```

The frontend populates `rules` with the documented defaults; API clients should supply an explicit `rules` object (omitted numeric fields default to zero).
