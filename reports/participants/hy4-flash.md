# hy4-flash

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/hy4-flash` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `hy4-flash/run-01` |
| Branch | [`benchmark/hy4-flash/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/hy4-flash/run-01) |
| Analyzed commit | [`f61870596f0de17c4b21847987f2a1719982fa79`](https://github.com/Alexandru2984/chronos/commit/f61870596f0de17c4b21847987f2a1719982fa79) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 6 / 83 |
| Insertions / deletions | 16,053 / 1 |
| Active execution time | 2,720 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 284 |
| Tokens | input 501,001; output 139,712; reasoning 24,300; cache read 35,315,456 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830536482) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`f618705`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A well-structured implementation with careful saturating arithmetic, state-held
idempotency, transactional ticks and forks, and good tests. Its Compose
deployment has **two independent defects** visible statically: the proxy
configuration file is invalid where it is installed, and behind that proxy the
origin check would reject browser writes. No API exposes replay.

## Architecture overview

`sim` (pure) → `store` → `jobs` (manager and SSE hub) → `api`, with a separate
comparison package and one SQL migration.

## Feature evidence

- **Present:** authentication with profile and password change, universe CRUD,
  duplicate, archive, shares, export/import, timelines, per-timeline rules,
  fork, events, executions, jobs with SSE and cancel, comparison, theme.
- **Design choice:** factions and relationships are edited through the
  universe blueprint, only while the root timeline is at tick 0 (disclosed).
- **Not found:** a replay endpoint. A `Replay` function exists in the engine
  and is used only by a test.

## Simulation analysis

- [`Step`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/sim/engine.go): scheduled events by
  identifier, production and consumption with modifiers, population and
  stability, then conditional events followed by conditional rules in priority
  order.
- Saturating arithmetic through `big.Int`.
- Technology bonuses are configurable and default to zero, so the default
  behaviour matches the specification.
- Executed one-time events are recorded inside the state itself, so forks and
  replays inherit idempotency naturally.
- Predicates are declarative and integer-only; the random state is explicit.

## Backend analysis

- Tick commit and fork are transactional; fork copies the snapshot, rules and
  events in one transaction.
- One active job per timeline is enforced by a partial unique index.
- The worker limit is a semaphore acquired inside the submit request, so a
  request blocks while all workers are busy
  ([`manager.go`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/jobs/manager.go)).
- Queued and running jobs are marked failed after restart.

## Frontend analysis

About 3,600 lines: React 19, strict TypeScript, pages for dashboard, wizard,
universe, timeline, comparison and settings, expression editor, theme context,
several component tests.

## Defensive security observations

- bcrypt; hashed session tokens; HttpOnly SameSite=Strict cookie; custom
  request header plus origin check for writes; login throttling; body limit.
- Ownership checked centrally; job cancellation requires ownership.
- Compose supplies a default database password; the database is not published.

## Test quality

Engine and API integration tests with named behaviours (authorization, CSRF,
replay at engine level, idempotency, branching, job rejection, SSE, import,
zero-denominator comparison), several Vitest files and two Playwright
workflows. API tests call the server directly, which does not reproduce the
proxy's `Host` handling.

## CI analysis

Backend and frontend jobs passed. The browser job could not reach the
application: connection refused. See [CI results](../ci-results.md#hy4-flash).

## Deployment analysis

1. **Proxy configuration (inferred, high confidence).**
   [`frontend/nginx.conf`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/frontend/nginx.conf) is a complete main
   configuration (`pid`, `events`, `http`) but the Dockerfile copies it to
   `/etc/nginx/conf.d/default.conf`
   ([`Dockerfile`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/frontend/Dockerfile#L14)), where those directives are
   not allowed.
2. **Latent origin mismatch.** The proxy sets `Host $host`, which drops the
   port. [`sameOrigin`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/api/server.go#L197) compares the
   origin's `host:port` with that value and the CORS allow-list is empty by
   default, so browser writes on port 8080 would be refused even after the
   first defect is fixed.

Otherwise the deployment definition is complete: loopback publishing, non-root
images, health checks, limits and automatic migrations.

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| Go tests and build pass | supported (CI) |
| Frontend type check, tests and build pass | supported (CI) |
| Playwright 2/2 pass | unverified locally; failed to start against Compose in CI |
| Single nginx entry point | contradicted (see deployment analysis) |
| Deterministic replay | partially_supported: engine function, no API |
| Restart recovery | partially_supported: jobs are failed, not resumed |
| CI runs Playwright against Compose | supported, and it failed |
| Docker unavailable locally | supported, disclosed |

## Strengths

- Sound engine design with idempotency carried in state.
- Database-enforced job exclusivity and good authorization structure.

## Limitations

- The shipped stack would not start, and needs a second fix to accept writes.
- No replay endpoint.

## Evidence references

- [`backend/internal/sim/engine.go`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/sim/engine.go)
- [`backend/internal/store/timelines.go`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/store/timelines.go)
- [`backend/internal/api/server.go`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/backend/internal/api/server.go#L172-L200)

## Pending runtime checks

- Confirm both deployment defects.
- Reference scenarios, branching and idempotency through the API.
- Behaviour when job submissions exceed worker capacity.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

All 26 static checks passed their heuristic.
