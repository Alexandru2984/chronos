# Chronos Testing Guide

## Backend Tests (Go)

Run all unit tests with the Go race detector:

```bash
cd backend
go vet ./...
go test -v -race ./...
```

Covered unit test suites:
- `internal/engine`: Reference scenario exact validation (Section 8.3 ticks 1 & 2), order-independent determinism and SHA-256 hash equality, food/energy shortage behavior and clamping, 64-bit integer numerical boundary overflow safety, invalid declarative rule rejection, scheduled & non-recursive conditional events, one-time event idempotency, declarative rule & technology modifiers, and comparison zero-denominator / divergence tick calculation.
- `internal/auth`: Argon2id password hashing/verification, short password rejection, cryptographic token & SHA-256 digest generation.
- `internal/jobs`: SSE pub/sub fanout, slow-consumer non-blocking behavior, and subscriber cleanup.
- `internal/repository`: Export document validation rejecting invalid format versions, cyclic timeline graphs, invalid fork ticks, tampered snapshot SHA-256 hashes, and negative simulation values.
- `internal/api`: Security headers, restricted CORS allowlist, and request body size limit (`413 Payload Too Large`).

### Full PostgreSQL Integration Tests

`backend/internal/api/integration_test.go` exercises the complete stack (PostgreSQL migrations, Auth/CSRF, Account Isolation, Read-Only Sharing, Sync & Async Simulation, Timeline Branching, Parent/Child Isolation, Deterministic Replay Verification, Timeline Comparison, Concurrent Job `409 Conflict` Guard, Job Cancellation, and Export/Import Roundtrip).

Run against a test PostgreSQL 17 database:

```bash
cd backend
CHRONOS_TEST_DATABASE_URL="postgres://chronos:password@127.0.0.1:5432/chronos_test?sslmode=disable" \
  go test -v -race ./...
```

This integration suite runs automatically in GitHub Actions (`.github/workflows/ci.yml`) against a dedicated `postgres:17-alpine` service container.

## Frontend Tests (Vitest)

```bash
cd frontend
npm run typecheck
npm test
```

Covered frontend suites:
- `src/utils/format.test.ts`: Integer/diff formatting, zero-denominator `N/A` safety, key slugification, relationship status derivation.
- `src/components/__tests__/Components.test.tsx`: `ConfirmDialog`, `RuleConfigEditor`, `ConditionBuilder`, and `FactionEditorPanel`.
- `src/pages/__tests__/Workflows.test.tsx`: Multi-step `UniverseWizardPage` creation flow and `CompareTabPanel` zero-denominator rendering.

## End-to-End Tests (Playwright)

`frontend/e2e/chronos.spec.ts` verifies the full browser user journey against a running Chronos instance (`http://127.0.0.1:8080` by default):

1. Account registration, logout, and login.
2. Universe creation via the wizard.
3. Faction & diplomatic relationship editing.
4. Single-tick and multi-tick simulation execution.
5. Historical timeline branching and event scheduling.
6. Timeline comparison with divergence tick verification.

Run against a running stack:

```bash
cd frontend
npx playwright install chromium
PLAYWRIGHT_BASE_URL=http://127.0.0.1:8080 npm run test:e2e
```
