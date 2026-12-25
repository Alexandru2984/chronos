# Architecture

Chronos is a monolithic web application with a Go backend and React frontend.

## Components

- `backend/`: Go HTTP API, simulation engine, job runner, migrations.
- `frontend/`: React SPA served by nginx, which proxies API requests to backend.
- `compose.yaml`: orchestrates PostgreSQL, backend, frontend.

## Backend packages

- `internal/config`: environment configuration.
- `internal/db`: connection and migrations.
- `internal/models`: domain structs.
- `internal/store`: PostgreSQL repository.
- `internal/simulation`: deterministic simulation engine (pure functions).
- `internal/service`: orchestration (state building, branching, advancement).
- `internal/jobs`: bounded worker pool and job lifecycle.
- `internal/httpapi`: Gin handlers and routing.
- `internal/auth`: password hashing and session tokens.

## Data flow

1. User creates universe and factions.
2. Root timeline and tick-0 snapshot are created.
3. Simulation advances ticks transactionally, persisting snapshots.
4. Forking creates a child timeline inheriting a historical snapshot.
5. Comparison reads snapshots from selected timelines.
