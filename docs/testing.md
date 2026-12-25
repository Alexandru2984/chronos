# Testing

## Backend

```bash
cd backend
export CHRONOS_TEST_DATABASE_URL="postgres://chronos:chronos@127.0.0.1:5432/chronos_test?sslmode=disable"
go test ./...
go vet ./...
go build ./...
```

`internal/sim` tests need no database. `internal/store` and `internal/api`
integration tests skip automatically when `CHRONOS_TEST_DATABASE_URL` cannot be
reached.

Covered behaviour:

- Exact reference scenario (ticks 1 and 2).
- Deterministic execution over 250 ticks (identical hashes and states).
- Resource shortage decline, stability penalty and zero clamping.
- Population growth/decline arithmetic and saturation at maximum values.
- Invalid rule/event rejection (schema, ranges, operators, references).
- Scheduled and conditional events, one-time semantics.
- Replay consistency and canonical hash stability.
- Concurrent job rejection via the database uniqueness constraint.
- Fork state inheritance, parent/sibling isolation and execution-history copy.
- Snapshot integrity verification and duplicate-execution rejection.
- Export/import round-trip, tampered-hash rejection, cyclic-reference rejection.
- Authentication, CSRF enforcement, ownership and read-only sharing.
- Job cancellation preserving the last committed tick.
- SSE delivery of a terminal progress frame.
- Comparison responses never contain `NaN`/`Infinity`.

## Frontend unit tests

```bash
cd web
npm ci
npm run typecheck
npm test
npm run build
```

Vitest + Testing Library cover the API client (success, structured errors, CSRF
header), confirmation-dialog gating, modal Escape handling, progress bar
semantics and dashboard loading/empty/error states.

## End-to-end tests (Playwright)

```bash
# With Docker available, let Playwright start backend + Vite:
cd web
npx playwright install chromium
DATABASE_URL="postgres://.../chronos_e2e?sslmode=disable" npx playwright test

# Or against an already running app:
CHRONOS_E2E_MANUAL=1 PLAYWRIGHT_BASE_URL=http://127.0.0.1:5173 npx playwright test
```

Specs in `web/e2e/` cover registration/login/logout, universe creation through
the wizard, faction editing, simulation execution with snapshot inspection,
timeline branching, independent branch evolution and timeline comparison.

## CI

`.github/workflows/ci.yml` runs backend tests/build, frontend typecheck/unit
tests/build against a PostgreSQL 17 service container, and validates the Compose
configuration.

## Manual smoke checks

```bash
curl -s http://127.0.0.1:${CHRONOS_PORT:-8080}/healthz
curl -s http://127.0.0.1:${CHRONOS_PORT:-8080}/readyz
curl -s http://127.0.0.1:${CHRONOS_PORT:-8080}/openapi.json | head
```
