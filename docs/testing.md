# Testing

## Backend

Run all backend tests:

```bash
cd backend
go test ./...
```

Covered areas (unit tests in `internal/simulation`):

- Reference scenario (exact expected values after ticks 1 and 2)
- Determinism/hash stability
- Shortage behavior (population decline, stability penalty, resource clamping)
- Scheduled event execution
- Conditional event execution
- Invalid rule rejection

Additional compile/vet checks:

```bash
cd backend
go vet ./...
go build ./...
```

## Frontend

```bash
cd frontend
npm install
npm run test
npm run build
```

`npm run test` runs Vitest unit/smoke tests (jsdom). `npm run build` performs TypeScript checking via `tsc -b`.

## Playwright

Playwright is not fully wired in this minimal environment snapshot (no browser binaries installed in-container). The intended E2E flow to cover is:

1. Register/login
2. Create universe
3. Run simulation
4. Fork timeline
5. Compare timelines

These flows are supported by the UI and API and can be automated with Playwright once browsers are installed (`npx playwright install`).

## Manual smoke test

1. Start stack with Docker Compose.
2. Register a user.
3. Create a universe.
4. Open timeline, run 10 ticks.
5. Add scheduled event and run to its tick.
6. Fork at a historical tick and simulate both timelines.
7. Compare timelines at same tick.
