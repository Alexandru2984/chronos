# Architecture

## Overview

Chronos uses a three-tier containerized architecture exposed through a single HTTP entry point:

1. **Frontend & Reverse Proxy (`frontend`)**: Built with React 18, TypeScript (strict mode), Vite, Tailwind CSS, React Flow (`@xyflow/react`), and Recharts. Served by `nginxinc/nginx-unprivileged` on internal port `8080`, forwarding `/api/`, `/healthz`, `/readyz`, and `/openapi.yaml` to the Go backend with SSE buffering disabled.
2. **Backend & Simulation Engine (`backend`)**: Go 1.26 service using Gin and `pgx/v5`. Contains:
   - `internal/sim`: Pure deterministic tick engine, rule/condition evaluator, canonical SHA-256 hashing, and timeline comparison engine (zero HTTP or DB dependencies).
   - `internal/db`: Embedded SQL migrations (`001_init.sql`) executed automatically and transactionally on startup.
   - `internal/store`: Transactional PostgreSQL persistence layer enforcing ownership/sharing authorization, timeline isolation, and import validation.
   - `internal/worker`: Bounded Goroutine worker pool (`WORKER_COUNT`) with SSE event broadcasting and crash/restart recovery for interrupted jobs.
   - `internal/api`: REST + SSE handlers, security headers, restricted CORS, request size limits, session authentication, and CSRF enforcement.
3. **Database (`postgres`)**: PostgreSQL 17 storing users, hashed sessions, universes, shares, timelines, factions, relationships, rules, scheduled/conditional events, event executions, snapshots, and simulation jobs on an isolated internal Docker network.

## Timeline Isolation

Every timeline owns dedicated rows in `factions`, `relationships`, `simulation_rules`, `scheduled_events`, `conditional_events`, `event_executions`, and `snapshots`. Forking a timeline at `fork_tick` copies state from the parent's `snapshots` row at `fork_tick` inside a single PostgreSQL transaction, ensuring mutations or simulations on a child never affect parent, sibling, or historical snapshots.
