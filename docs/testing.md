# Testing

## Backend (Go testing)

`backend/internal/sim/engine_test.go` is fully self-contained (no database):

- Reference scenario tick 1 and tick 2 exact values.
- Determinism across input ordering with canonical SHA-256 hash stability.
- Resource shortage, population growth/decline, clamping and numerical boundaries.
- Invalid rule/predicate/operator rejection.
- Scheduled events, conditional once events, no recursive conditional evaluation, conditional rule priorities, logical AND/OR, relationship effects and clamping.

`backend/internal/api/integration_test.go` runs against PostgreSQL (`CHRONOS_TEST_DATABASE_URL`) and truncates its dedicated test database before each test:

- Registration, login, logout, CSRF enforcement, session revocation.
- Ownership authorization, read-only sharing and share revocation.
- Universe CRUD, duplicate, archive/restore, confirmation-based delete.
- Reference scenario through the API and deterministic replay against the stored head hash.
- Event/rule validation, scheduled + conditional execution, idempotency.
- Forking, parent/child isolation, nested branching, invalid fork ticks, comparison/difference/divergence.
- Concurrent job rejection, cancellation preserving the last committed tick, job length limit, SSE stream.
- Export/import round-trip and rejection of tampered/malformed documents.
- Zero-base comparison producing `null` percentage (no NaN/Infinity).

```bash
cd backend
CHRONOS_TEST_DATABASE_URL='postgres://chronos@127.0.0.1:5432/chronos_test?sslmode=disable' go test -race -count=1 ./...
```

## Frontend (Vitest + React Testing Library)

`cd frontend && npm test` covers the typed API client (CSRF/credentials/error mapping), UI primitives (confirmation dialogs, tabs), authentication forms, universe creation wizard, predicate/effect editor, and timeline simulation/fork workflows with mocked SSE.

`npm run typecheck` enforces TypeScript strict mode; `npm run build` produces the production bundle.

## End-to-end (Playwright)

`frontend/e2e/workflows.spec.ts` covers registration, logout/login, universe creation, faction creation, simulation execution, timeline branching, event creation and timeline comparison against a running Chronos instance:

```bash
docker compose -p chronos up -d --build
cd frontend
npm ci
npx playwright install chromium
CHRONOS_E2E_URL=http://127.0.0.1:8080 npm run test:e2e
```

GitHub Actions (`.github/workflows/ci.yml`) runs backend tests with a PostgreSQL 17 service, frontend checks, Compose config validation and the Playwright suite.
