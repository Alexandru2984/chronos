# Testing Strategy & Verification Commands

Chronos includes three automated verification tiers covering pure simulation mathematics, backend persistence/concurrency/security, frontend UI workflows, and full-browser end-to-end journeys.

## 1. Go Backend Tests (`go test`)

Located across `backend/internal/...`:

- `internal/engine/engine_test.go`:
  - Exact **Section 8.3 Reference Test Scenario** verification (Tick 1 & Tick 2 values).
  - Entity and event input-order independence (shuffled factions, relationships, and events produce identical canonical JSON and SHA-256 state hashes).
  - Resource shortage detection, population decline, resource clamping at `0`, and stability clamping within `[0, 1000]`.
  - `int64` / `big.Int` numerical boundary safety right up to `math.MaxInt64`.
  - Declarative rule validation (rejecting invalid fields, invalid operators, and out-of-range parameters).
  - One-time conditional event idempotency, non-recursive single-pass evaluation per tick, and multi-tick SHA-256 deterministic replay verification.
- `internal/compare/compare_test.go`:
  - Zero-denominator safety (`percentage_diff: null`, `percentage_defined: false`, never `NaN` or `Infinity`).
- `internal/imex/imex_test.go`:
  - Rejection of invalid formats, tampered snapshot SHA-256 hashes, out-of-range faction stats, cyclic timeline references (3-color DFS), and impossible `fork_tick > parent.current_tick` lineages.
- `internal/store/postgres/postgres_test.go`:
  - Embedded SQL migration DDL verification (`000001_init.up.sql` & `000001_init.down.sql`), plus live PostgreSQL 17 integration testing whenever `TEST_DATABASE_URL` is configured.
- `internal/api/api_test.go`:
  - Registration, login, logout, duplicate conflict handling, `X-CSRF-Token` enforcement on cookie-authenticated mutations, private universe isolation (`403 Forbidden`), and read-only sharing permissions.
  - Historical branching from earlier committed ticks, nested branching, deletion guards on parent timelines with children, strict parent/child snapshot immutability, deterministic replay API, comparison divergence detection, and credential-free JSON export/import round-trips.
  - Concurrent simulation job rejection (`409 Conflict`), live SSE progress streaming (`text/event-stream`), mid-flight job cancellation preserving committed ticks, and interrupted-job restart recovery.

### Run Command
```bash
cd backend
go test -race -v ./...
```
To include live PostgreSQL 17 integration tests:
```bash
TEST_DATABASE_URL="postgres://chronos:password@127.0.0.1:5432/chronos_test?sslmode=disable" go test -race -v ./...
```

## 2. Frontend Unit & Workflow Tests (Vitest)

Located at `frontend/src/__tests__/chronos.test.tsx`:

- Zero-denominator delta formatting and diplomatic stance derivation.
- `ConfirmDialog` ARIA modal semantics, Escape-key cancellation, and destructive action confirmation.
- `FactionEditorPanel` civilization creation and diplomatic relationship configuration.
- `RuleEditorPanel` and `ConditionBuilder` prioritized rule creation and `AND`/`OR` predicate grouping.
- `ComparisonWorkspacePanel` and `DashboardPage` integration workflows.

### Run Commands
```bash
cd frontend
npm run typecheck
npm test
```

## 3. End-to-End Browser Tests (Playwright)

Located at `frontend/e2e/chronos.spec.ts` and configured via `frontend/playwright.config.ts`. Exercises a real headless Chromium browser through:

1. User registration, logout, and login.
2. Four-step Universe Creation Wizard.
3. Custom civilization/faction creation.
4. Synchronous (`+10 Ticks`) and asynchronous SSE (`Run Job`) simulation execution.
5. Historical timeline branching (`Fork @ Tick #10`) with divergent simulation rules and independent advancement.
6. Multi-timeline comparison workspace verifying exact divergence tick (`#10`) and side-by-side faction comparisons.

### Run Commands
```bash
cd frontend
npm run build
npx playwright install chromium
npm run test:e2e
```
To target an already running Docker Compose deployment:
```bash
PLAYWRIGHT_BASE_URL="http://127.0.0.1:${CHRONOS_PORT:-8080}" npm run test:e2e
```
