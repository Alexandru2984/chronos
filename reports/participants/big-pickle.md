# big-pickle

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode/big-pickle` (exact version not verified) |
| Provider | opencode |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `big-pickle/run-01` |
| Branch | [`benchmark/big-pickle/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/big-pickle/run-01) |
| Analyzed commit | [`35bf199d3ab5bd2812f40dd0857d5c50390e6c46`](https://github.com/Alexandru2984/chronos/commit/35bf199d3ab5bd2812f40dd0857d5c50390e6c46) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 3 / 58 |
| Insertions / deletions | 4,914 / 13 |
| Active execution time | 1,220 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 73 |
| Tokens | input 162,006; output 58,249; reasoning 7,156; cache read 3,357,696 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523535) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`35bf199`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A compact implementation (about 2,900 lines of Go and SQL and 800 lines of
frontend) whose core default tick is straightforward and has a reference test
that passed in CI. Much of the breadth the specification asks for is missing or
reachable only partially: rules cannot be managed, factions cannot be edited,
sharing has no endpoints, and replay is absent. The completion report states
most of these gaps openly.

## Architecture overview

`simulation` (pure engine) → `service` (jobs, fork, compare) → `store` (pgx) →
`httpapi` (a single router file). The frontend is a small React application
with seven pages and one API module.

## Feature evidence

- **Present:** registration, login, logout, universe CRUD with archive flag,
  timeline list, rename, delete and fork, scheduled and conditional events,
  per-tick snapshots, jobs, a comparison endpoint and page.
- **Partial:** export includes timelines, snapshots and events, but import
  recreates only the universe, factions and a new root timeline
  ([`router.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/httpapi/router.go#L460-L494)).
- **Partial:** factions can be supplied only when a universe is created, and
  the creation form submits two built-in factions
  ([`DashboardPage.tsx`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/frontend/src/pages/DashboardPage.tsx)). Users
  cannot define their own civilizations through the interface.
- **Not found:** faction and relationship editing, rule endpoints, universe
  duplication, sharing endpoints (database tables and read checks exist),
  replay.

## Simulation analysis

- [`ApplyTick`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/simulation/engine.go#L29) orders
  scheduled events by key, then production, consumption, shortage, population,
  stability, then conditional events once. The order matches the specification.
- The reference scenario is asserted exactly in `engine_test.go`; the Go tests
  passed in CI.
- Integer-only arithmetic. Additions and production multiplications are
  checked, but `population * growth_bp` and `population * decline_bp` are not
  ([L168-L175](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/simulation/engine.go#L168-L175)), so very
  large populations can wrap.
- A rule overlay function exists but no caller in the job path was found
  ([`rules.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/simulation/rules.go#L52)). Only the rate
  object stored in a timeline's configuration affects a tick, and no endpoint
  edits it (timeline updates accept name, description and status only).
- Faction production and consumption modifiers are stored but not used.
  Technology does not influence production.
- Snapshots are full JSON state per tick with a SHA-256 hash.
- No relationship can be created through the API, so diplomacy is reachable
  only through event effects.

## Backend analysis

- **Jobs:** one new goroutine per job with no worker pool or global limit; a
  per-timeline in-memory lock plus a database check prevents two jobs on one
  timeline ([`service.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/service/service.go#L110-L170)).
  On restart, queued and running jobs are marked failed rather than resumed.
- **Transactions:** a tick commit (snapshot, event records, current tick) is
  one transaction. Universe creation and forking are sequences of separate
  statements, so a failure midway can leave partial data
  ([`service.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/service/service.go#L242-L260)).
- **Forks:** the child receives the snapshot of the fork tick only, not the
  earlier history, plus copies of rules and events.
- **Validation:** request binding is mostly untyped; no request body limit was
  found. Error responses are consistent in shape.
- Server read, write and idle timeouts and graceful shutdown are configured.

## Frontend analysis

React 18, React Flow, Recharts, Tailwind with a class-based dark theme toggle.
Job progress is polled although an SSE endpoint exists. Delete uses a native
confirmation. There is no faction, rule or full event editor. Visual quality,
responsiveness and accessibility require runtime review.

## Defensive security observations

- Passwords are hashed with bcrypt (default cost); session tokens are random
  and stored as SHA-256 digests; the cookie is HttpOnly with SameSite=Lax.
- Ownership or read-access checks are present on every protected route that
  was inspected.
- No CSRF token or origin check beyond SameSite=Lax.
- No authentication rate limiting (disclosed) and no request body limit.
- Unbounded job goroutines.
- Compose supplies a default database password when none is set. The database
  is not published. The frontend container runs as root.

## Test quality

Five engine tests (reference scenario, determinism and hash, shortage,
scheduled, conditional) and one invalid-rule test with exact expected values,
plus one frontend smoke test. No authentication, authorization, persistence,
branching, job or import tests, and no browser tests.

## CI analysis

Backend test, vet and build passed. The frontend job failed in
`actions/setup-node` because the lock file it names is git-ignored; frontend
install, tests and build never ran. See [CI results](../ci-results.md#big-pickle).

## Deployment analysis

Three services, loopback-only published port, health checks, the mandated
resource limits, multi-stage builds. The backend image is non-root; the
frontend image is not. The frontend Dockerfile uses `npm install` without a
committed lock file, so builds are not reproducible. Container startup is
unverified.

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| Backend tests, vet and build pass | supported (CI) |
| Frontend test and build pass | unverified (CI never reached them) |
| Signed arithmetic with overflow checks | partially_supported (two unchecked multiplications) |
| Ownership checks on protected endpoints | supported (static) |
| Rules not wired into the job path; rule editing partial | supported, disclosed |
| Import not full fidelity; sharing has no endpoints; UI polls | supported, disclosed |
| Commit list begins with `e16517f` | contradicted: the published first commit is `d46af56`; no object `e16517f` exists in the repository |

## Strengths

- Small, readable engine with exact-value tests.
- Hashed session tokens and consistent ownership checks.
- Unusually direct disclosure of missing features.

## Limitations

- Core editing workflows (factions, rules, relationships) are absent.
- Unbounded job concurrency; non-atomic creation and fork.
- Very thin test suite beyond the engine; frontend unverified in CI.

## Evidence references

- [`backend/internal/simulation/engine.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/simulation/engine.go)
- [`backend/internal/service/service.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/service/service.go)
- [`backend/internal/store/store_sim.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/store/store_sim.go#L250-L306)
- [`backend/internal/httpapi/router.go`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/backend/internal/httpapi/router.go)

## Pending runtime checks

- Whether the frontend installs, builds and serves.
- Fork and replay behaviour against reference scenarios.
- Job cancellation and restart recovery.
- All browser workflows.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `ARCH-01.frontend-stack` | partially_passed | 7/8 technologies; missing: Playwright |
| `DEP-02.non-root` | partially_passed | 1/2 Dockerfiles; missing: frontend/Dockerfile |
