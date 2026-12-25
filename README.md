# Chronos

Chronos is a web application for creating fictional universes, defining deterministic simulation rules, simulating timeline evolution, branching alternate histories, and comparing outcomes.

## Stack

- Backend: Go 1.26, Gin, pgx, PostgreSQL migrations
- Frontend: React, TypeScript (strict), Vite, Tailwind CSS, React Flow, Recharts
- Database: PostgreSQL 17
- Infrastructure: Docker Compose, multi-stage builds

## Quick start (Docker)

1. Copy environment file:

```bash
cp .env.example .env
```

2. Start the application:

```bash
docker compose -p chronos up -d --build
```

3. Open the application:

- UI/API entry point: `http://127.0.0.1:${CHRONOS_PORT:-8080}`

The stack exposes a single HTTP entry point. The frontend serves the UI and proxies `/api/*` to the backend.

## Local development

### Backend

```bash
cd backend
export DATABASE_URL='postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable'
go run ./cmd/server
```

### Frontend

```bash
cd frontend
npm install
npm run dev
```

The Vite dev server proxies `/api` to `http://localhost:8080`.

## Tests

### Backend

```bash
cd backend
go test ./...
```

### Frontend

```bash
cd frontend
npm test
npm run lint
npm run build
```

## Repository layout

- `backend/` — Go API, simulation engine, migrations
- `frontend/` — React UI
- `docs/` — architecture, simulation, API, deployment, testing, security, limitations
- `openapi/openapi.yaml` — OpenAPI specification
- `compose.yaml` — containerized deployment

## Documentation

- [Architecture](docs/architecture.md)
- [Simulation engine](docs/simulation-engine.md)
- [API](docs/api.md)
- [Deployment](docs/deployment.md)
- [Testing](docs/testing.md)
- [Security](docs/security.md)
- [Limitations](docs/limitations.md)
