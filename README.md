# Chronos

A branching universe simulation engine. Define civilizations and the laws of
their world, run a deterministic simulation, fork history at any tick, and
compare how the futures diverge.

## Features

- Deterministic integer simulation of population, food, energy, materials,
  technology, stability and diplomacy.
- Declarative rules and scheduled or conditional events. No user code runs.
- Timelines that branch from any historical tick, nested and isolated, shown as
  a graph.
- Full history with canonical SHA-256 state hashes and verification by replay.
- Background jobs with live progress, cancellation and restart recovery.
- Comparison of 2-6 timelines with charts and divergence points.
- Accounts, private universes, read-only sharing, versioned import and export.

## Quick start

```bash
docker compose -p chronos up -d --build
```

Open `http://127.0.0.1:8080` (set `CHRONOS_PORT` for another port), create an
account, choose **New universe** and pick the *three rival civilizations*
example. See [deployment](docs/deployment.md), including what has not been
verified in [limitations](docs/limitations.md).

A typical session: run the root timeline to tick 200, open **History**, inspect
tick 100, choose **Branch from tick 100** with the *Resource scarcity* scenario,
run the branch, then select both timelines and **Compare**.

## Stack

Go 1.26, Gin, pgx · PostgreSQL 17 · React, TypeScript, Vite, Tailwind CSS,
React Flow, Recharts · Docker Compose.

## Development

```bash
# backend (needs PostgreSQL 17)
cd backend
CHRONOS_DATABASE_URL='postgres://user@127.0.0.1:5432/chronos?sslmode=disable' \
CHRONOS_LISTEN_ADDR=127.0.0.1:8080 go run ./cmd/chronos

# frontend
cd frontend
npm ci && npm run dev
```

## Documentation

| Document | Contents |
| --- | --- |
| [Architecture](docs/architecture.md) | Components, data model, design decisions |
| [Simulation engine](docs/simulation-engine.md) | Tick order, formulas, rules, events, canonical format |
| [API](docs/api.md) | Endpoints and conventions; [OpenAPI](backend/openapi/openapi.yaml) |
| [Deployment](docs/deployment.md) | Compose, configuration, operations |
| [Testing](docs/testing.md) | Test suites and how to run them |
| [Security](docs/security.md) | Controls and known gaps |
| [Limitations](docs/limitations.md) | What is not done or not verified |

The original task is in [`specification/PROMPT.md`](specification/PROMPT.md).
