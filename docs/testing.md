# Testing

## Backend (Go)

Run all backend tests:

```bash
cd backend
go test ./...
```

Covered areas (automated):

- Reference simulation scenario (exact expected values)
- Deterministic execution / hash stability
- Resource shortage behavior
- Population decline on shortage
- Numerical bounds (non-negative/clamping)
- Invalid rule rejection
- Scheduled event execution
- Conditional event execution
- Event execution idempotency (no double execution)
- Replay consistency
- Parent/child state isolation (engine-level clone/fork behavior)
- Canonical hash stability/order independence
- Password hashing and validation (auth package)

Notes:

- The core simulation requirements are covered by unit tests in `internal/simulation`.
- DB-dependent flows (authorization across HTTP/DB, concurrent job rejection at API+DB layer, import transaction rollback against real PostgreSQL) are implemented in code but not fully integration-tested in this environment because no PostgreSQL/Docker runtime was available.

## Frontend (Vitest)

Run:

```bash
cd frontend
npm test
```

Covered areas (automated):

- App smoke test: unauthenticated user is routed to login screen (mocked API).

## TypeScript checks

```bash
cd frontend
npm run lint
```

## Frontend build

```bash
cd frontend
npm run build
```

## Backend build

```bash
cd backend
go vet ./...
go build ./...
```

## Playwright

A Playwright test is included at `frontend/e2e/chronos.spec.ts` covering the main flow (registration, universe creation, faction editing/save, simulation execution, timeline branching). A Playwright config is included (`frontend/playwright.config.ts`) and `@playwright/test` is declared in `frontend/package.json`.

Run (after installing Playwright browsers):

```bash
cd frontend
npm install
npx playwright install
npx playwright test
```

This was not executed in this environment because Playwright browser binaries were not installed.

## Manual smoke test (Docker)

```bash
cp .env.example .env
docker compose -p chronos up -d --build
# open http://127.0.0.1:8080
```
