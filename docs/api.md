# API reference

Base path `/api/v1`. The authoritative machine-readable spec is served at
`GET /openapi.yaml`. All errors use
`{"error":{"code":string,"message":string}}` with appropriate HTTP statuses
(400 validation, 401 unauthenticated, 403 forbidden/CSRF, 404 not found,
409 conflict, 503 not ready). Request bodies are capped at 10 MiB.

Authentication is a session cookie (`chronos_session`, HttpOnly, SameSite=Lax,
SHA-256-hashed at rest, 7-day expiry) issued by register/login.

## Health

| Endpoint | Description |
|---|---|
| `GET /healthz` | liveness |
| `GET /readyz` | readiness (database ping) |

## Auth

| Endpoint | Description |
|---|---|
| `POST /auth/register` `{email,password,display_name}` | create account + session (201) |
| `POST /auth/login` `{email,password}` | session (200/401) |
| `POST /auth/logout` | invalidate session |
| `GET /auth/me` | current user |
| `PATCH /auth/me` `{display_name,new_password?}` | update profile |

## Universes

| Endpoint | Description |
|---|---|
| `GET /universes` | owned + read-shared universes |
| `POST /universes` | create with `factions[]` (each needs `client_ref`), `relationships[]` (`source_ref`/`target_ref`, score −100…100), optional `rules`, `seed`. Creates root timeline + tick-0 snapshot atomically (201) |
| `GET /universes/:id` | universe (404 hides others' universes) |
| `PATCH /universes/:id` | owner: name/description/seed/`archived` (archive/restore) |
| `DELETE /universes/:id?confirm=true` | owner: confirmed delete |
| `POST /universes/:id/duplicate` `{name?}` | owner: deep copy (201) |
| `GET/POST /universes/:id/factions`, `PATCH/DELETE .../factions/:fid` | faction definitions |
| `GET/POST /universes/:id/relationships`, `DELETE .../relationships/:rid` | diplomacy (status derived from score) |
| `GET/POST /universes/:id/shares`, `DELETE .../shares/:uid` | owner-only read-only sharing by email/user_id |
| `GET /universes/:id/export` | versioned JSON document (schema v1; no credentials) |
| `POST /universes/import` | transactional validated import (201/400) |

## Timelines, simulation, snapshots, events

| Endpoint | Description |
|---|---|
| `GET /universes/:id/timelines` | list timelines |
| `POST /universes/:id/timelines` | new independent timeline at tick 0 from definitions |
| `GET /timelines/:id` | timeline incl. rules |
| `PATCH /timelines/:id` | rename, description, `status` active/archived, rules (validated) |
| `DELETE /timelines/:id?confirm=true` | leaf timelines only; last timeline protected (409) |
| `POST /timelines/:id/fork` `{name,fork_tick,description?}` | child inherits exact snapshot + copied rules/event definitions (201) |
| `POST /timelines/:id/simulate` `{ticks}` | async job (202); 409 if a job is already active for the timeline; ticks 1…`CHRONOS_MAX_JOB_TICKS` (default 1000) |
| `POST /timelines/:id/replay` `{to_tick?}` | deterministic replay verification: `{computed_hash, stored_hash, match, state}` |
| `GET /timelines/:id/snapshots` | `[{tick,state_hash}]`; `?full=1` embeds states (max 2000) |
| `GET /timelines/:id/snapshots/:tick` | snapshot state + hash |
| `GET /timelines/:id/events` | events with execution history |
| `POST /timelines/:id/events` | create scheduled/conditional event (validated) |
| `PATCH/DELETE /timelines/:id/events/:eid` | update (enable/disable…) / delete |
| `GET /timelines/:id/executions` | persisted one-time event executions |

## Jobs & streaming

| Endpoint | Description |
|---|---|
| `GET /jobs/:id` | job status/progress |
| `POST /jobs/:id/cancel` | request cancellation; last committed tick is preserved |
| `GET /jobs/:id/stream` | SSE `data:` frames `{job_id,timeline_id,status,completed_ticks,requested_ticks,current_tick,error}` with heartbeats; an initial frame is sent immediately |

## Comparison

`POST /compare {timeline_a, timeline_b, tick_a?, tick_b?}` returns per-faction
fields `{a, b, diff, pct}` where `diff = a − b` and
`pct = diff/|b|×100` (`null` when `b = 0` — never NaN/Infinity), plus executed
event counts, ticks, hashes and `divergence_tick` (first shared tick whose
canonical hashes differ, or `null`).

## Import/export format (schema v1)

`{schema_version:1, universe:{name,description,seed}, factions:[…],
relationships:[…], timelines:[{id,parent_id,fork_tick,current_tick,status,rules}],
events:[…], executions:[…], snapshots:[{timeline_id,tick,state,state_hash}]}`.
Import validates schema version, references, acyclic parent chains, rule/event
validity, snapshot states and hashes before persisting; it remaps all ids to
fresh UUIDs transactionally.
