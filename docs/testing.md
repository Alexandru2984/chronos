# Testing

## Backend

```bash
cd backend
go vet ./...
TEST_DATABASE_URL="postgres://chronos:chronos@localhost:5432/chronos_test?sslmode=disable" go test ./... -count=1
go build ./cmd/server
```

If `TEST_DATABASE_URL` (or `DATABASE_URL`) is not set, the API integration tests print a skip
message and exit. When set, the integration harness **drops and recreates the `public` schema** of
that database, applies all embedded migrations, starts a `httptest.Server` with the real Gin
router and job manager, and truncates tables between tests.

### Engine tests (`internal/engine/engine_test.go`)

- exact reference scenario for ticks 1 and 2
- deterministic execution (same seed/rules/events ⇒ same canonical hash; persistent tracker
  equivalence)
- shortage behavior, resource clamping and stability penalties/recovery
- population boundaries at zero and max, overflow detection
- invalid rule/event/state validation (negative rates, out-of-range values, bad IDs, invalid
  operators, unknown group operators)
- conditional rules: nested AND/OR, priorities, disabled rules, technology/stability effects
- scheduled events: exact tick execution, one-time semantics, disabled events
- conditional events: one-time execution, retry idempotency, no recursive same-tick evaluation
- relationship score/status clamping
- deterministic seeded chance
- canonical serialization ordering independence
- replay determinism across runs
- range validation on initial state

### API integration tests (`internal/api/api_test.go`)

- authentication: register, duplicate email, weak password, logout, login failure/success, password
  change; authorization: unauthenticated rejection, cross-user isolation on universes, timelines,
  snapshots, events, simulate, export, delete; cross-origin request rejection
- reference simulation through HTTP, snapshot hashes, identical-hash reproduction, invalid tick
  limits, config lock after advancing
- timeline branching: snapshot inheritance, parent/child isolation, historical fork ticks, nested
  branching, invalid fork ticks, replay consistency, deletion validation (root, parent with
  children, leaf)
- events: rule validation, invalid event operator, past scheduled event rejection, one-time
  conditional execution and persisted execution ticks, edits/deletes blocked after execution,
  replay consistency, pending event deletion
- jobs: concurrent active-job rejection, interrupted-job recovery, async cancellation preserving
  the last committed tick, queued cancellation, SSE `progress`/`done` stream
- export/import: round trip with timelines and histories, hash preservation and replay, rejection
  of tampered snapshot hashes, invalid values, unsupported schema version, cyclic refs
- sharing: read-only access, shared compare, revocation, no credential leakage in exports
- archive/restore, duplicate, delete lifecycle
- comparison: divergence tick, metric deltas, event differences, invalid requests, zero-baseline
  percentage as JSON `null` without NaN/Infinity

## Frontend

```bash
cd frontend
npm run typecheck
npm test
npm run build
```

Vitest uses jsdom and Testing Library. Test files:

- `src/lib/format.test.ts` — numeric/signed formatting and safe null/NaN/Infinity percentage
  rendering
- `src/components/ConditionEditor.test.tsx` — building AND/OR condition groups, operator and
  quantifier changes, conditional rule CRUD with IDs/priorities, base rate edits
- `src/components/FactionForm.test.tsx` — validation of identifiers and ranges, complete faction
  payload with modifiers
- `src/components/EventForm.test.tsx` — scheduled event payload, past-tick and invalid-ID
  rejection, conditional one-time predicate, relationship deltas
- `src/components/ComparisonView.test.tsx` — confirm dialog behavior (buttons + Escape),
  comparison metric/divergence/event rendering, null percentage rendering

## Playwright end-to-end tests

The suite is in `frontend/e2e/chronos.spec.ts` and expects a running full stack:

```bash
# With the backend on :28081 and Vite dev server proxy configured:
cd frontend
VITE_API_PROXY="http://127.0.0.1:28081" npm run dev
# In another shell:
PLAYWRIGHT_BASE_URL="http://127.0.0.1:5173" npx playwright test

# Or against the Compose stack:
PLAYWRIGHT_BASE_URL="http://127.0.0.1:8080" npx playwright test
```

First-time browser installation: `npx playwright install chromium`.

Covered workflows:

1. **Registration, logout and login** — registration form, sign out, failed login error, successful
   login, profile update persisted after reload.
2. **Universe creation, faction creation, simulation, branching and comparison** — six-step
   creation wizard (basics, two factions, relationship, default rules, no initial events, review),
   adding a faction from the universe editor, opening the root timeline, asynchronous multi-tick
   simulation with live job panel and snapshot hash, deterministic replay verification, forking at
   tick 2, adding a scheduled event on the branch and advancing to tick 3, advancing the root to
   tick 3, opening the comparison workspace with auto-run query params, checking divergence at
   tick 3, event difference badge, entity tables and historical charts.

The tests use unique emails and run serially against the configured base URL.

## CI

`.github/workflows/ci.yml` runs three jobs:

1. **backend** with a `postgres:17-alpine` service: `go vet`, `go test ./...`, `go build`.
2. **frontend**: `npm ci`, `npm run typecheck`, `npm test`, `npm run build`.
3. **compose**: validates `docker compose config`, builds and starts the stack with
   `docker compose -p chronos_ci up -d --build`, waits for `/readyz`, installs Chromium and runs
   the Playwright suite against `http://127.0.0.1:8080`, then tears the stack down.

## Verification performed in this benchmark environment

During implementation the following were executed successfully:

- `go vet ./...` and `go build ./...`
- `go test ./... -count=1` with a local PostgreSQL instance for integration tests
- `npm run typecheck`, `npm test` (15 tests), `npm run build`
- `npx playwright test` against a locally running backend and Vite dev server (2 end-to-end tests)
- `docker compose -p chronos-check config`

Docker container execution was not run because no Docker daemon was available in the sandbox;
`compose.yaml` was validated with `docker compose config`.
