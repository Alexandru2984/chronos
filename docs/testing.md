# Testing Guide

## Backend Tests

Run pure unit tests (simulation engine, math/overflow, rules, events, comparison, export validation, security/CORS middleware):
```bash
cd backend
go test -v ./...
```

Run full PostgreSQL integration tests (authentication, CSRF, account isolation, read-only sharing, reference scenario via API, branching, parent/child isolation, replay verification, concurrent job rejection, job cancellation, cyclic import rejection):
```bash
cd backend
CHRONOS_TEST_DATABASE_URL="postgres://chronos:chronos@127.0.0.1:5432/chronos_test?sslmode=disable" go test -v ./...
```
Note: When `CHRONOS_TEST_DATABASE_URL` is unset, `TestEndToEndAuthSharingBranchingReplayAndJobs` skips cleanly while all unit tests execute.

## Frontend Tests

Run TypeScript strict typecheck, Vitest component tests, and Vite production build:
```bash
cd frontend
npm run typecheck
npm test
npm run build
```

## End-to-End Playwright Tests

Against a running Chronos stack (e.g. `http://127.0.0.1:8080`):
```bash
cd frontend
npx playwright install chromium
CHRONOS_BASE_URL="http://127.0.0.1:8080" npm run test:e2e
```
The Playwright suite (`frontend/e2e/chronos.spec.ts`) exercises registration, login, universe creation, faction creation, simulation execution, timeline branching, and timeline comparison.
