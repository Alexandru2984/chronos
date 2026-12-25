# REST API

Base path `/api/v1`. The complete request and response schemas are in
[`openapi.yaml`](../backend/openapi/openapi.yaml), also served at
`GET /api/v1/openapi.yaml`. A test fails if the router and the document list
different operations.

## Conventions

- JSON in and out. Requests with a body must send
  `Content-Type: application/json`. Unknown fields are rejected.
- Body limit 2 MiB (imports 32 MiB).
- Errors:

  ```json
  { "error": { "code": "validation_failed", "message": "validation failed",
               "details": [ { "field": "factions[0].population", "message": "must be between 0 and 1000000000000000" } ] } }
  ```

- Status codes: `200`, `201`, `202` (job accepted), `204`; `400` malformed,
  `401`, `403` (read-only access, CSRF, origin), `404` (missing **or not yours**),
  `405`, `409` conflict, `413`, `415`, `422` invalid values, `429` limit,
  `500`, `503`.

## Authentication

Register or log in to receive an `HttpOnly` cookie `chronos_session` and a
`csrfToken` in the body (also returned by `GET /auth/me`). Send the token as
`X-CSRF-Token` on every `POST`, `PATCH` and `DELETE`.

## Endpoints

| Method and path | Purpose |
| --- | --- |
| `GET /healthz`, `GET /readyz` | Liveness and readiness (not under `/api/v1`) |
| `POST /auth/register`, `/auth/login`, `/auth/logout` | Accounts and sessions |
| `GET, PATCH /auth/me`, `POST /auth/password` | Profile and password |
| `GET, POST /universes` | List (`?archived=true`) and create |
| `GET, PATCH, DELETE /universes/{id}` | Read, edit (optional `revision` check), delete |
| `POST /universes/{id}/duplicate`, `/archive`, `/restore` | |
| `GET, POST /universes/{id}/shares`, `DELETE .../shares/{userId}` | Read-only sharing |
| `GET, POST /universes/{id}/timelines` | Timeline list and new root |
| `GET /universes/{id}/export`, `POST /universes/import` | Transfer |
| `GET, PATCH, DELETE /timelines/{id}` | Read, rename, archive, change laws, delete |
| `POST /timelines/{id}/fork` | Branch at a tick |
| `POST /timelines/{id}/simulate` | Queue a job (`{"ticks": n}`) |
| `GET /timelines/{id}/jobs` | Jobs of a timeline |
| `GET /timelines/{id}/snapshots` | History (`from`, `to`, `limit`, `factions=true`) |
| `GET /timelines/{id}/snapshots/{tick}` | Full state, hash and events of a tick |
| `GET, POST /timelines/{id}/events`, `DELETE .../events/{eventId}` | Events |
| `POST /timelines/{id}/replay` | Verify history by re-simulation |
| `GET /jobs/{id}`, `POST /jobs/{id}/cancel`, `GET /jobs/{id}/stream` | Jobs and SSE progress |
| `POST /compare` | Compare 2-6 timelines of one universe |

## Example

```bash
base=http://127.0.0.1:8080/api/v1
jar=$(mktemp)
csrf=$(curl -s -c "$jar" -H 'Content-Type: application/json' \
  -d '{"email":"demo@example.test","password":"synthetic-password","displayName":"Demo"}' \
  "$base/auth/register" | jq -r .csrfToken)

curl -s -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
  -d '{"name":"Terra","seed":1,"definition":{"factions":[{"key":"alpha","name":"Alpha","population":100,"food":100,"energy":100,"materials":100,"technology":10,"stability":500}]}}' \
  "$base/universes"
```

## Job progress

`GET /jobs/{id}/stream` is a `text/event-stream` with `progress` events carrying
the job and a final `done` event. At most 10 open streams per user.

## Limits

| Limit | Default |
| --- | --- |
| Ticks per job | 1000 (`CHRONOS_MAX_JOB_TICKS`) |
| Ticks per timeline | 10000 (`CHRONOS_MAX_TIMELINE_TICK`) |
| Active jobs per user | 10 |
| Universes per user | 200 |
| Timelines per universe | 100 |
| History in one export or import | 20000 ticks |
