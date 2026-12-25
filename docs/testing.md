# Testing

## Backend unit tests (`backend/internal/sim`)

`go test ./internal/sim/ -count=1` covers: the specification reference
scenario (ticks 1–2 exact), determinism and hash stability under input
reordering, shortage decline/stability penalties, numerical boundaries
(stability clamps, overflow saturation), invalid rule/event rejection,
scheduled events, one-time conditional events (including already-executed
idempotency), conditional rule modifiers, and relationship effects/clamps.

## Backend integration tests (`backend/internal/api`)

Requires a PostgreSQL database (tables are migrated automatically):

```sh
TEST_DATABASE_URL=postgres://chronos:chronos@localhost:5432/chronos_test?sslmode=disable \
  go test ./... -count=1
```

Covers: registration/login (including wrong-password rejection), cross-user
isolation (404) and unauthenticated access (401), end-to-end simulation with
reference values via the real worker, parent/child isolation after forking,
replay hash match, comparison payload, export/import round-trip, tampered
import rejection, invalid-rule rejection, and deterministic job cancellation
(cancel flag honoured before the next tick; committed progress preserved).

Without `TEST_DATABASE_URL` the integration tests skip themselves; unit tests
still run.

## Frontend tests

```sh
cd frontend && npm test          # Vitest + Testing Library (jsdom)
cd frontend && npm run typecheck # tsc strict
```

Covers percentage formatting (including the zero-denominator case, which must
never yield NaN/Infinity) and the unauthenticated auth UI (login form,
registration toggle).

## Playwright end-to-end tests

```sh
cd frontend && npx playwright install chromium
# start the stack (compose or dev servers), then:
CH_E2E_BASE=http://127.0.0.1:8080 npx playwright test
```

`frontend/e2e/chronos.spec.ts` drives the real UI: registration, universe
creation wizard with a faction, simulation run to completion, timeline
forking at a historical tick, further simulation on the child, and timeline
comparison (diff table + chart), plus a wrong-password login error case.

## CI

`.github/workflows/ci.yml` runs: Go vet/build + unit tests, Go integration
tests against a PostgreSQL 17 service, frontend typecheck + Vitest + build,
and `docker compose config` validation + image builds.
