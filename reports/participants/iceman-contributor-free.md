# iceman-contributor-free

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/iceman-contributor-free` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `iceman-contributor-free/run-01` |
| Branch | [`benchmark/iceman-contributor-free/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/iceman-contributor-free/run-01) |
| Analyzed commit | [`728c6d58e8638c3ea41a627d688594fdb8628293`](https://github.com/Alexandru2984/chronos/commit/728c6d58e8638c3ea41a627d688594fdb8628293) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 5 / 70 |
| Insertions / deletions | 10,699 / 11 |
| Active execution time | 1,628 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 111 |
| Tokens | input 131,893; output 73,373; reasoning 13,129; cache read 7,219,712 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523567) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`728c6d5`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A broad, compact implementation (about 3,300 lines of Go and SQL, 1,100 of
frontend) that covers most API features, including sharing, duplication and a
full-history import. Its Go tests passed in CI. The main static concerns are
unchecked arithmetic, a restart-recovery path that would repeat ticks, a
race when creating jobs, and a lock file that prevents a clean frontend
install.

## Architecture overview

`simulation` (pure) → `worker` (bounded job pool) → `store` (pgx) with
`httpapi` handlers that also contain import, export and comparison logic.

## Feature evidence

- **Present:** authentication, universe CRUD, duplicate, sharing by email,
  timelines and forks, events, snapshots, jobs, SSE endpoint, comparison,
  export and transactional import of timelines, snapshots and events
  ([`handlers4.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/httpapi/handlers4.go)).
- **Partial:** conditional rules are edited as raw JSON; factions and
  relationships are edited inside the universe's initial-state document; the
  event form creates a single effect (all disclosed).
- **Partial:** replay exists only as an engine test; no replay endpoint was
  found.

## Simulation analysis

- [`StepWithConditionalRules`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation/engine.go#L16)
  applies scheduled events for the tick being produced, then conditional rule
  overrides, production, consumption, shortage, population, stability and one
  pass of conditional events. The reference scenario is asserted in tests that
  passed in CI.
- Same-tick events are ordered by priority and then by database-generated UUID
  ([`engine.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation/engine.go#L16)). The order is
  stable within one database, but two identical universes can receive different
  identifiers and therefore different orders when effects do not commute (for
  example `set` and `add`).
- **No overflow protection.** Production multiplication
  ([`mulRate`/`floorMul`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation/engine.go#L188-L222))
  and event effects
  ([`applyOp`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation/effects.go#L76)) use unchecked
  `int64` arithmetic; wrapped results are then clamped, which can silently turn
  an overflow into zero.
- Every conditional event is marked executed after it first fires, so
  repeating conditional events are not possible
  ([`markExecuted`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation/engine.go#L170)). The
  rubric does not score repetition.
- Technology affects production only through one global rule modifier;
  faction technology level has no effect.
- Snapshots are full state per tick with SHA-256 of a sorted JSON form.

## Backend analysis

- **Jobs:** fixed pool of workers fed by a channel; progress is published to
  SSE subscribers.
- **Restart recovery defect (static):**
  [`recover`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/worker/worker.go#L68) resets
  `completed_ticks` to zero and re-queues the job, and the run loop then
  executes the full requested tick count again
  ([L176](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/worker/worker.go#L176)). A job interrupted after
  *k* ticks would advance the timeline by *k* more ticks than requested.
- **Conflict control:** an existence query followed by an insert
  ([`handlers2.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/httpapi/handlers2.go#L142-L146)) with
  no lock or unique index, so two concurrent requests can both be accepted.
- **Transactions:** tick commit, fork and import are transactional. Tick commit
  inserts snapshots with `ON CONFLICT DO NOTHING` and has no expected-tick
  check.

## Frontend analysis

React 19 with strict TypeScript, React Flow, Recharts, Tailwind, dark and light
themes. Seven pages; the universe and timeline pages hold most of the logic.
Delete uses a confirmation. Visual quality, responsiveness and accessibility
require runtime review.

## Defensive security observations

- bcrypt password hashing; random session tokens stored hashed; ownership and
  read-share checks centralised in two helpers.
- The session cookie's `Secure` attribute is hard-coded to false
  ([`api.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/httpapi/api.go#L132-L136)) and cannot be
  enabled by configuration.
- The CORS allow-list uses prefix matching for local origins while allowing
  credentials
  ([`main.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/cmd/server/main.go#L65)); exact matching is the
  appropriate control.
- No CSRF token (disclosed), no authentication rate limiting (disclosed), no
  request body limit found.
- Login and registration also return the session token in the response body,
  which widens its exposure compared with an HttpOnly cookie alone.
- Compose supplies a default database password; the database is not published.

## Test quality

Eighteen Go tests covering the reference scenario, determinism, shortage,
events, idempotency, replay, branch isolation, bounds, hashing, password
hashing and input validation. The names are broad but the suite has no
database, so persistence-level idempotency, isolation, authorization, job
conflict and cancellation are not tested (disclosed). One frontend smoke test
and one Playwright spec that CI does not run.

## CI analysis

Backend vet, test and build passed. `npm ci` failed because the lock file lacks
`@playwright/test`; type check, tests and build were skipped. See
[CI results](../ci-results.md#iceman-contributor-free).

## Deployment analysis

Loopback-only single entry point, health checks, mandated limits, multi-stage
Dockerfiles with non-root runtimes. The frontend Dockerfile runs `npm ci`
against the same out-of-sync lock file, so `docker compose up --build` is
expected to fail (inferred; not built).

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| Backend tests, vet and build pass | supported (CI) |
| Frontend tests, type check and build pass | partially_supported: reported locally, but a clean install fails in CI |
| Reference scenario passes exactly | supported (CI-run test) |
| Bounded workers, cancellation | supported (static) |
| Startup recovery of interrupted jobs | partially_supported: jobs are re-queued but would repeat committed ticks |
| Concurrent active jobs rejected | partially_supported: not safe under concurrent requests |
| Deterministic ordering | partially_supported: identifiers are random per database |
| No DB integration tests, no CSRF or rate limiting, Docker not run | supported, disclosed |

## Strengths

- Wide feature surface in little code.
- Full-history, transactional import with structural validation.
- Fork and tick commit are transactional.

## Limitations

- No replay endpoint; replay determinism is only exercised by an engine test.
- Recovery and job-conflict defects.
- Unchecked arithmetic.
- Not buildable from a clean checkout on the frontend side.

## Evidence references

- [`backend/internal/simulation`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/simulation)
- [`backend/internal/worker/worker.go`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/worker/worker.go)
- [`backend/internal/store`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/store)
- [`backend/internal/httpapi`](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/backend/internal/httpapi)

## Pending runtime checks

- Restart recovery and concurrent advance behaviour.
- Overflow boundary scenarios.
- Container build after lock file state.
- All browser workflows.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

All 26 static checks passed their heuristic.
