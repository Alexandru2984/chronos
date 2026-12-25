# Testing

Requirements: Go 1.26, Node 22.12 or later (24 in CI and images), and a
PostgreSQL 17 server for the integration and browser tests. Use a disposable
database.

## Backend

```bash
cd backend
go vet ./...
CHRONOS_TEST_DATABASE_URL='postgres://user@127.0.0.1:5432/postgres?sslmode=disable' \
  go test -race -count=1 ./...
```

The role needs `CREATEDB`: each integration test creates its own database and
drops it. Without the variable, integration tests are skipped (they fail if `CI`
is set).

| Area | Where |
| --- | --- |
| Reference scenario, determinism, shortage, population, numeric boundaries, events, idempotency, rules, validation, canonical form | `internal/sim` |
| Authentication, sessions, CSRF, authorization, sharing | `internal/api/auth_test.go` |
| Jobs, concurrency rejection, cancellation, recovery, branching, isolation, snapshots, replay | `internal/api/simulation_test.go` |
| Universe lifecycle, import validation, OpenAPI/route parity | `internal/api/universe_test.go` |
| Configuration | `internal/config` |

## Frontend

```bash
cd frontend
npm ci
npm run typecheck
npm test
npm run build
```

Vitest and Testing Library cover the API client, form and dialog components,
the faction and condition editors, the simulation panel (with a fake event
source), branching, sign-in and the creation wizard. HTTP is stubbed in these
tests only.

## Browser tests

```bash
cd frontend
npx playwright install chromium
CHRONOS_DATABASE_URL='postgres://user@127.0.0.1:5432/chronos?sslmode=disable' npm run e2e
```

Playwright starts the backend and a preview of the production build (ports
18441 and 18440; override with `E2E_API_PORT`, `E2E_PORT`). To test a running
deployment instead:

```bash
E2E_BASE_URL=http://127.0.0.1:8080 npm run e2e
```

The specs cover registration and sign-in, account isolation and read-only
sharing, universe and faction creation, the reference scenario with replay
verification, and simulation, branching, comparison, export and import. They
create synthetic accounts and do not clean them up.

## CI

[`ci.yml`](../.github/workflows/ci.yml) runs the backend checks against
PostgreSQL 17, the frontend checks, the browser tests, and builds the Compose
stack and runs the browser tests against it.
