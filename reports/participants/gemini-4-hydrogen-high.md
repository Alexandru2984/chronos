# gemini-4-hydrogen-high

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `agy/gemini-4-hydrogen-high` (exact version not verified) |
| Provider | agy |
| Harness | Interactive AGY CLI session |
| Reasoning configuration | high (from the participant label; not independently verified) |
| Run identifier | `gemini-4-hydrogen-high/run-01` |
| Branch | [`benchmark/gemini-4-hydrogen-high/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-hydrogen-high/run-01) |
| Analyzed commit | [`0fe9f982c727d513a9d0f586652c7294f6aff7b7`](https://github.com/Alexandru2984/chronos/commit/0fe9f982c727d513a9d0f586652c7294f6aff7b7) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 5 / 77 |
| Insertions / deletions | 18,668 / 1 |
| Active execution time | not available |
| Provider waiting (actual / requested) | not available |
| Completion status | not available |
| Model turns | not available |
| Tokens | not available |
| Monetary cost | not available |
| CI | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830543351) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`0fe9f98`).
- Source was read from Git-tracked files of that commit.
- No telemetry for the successful interactive session was preserved. The saved AGY runner state records an earlier launch that was blocked on a permission prompt after a few seconds; it is not the run that produced this code.
- Completion report: none was preserved for this session, so agent claims are not assessed.

## Summary

A complete implementation with a self-contained simulation state, checked
integer arithmetic that reports overflow as an error, locked per-tick
transactions, replay with verification and CSRF protection. The main static
concern is the synchronous simulation path, which can race with the background
worker. CI passed without starting the stack or running the browser test.

## Architecture overview

`sim` (pure; the state carries configuration, rules, events and fired keys) →
`store` → `worker` and `api`. One SQL migration. Factions, relationships, rules
and events are stored per timeline.

## Feature evidence

- **Present:** authentication with profile update, universe CRUD, duplicate,
  per-user sharing with revocation, import/export with validator, timelines,
  fork, replay, per-timeline faction, relationship and rule upsert and delete,
  events, jobs with SSE and cancel, comparison, theme.
- **Partial:** events can be created and listed; no edit or delete route was
  found.

## Simulation analysis

- [`Step`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/sim/engine.go): scheduled events by key,
  per-faction rule-adjusted configuration evaluated on one pre-production
  state, production with faction and technology scaling, consumption,
  population, stability, then conditional events matched against one snapshot
  before any is applied.
- `SafeAdd`, `SafeMul` and `MulDivFloor` return errors on overflow instead of
  wrapping.
- Fired one-time event keys are part of the state.
- Fork restores factions, relationships and rules from the fork-tick snapshot,
  copies events with their status at that tick, and writes one base snapshot
  for the child in one transaction.
- Editing factions after tick 0 changes the live tables but not earlier
  snapshots, so replay from the base tick can then report a mismatch.

## Backend analysis

- [`ExecuteSingleTickTx`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/store/jobs.go) locks the timeline row
  and writes state, events and snapshot in one transaction.
- A partial unique index enforces one active job per timeline; queued jobs are
  claimed with `SKIP LOCKED`; running jobs are re-queued after restart and
  resume from their completed count.
- **Synchronous path (potential weakness):**
  [`Simulate`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/api/sim_handlers.go) with `sync` creates a
  `queued` job and then marks it `running` without a condition. The polling
  worker can claim it in between, which would execute the requested ticks
  twice. The same path uses the request context to close the job, so a
  disconnect could leave it `running` until restart.

## Frontend analysis

About 4,600 lines: dashboard, creation, a tabbed workspace, comparison, import
and settings pages, condition builder, React Flow graph, Recharts, theme.
Strict TypeScript. One component test file. Visual and accessibility quality
require runtime review.

## Defensive security observations

- bcrypt (cost 12); session cookie with CSRF token compared in constant time;
  CORS allow-list with same-origin check that preserves the port; security
  headers; request size limit.
- Ownership is enforced inside store functions, which receive the user
  identifier.
- No authentication rate limiting was found.
- Compose supplies a default database password; the database is not published.

## Test quality

Engine tests for the reference scenario, determinism, shortage, overflow,
rules and idempotency; export validation; one end-to-end API test covering
auth, sharing, branching, replay and jobs; one Playwright scenario and one UI
test file. Breadth per area is modest.

## CI analysis

Success: backend build and race-enabled tests with PostgreSQL, frontend type
check, tests and build, Compose validation. Images are not built, the stack is
not started and Playwright is not run. See [CI results](../ci-results.md).

## Deployment analysis

Multi-stage images, loopback publishing, health and readiness checks, limits,
automatic migrations. The proxy forwards the full `Host`. Runtime behaviour is
unverified.

## Agent claims versus evidence

Not assessed: this was an interactive session and no final completion report was
preserved. Saved runner state for this participant describes an earlier failed
launch (see [methodology](../methodology.md)).

## Strengths

- Explicit overflow errors and a self-describing state.
- Transactional ticks and forks; resumable jobs; replay verification.

## Limitations

- Possible double execution on the synchronous path.
- No event editing; no rate limiting; modest test breadth.

## Evidence references

- [`backend/internal/sim/engine.go`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/sim/engine.go)
- [`backend/internal/worker/runner.go`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/worker/runner.go)
- [`backend/internal/store/timeline.go`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/store/timeline.go)
- [`backend/internal/api/sim_handlers.go`](https://github.com/Alexandru2984/chronos/blob/0fe9f982c727d513a9d0f586652c7294f6aff7b7/backend/internal/api/sim_handlers.go)

## Pending runtime checks

- Synchronous simulation under load and client disconnect.
- Replay after mid-run edits.
- Reference scenarios, Compose startup and browser workflow.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

All 26 static checks passed their heuristic.
