# Architecture

## Overview

Chronos is a three-service containerized application:

- **Frontend (Nginx + React SPA)**: serves the UI and proxies API requests to the backend. This is the single published HTTP entry point.
- **Backend (Go/Gin)**: exposes the REST API, enforces authentication/authorization, runs database migrations on startup, and executes simulation jobs.
- **PostgreSQL**: authoritative persistent store for users, sessions, universes, timelines, snapshots, events, and jobs.

## Backend structure

- `cmd/server/main.go` — process entrypoint, config, migration execution, HTTP server startup.
- `internal/simulation/` — pure deterministic simulation engine (no HTTP/DB dependencies).
- `internal/store/` — PostgreSQL data access using pgx.
- `internal/httpapi/` — REST handlers, request validation, authorization checks.
- `internal/worker/` — bounded background job manager for asynchronous simulation.
- `internal/auth/` — password hashing and session token utilities.
- `internal/config/` — environment configuration.
- `migrations/` — versioned SQL migrations.

## Data model

- **users**: account identity and bcrypt password hash.
- **sessions**: server-side session records (hashed token, expiry).
- **universes**: owner, metadata, seed, initial state JSON, rules JSON.
- **universe_shares**: read-only sharing grants.
- **timelines**: universe-scoped timeline graph nodes (parent, fork tick, current tick, rules).
- **snapshots**: committed state per `(timeline_id, tick)` with SHA-256 hash.
- **events**: scheduled/conditional events scoped to a timeline.
- **event_executions**: execution records for idempotency/audit.
- **jobs**: asynchronous simulation job state and progress.

## Key flows

### Universe creation
1. User creates a universe with initial state and rules.
2. Backend validates state/rules.
3. Backend persists universe, creates root timeline, computes initial snapshot hash, stores tick-0 snapshot.

### Simulation
1. Client requests `POST /timelines/:id/simulate` with tick count.
2. Backend validates ownership and rejects conflicting active jobs for the same timeline.
3. Job is created and enqueued to a bounded worker pool.
4. Worker loads the latest snapshot, applies ticks using the pure simulation engine, persists each committed tick transactionally, and publishes progress.
5. Client polls job status or consumes SSE stream.

### Forking
1. Client requests fork at a historical tick.
2. Backend validates tick and loads parent snapshot.
3. Transaction creates child timeline, copies snapshot at fork tick, copies events with execution status adjusted to fork point.
4. Child timeline evolves independently.

## Determinism boundary

The simulation engine operates on in-memory state values and explicit rules/events. It does not read wall-clock time, does not query the database, and does not depend on map iteration order. State hashing uses canonical JSON serialization with stable ordering.
