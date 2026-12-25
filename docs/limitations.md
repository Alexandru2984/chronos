# Limitations

## Functional limitations

- The web UI provides a simplified event editor (single-effect events). The API supports multi-effect events.
- Conditional rules are editable in the UI as JSON (advanced) rather than a full visual rule builder.
- Timeline rename/archive is supported by API; the UI focuses on core simulation/fork/compare flows.
- Universe sharing has API support; the UI does not include a full sharing management panel.
- Universe import/export is available from the dashboard (export/import JSON) but there is no dedicated merge/diff UI.
- Comparison is based on selected/current tick snapshots and aggregated faction metrics, not a full diff of every event execution detail.

## Testing limitations

- Backend tests focus on the deterministic simulation engine, validation, and auth utilities. Full HTTP+PostgreSQL integration tests (authorization across DB, concurrent job rejection, cancellation/restart with real DB) were not executed in this environment because no PostgreSQL/Docker runtime was available.
- Playwright end-to-end test is provided (`frontend/e2e/chronos.spec.ts`) but was not executed in this environment (browser binaries/deps not installed).

## Operational limitations

- No rate limiting or CSRF token middleware is implemented (see security notes).
- No email verification/password reset flow.
- Session cookie `Secure` is not forced by backend; deploy behind HTTPS in production and set secure cookie policy accordingly.
- SSE job stream is supported; the UI uses polling for job status and can be extended to consume SSE directly.
- The simulation worker runs in-process; for horizontal scaling a shared queue/lease mechanism would be needed.

## Performance limitations

- Snapshot listing returns full state by default (can be disabled with `include_state=false`).
- No pagination UI for very large snapshot/event histories.
- Charts aggregate totals across factions for simplicity.
