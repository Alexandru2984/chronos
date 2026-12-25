# Architecture

## Overview

Chronos is a three-tier web application:

- **Frontend (React/TypeScript)**: user interface for auth, universe management, simulation control, timeline graph visualization, and comparison.
- **Backend (Go/Gin)**: authoritative REST API, authentication/authorization, deterministic simulation engine, job orchestration, import/export.
- **Database (PostgreSQL)**: persistent storage for users, sessions, universes, factions, timelines, events, snapshots, and simulation jobs.

The frontend never computes authoritative simulation results; it calls the backend API and renders persisted state.

## Backend modules

- `cmd/server`: process entrypoint, config loading, migration execution, HTTP server lifecycle.
- `internal/config`: environment configuration and validation.
- `internal/db`: PostgreSQL connection pool and embedded migrations.
- `internal/auth`: password hashing (bcrypt), session token generation, cookie helpers, validation.
- `internal/store`: SQL persistence and transactional operations.
- `internal/simulation`: pure deterministic engine (types, rules, event evaluation, tick application, canonical hashing).
- `internal/service`: application orchestration (universe creation, forking, job execution, comparison).
- `internal/httpapi`: Gin handlers, request validation, auth middleware, error mapping.

## Data flow

1. User authenticates; backend issues an HttpOnly session cookie.
2. User creates a universe; backend stores universe + factions and creates a root timeline with an initial snapshot (tick 0).
3. User starts simulation; backend creates a job record and runs ticks asynchronously with a per-timeline lock.
4. Each tick loads the latest committed snapshot, applies scheduled/conditional events and economy rules, persists the new snapshot and event executions transactionally, and updates timeline current tick.
5. User forks a timeline; backend copies the snapshot at fork tick and relevant pending rules/events into a new timeline row.
6. Compare endpoint loads snapshots for two timelines at a requested tick and returns structural diffs.

## Determinism boundaries

The simulation engine (`internal/simulation`) depends only on in-memory state, explicit rules, and explicit events. It does not read wall-clock time, random globals, database row order, or goroutine scheduling. State is canonicalized (sorted faction/relationship keys) before hashing/return.

## Concurrency

- Simulation jobs run in goroutines but are guarded by an in-memory per-timeline lock and a DB check for active jobs.
- Job cancellation uses a context cancel function tracked per job.
- Each committed tick is persisted in a database transaction (`SaveTick`).

## Deployment

`compose.yaml` runs three services on an internal network: `db`, `backend`, `frontend` (nginx). Only the frontend publishes `127.0.0.1:${CHRONOS_PORT}:8080`. Nginx proxies `/api/*`, `/healthz`, `/readyz` to the backend.
