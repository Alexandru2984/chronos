# Chronos — Branching Universe Simulation Engine

Chronos is a web application for creating fictional universes, defining their laws, simulating evolution, branching timelines, and comparing outcomes.

## Stack

- Backend: Go 1.26, Gin, pgx, PostgreSQL 17
- Frontend: React, TypeScript, Vite, Tailwind CSS, React Flow, Recharts
- Infrastructure: Docker, Docker Compose

## Quick start

```bash
cp .env.example .env
# set CHRONOS_PORT if needed
docker compose -p chronos up -d --build
```

Open http://127.0.0.1:${CHRONOS_PORT:-8080}

## Development

Backend:
```bash
cd backend
go test ./...
go build ./...
```

Frontend:
```bash
cd frontend
npm install
npm run dev
npm run build
npm run test
```

## Documentation

See `docs/`.

## OpenAPI

See `docs/openapi.yaml`.
