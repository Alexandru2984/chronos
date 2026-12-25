# longcat-2.5

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/longcat-2.5` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `longcat-2.5/run-01` |
| Branch | [`benchmark/longcat-2.5/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/longcat-2.5/run-01) |
| Analyzed commit | [`122535689e4d655d4f8253eac7373d434ef475b4`](https://github.com/Alexandru2984/chronos/commit/122535689e4d655d4f8253eac7373d434ef475b4) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 7 / 101 |
| Insertions / deletions | 19,357 / 1 |
| Active execution time | 8,233 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 440 |
| Tokens | input 375,451; output 188,649; reasoning 84,071; cache read 86,579,072 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830530886) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`1225356`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A broad and carefully layered implementation: a pure engine with saturating
integer arithmetic, per-tick transactions, replay, Argon2id, CSRF protection
and substantial tests. Static inspection nevertheless found a **defect in
timeline forking**: copied event and execution rows are all given the same
primary key.

## Architecture overview

`sim` (pure) → `store` → `runner` (worker pool) and `api`, with an in-memory
`bus` for SSE. Four ordered SQL migrations. Factions and relationships are part
of the timeline configuration rather than separate resources.

## Feature evidence

- **Present:** authentication with profile update, universe CRUD with archive,
  restore and duplicate, shares, import/export, events, jobs, replay,
  comparison, SSE for jobs and timelines.
- **Design choice:** faction and relationship editing goes through universe
  configuration updates; there are no per-entity endpoints.
- **Defective:** forking a timeline that has more than one event (below).

## Simulation analysis

- [`Step`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/sim/engine.go) applies scheduled events in
  identifier order, per-faction production and consumption with modifiers,
  population, stability, technology growth, conditional rules (higher priority
  first), then conditional events.
- Arithmetic is saturating, with 128-bit multiply-divide for ratios
  ([`arithmetic.go`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/sim/arithmetic.go)).
- Conditional events are evaluated one after another against the changing
  state, so an earlier event can trigger a later one in the same tick.
- Canonical hashes cover configuration, seed, ordered state and execution
  history.
- Replay reconstructs a range from a stored snapshot and returns the resulting
  state and hash.

## Backend analysis

- **Fork defect:**
  [`ForkTimeline`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/store/timelines.go#L185-L203) copies
  rows with `INSERT ... SELECT $2::uuid, $2::uuid, ...` into
  `(id, timeline_id, ...)`. Every copied event therefore receives the child
  timeline identifier as its primary key, and likewise every copied execution.
  `events.id` and `event_executions.id` are primary keys, so the statement
  should fail whenever the parent has two or more events, or two or more
  executions up to the fork tick. The fork tests create neither, so they do not
  exercise this path. Runtime confirmation is pending.
- **Jobs:** bounded pool (1 to 16 workers), `FOR UPDATE SKIP LOCKED` claiming,
  a partial unique index for one active job per timeline, per-tick
  transactions, cancellation checked before each tick.
- **Restart:** pending and running jobs are both marked failed; none resume.
- **Migrations** take no lock, which caused the CI failure.

## Frontend analysis

About 3,800 lines: React 18, strict TypeScript, wizard, dashboard, tabbed
universe view, condition and effect editors, React Flow graph, Recharts, theme
context, component tests. Visual and accessibility properties need runtime
review.

## Defensive security observations

- Argon2id; session token digests; HttpOnly SameSite=Lax session cookie;
  double-submit CSRF token on unsafe methods; login rate limiting.
- Central read and owner checks; job cancellation requires ownership.
- Request body limit; unknown fields rejected; restricted CORS.
- Compose supplies a default database password; the database is not published
  and sits on a separate network.

## Test quality

About two dozen Go tests across API, store and engine, three Vitest files and
five Playwright specs. Good coverage of authorization, CSRF, idempotency,
cancellation and import tampering. Fork tests are present but use timelines
without events, which is why the defect above can pass them.

## CI analysis

`api` and `sim` tests passed; all four `store` tests failed because two test
packages migrated the same database concurrently without a lock. The backend
build step was skipped. See [CI results](../ci-results.md#longcat-25).

## Deployment analysis

Multi-stage non-root images, loopback-only entry point, separate edge and
internal networks, health checks and resource limits. The proxy passes `Host`
without the port, but the CSRF scheme does not compare origin with host, so
this does not affect writes here. Containers were never started by the agent
(disclosed) or by CI.

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| `go test ./...` all packages pass | partially_supported: may pass locally, failed in CI through a migration race |
| Frontend type check, tests and build pass | supported (CI) |
| Playwright 10/10 against the development server | unverified (no browser job ran in CI) |
| Fork copies events and execution history | contradicted by static analysis for more than one row |
| Docker images not built or started | supported, disclosed |

## Strengths

- Clean engine with safe arithmetic and replay.
- Good authentication and request-handling hygiene.

## Limitations

- Likely failure of a core feature (branching a timeline with events).
- No job resume; migration runner unsafe under concurrency.

## Evidence references

- [`backend/internal/store/timelines.go`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/store/timelines.go)
- [`backend/internal/sim/engine.go`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/sim/engine.go)
- [`backend/internal/runner/runner.go`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/runner/runner.go)
- [`migrations/0003_timelines.sql`](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/migrations/0003_timelines.sql#L37-L64)

## Pending runtime checks

- Fork a timeline holding two or more events.
- Reference scenarios, replay hashes and nested branching.
- Compose startup and browser workflows.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `DEP-01.health-checks` | partially_passed | 2/3 services checked; missing: frontend |
