# beam-contributor

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/beam-contributor` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `beam-contributor/run-01` |
| Branch | [`benchmark/beam-contributor/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/beam-contributor/run-01) |
| Analyzed commit | [`09fe83ff9724198fe3d507a5aeb0b6723ac41d1a`](https://github.com/Alexandru2984/chronos/commit/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 3 / 63 |
| Insertions / deletions | 9,562 / 1 |
| Active execution time | 1,206 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 99 |
| Tokens | input 103,505; output 61,172; reasoning 10,828; cache read 6,421,568 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830526774) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`09fe83f`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A compact implementation (about 4,000 lines of Go and SQL, 700 of frontend)
with a wide route list but thin guarantees behind it. The default tick follows
the specification, while ticks, forks and imports are not transactional,
arithmetic is unchecked, rule priorities are not applied and one job endpoint
lacks an ownership check.

## Architecture overview

`simulation` → `service` → `store`, with `httpapi/server.go` (about 1,300
lines) holding nearly all handlers. The simulation works on loosely typed maps
for rules, predicates and effects. The frontend is a few large pages.

## Feature evidence

- **Present:** authentication, universe CRUD, duplicate, archive and restore,
  factions and relationships CRUD, share grants, timelines, fork, events, jobs,
  SSE endpoint, comparison, export and import.
- **Partial:** import creates universe, factions and relationships through
  separate statements; timeline history is not restored.
- **Not found:** replay, restart recovery of jobs (disclosed).

## Simulation analysis

- [`Tick`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/simulation/engine.go#L272) applies scheduled
  events, production, consumption, shortage, population, stability,
  conditional rules and then conditional events. The reference scenario test
  passed in CI.
- **Unchecked arithmetic** throughout production, consumption and effects.
- **Floating point in predicates:** comparisons convert values to `float64`,
  and states are reloaded from untyped JSON through `float64`
  ([`StateFromMap`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/simulation/engine.go#L776)). Values
  above 2^53 lose precision, contrary to the 64-bit integer requirement.
- Conditional rules run in list order; no priority field is read.
- Technology has no effect on production; faction modifiers are copied but not
  applied in the tick.
- Events are ordered by identifier.
- Snapshots are full state per tick with a SHA-256 hash.

## Backend analysis

- **No tick transaction:** [`AdvanceOneTick`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/service/sim.go)
  updates executed events, records executions, inserts the snapshot and updates
  the timeline as separate statements, and ignores several errors. A failure in
  between can lose an event or leave the timeline inconsistent.
- **Fork** is not transactional, copies only the fork-tick snapshot and does
  not copy events.
- **Jobs:** one goroutine per job gated by a semaphore. Requests of 100 ticks
  or fewer run synchronously inside the HTTP request and create no job, so the
  active-job check does not protect concurrent synchronous advances
  ([`server.go`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/httpapi/server.go#L790)).
- Read and write timeouts are set; no graceful shutdown.

## Frontend analysis

React 19 with React Flow and Recharts in about 700 lines. TypeScript `strict`
is not enabled in any project configuration, contrary to the specification.
No theme support was found. Delete uses confirmation dialogs.

## Defensive security observations

- **Confirmed: the job progress stream endpoint performs no ownership check**
  ([`StreamJob`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/httpapi/server.go#L1019)), unlike the
  other job endpoints. The remediation is to apply the same ownership check.
- bcrypt and hashed session tokens. The session cookie is HttpOnly but its
  `Secure` attribute is hard-coded off and no SameSite value is set.
- No CSRF protection. CORS is configured with a wildcard origin together with
  the credentials flag, a misconfiguration.
- No rate limiting, no request body limit.
- Database credentials are literal values in `compose.yaml` and cannot be
  overridden. The database is not published.

## Test quality

Ten small Go tests (engine and auth helpers); several assert only direction
(for example "food increased") rather than exact values. One frontend
rendering test with no script to run it, and one Playwright spec that stops
after universe creation. No persistence, authorization, branching, job or
import tests.

## CI analysis

Backend tests and build passed. The frontend step failed with
`Missing script: "test"`; the build in the same step did not run. See
[CI results](../ci-results.md#beam-contributor).

## Deployment analysis

Three services, loopback-only port, health checks, resource limits,
multi-stage Dockerfiles. The frontend image runs as the `nginx` user. Startup
is unverified. The evaluator's documentation heuristic counts `docs/api.md`,
`docs/deployment.md` and `docs/testing.md` as missing or trivial (under 50
words).

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| `go test ./...` passes | supported (CI) |
| `npm run build` and type check pass | unverified |
| `npm run test` passes | contradicted: the committed `package.json` has no `test` script |
| All major workflows in the frontend | unverified; editors are minimal |
| Tests cover idempotency | partially_supported: one in-memory assertion inside the scheduled event test |
| Interrupted job recovery not implemented; permissive CORS | supported, disclosed |

## Strengths

- Small and easy to read; wide endpoint coverage.
- Default tick semantics are simple and match the reference scenario.

## Limitations

- No transactional integrity for simulation, fork or import.
- A confirmed cross-account access gap on job progress.
- Strict mode disabled; minimal tests.

## Evidence references

- [`backend/internal/simulation/engine.go`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/simulation/engine.go)
- [`backend/internal/service/sim.go`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/service/sim.go)
- [`backend/internal/httpapi/server.go`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/backend/internal/httpapi/server.go)

## Pending runtime checks

- Frontend build and serving.
- Concurrent advance and failure-recovery behaviour.
- Authorization checks across accounts.
- All browser workflows.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `ARCH-05.schema-constraints` | partially_passed | 3/4 constraint kinds; missing: check constraints |
| `ARCH-07.typescript-strict` | failed | strict mode is not enabled (no strict option) |
| `DEP-04.required-documents` | partially_passed | 6/9 required documents; missing: docs/api.md, docs/deployment.md, docs/testing.md |
