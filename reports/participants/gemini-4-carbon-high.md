# gemini-4-carbon-high

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `agy/gemini-4-carbon-high` (exact version not verified) |
| Provider | agy |
| Harness | Interactive AGY CLI session |
| Reasoning configuration | high (from the participant label; not independently verified) |
| Run identifier | `gemini-4-carbon-high/run-01` |
| Branch | [`benchmark/gemini-4-carbon-high/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-carbon-high/run-01) |
| Analyzed commit | [`5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99`](https://github.com/Alexandru2984/chronos/commit/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 7 / 82 |
| Insertions / deletions | 23,141 / 1 |
| Active execution time | not available |
| Provider waiting (actual / requested) | not available |
| Completion status | not available |
| Model turns | not available |
| Tokens | not available |
| Monetary cost | not available |
| CI | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830550182) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`5df6d53`).
- Source was read from Git-tracked files of that commit.
- No telemetry for the successful interactive session was preserved.
- Completion report: none was preserved for this session, so agent claims are not assessed.

## Summary

A complete implementation with a clean engine, full-fidelity transactional
forks, restart recovery, session-bound CSRF tokens and replay. No high-severity
defect was identified in the parts inspected. The main caveats are that most
API tests run against a 1,300-line in-memory store rather than PostgreSQL, and
that CI passed without building containers or a proxy.

## Architecture overview

`domain` → `engine` (pure) → `store` interface with `postgres` and in-memory
`teststore` implementations → `jobs` and `api`, plus `imex` and `compare`
packages. Embedded migrations.

## Feature evidence

- **Present:** authentication with profile and password change, universe CRUD,
  duplicate, per-user and optional public read-only sharing, import/export,
  timelines, fork (with rule overrides and extra events), replay, events, jobs
  with SSE and cancel, comparison, wizard, theme.
- **Partial:** factions and relationships are edited by replacing the universe's
  initial configuration, which only refreshes timelines still at tick 0; events
  can be created and deleted but not edited.

## Simulation analysis

- [`StepTick`](https://github.com/Alexandru2984/chronos/blob/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99/backend/internal/engine/step.go): scheduled events by
  identifier, per-faction rules evaluated on one pre-production state,
  production, consumption, population, stability, then conditional events
  matched against one post-stability snapshot.
- Saturating arithmetic with `big.Int` for ratios.
- Executed event identifiers are part of the state.
- Extensions beyond the specification, such as seeded event variance and
  materials consumption, default to off in the parts inspected.
- Fork copies rules, snapshots up to the fork tick, events and execution
  history in one transaction.

## Backend analysis

- Tick commit locks the job and timeline rows.
- A partial unique index enforces one active job per timeline; a per-timeline
  mutex guards execution in process.
- Restart recovery re-queues unfinished jobs from the committed tick.
- Authorization is applied inside store operations.

## Frontend analysis

About 6,400 lines: wizard, dashboard, workspace with editor panels, fork modal,
comparison, settings, React Flow graph, Recharts, theme. Strict TypeScript.
Visual and accessibility quality require runtime review.

## Defensive security observations

- bcrypt (default cost); hashed session tokens; SameSite=Lax HttpOnly session
  cookie; HMAC CSRF token bound to the session; request size limit.
- Public sharing lets any authenticated user read a universe whose owner
  enables it.
- Compose supplies built-in defaults for both the database password and the
  CSRF secret. The token also depends on the session, which limits the impact,
  but deployments should set their own value.
- No authentication rate limiting was found.

## Test quality

Named engine tests for the reference scenario, ordering, shortage, boundaries,
rules and idempotency; four broad API tests covering authorization, branching,
replay, jobs, SSE and recovery, run on the in-memory store; one PostgreSQL
integration test that skips without a database; export validation, a Vitest
file and two Playwright scenarios. The SQL paths have comparatively little
direct coverage.

## CI analysis

Success: race-enabled tests with PostgreSQL, build, frontend type check, tests
and build, Compose validation, and Playwright against the Go server serving the
built frontend. The NGINX proxy and container images are not exercised. See
[CI results](../ci-results.md).

## Deployment analysis

Multi-stage images, loopback publishing, health and readiness checks, resource
limits, automatic migrations. Runtime behaviour of the Compose stack is
unverified.

## Agent claims versus evidence

Not assessed: this was an interactive session and no final completion report was
preserved.

## Strengths

- Complete fork semantics and recovery design.
- Browser tests executed in CI.

## Limitations

- PostgreSQL store under-tested relative to the in-memory double.
- No event editing or rate limiting; default CSRF secret in Compose.

## Evidence references

- [`backend/internal/engine/step.go`](https://github.com/Alexandru2984/chronos/blob/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99/backend/internal/engine/step.go)
- [`backend/internal/store/postgres/postgres_timelines.go`](https://github.com/Alexandru2984/chronos/blob/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99/backend/internal/store/postgres/postgres_timelines.go)
- [`backend/internal/jobs/runner.go`](https://github.com/Alexandru2984/chronos/blob/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99/backend/internal/jobs/runner.go)
- [`compose.yaml`](https://github.com/Alexandru2984/chronos/blob/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99/compose.yaml)

## Pending runtime checks

- Behaviour parity between the PostgreSQL and in-memory stores.
- Reference scenarios, branching and recovery against a real database.
- Compose startup through NGINX.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `SEC-06.sql-construction` | requires_manual_review | SQL is assembled from strings. Inspected instances concatenate constant column lists, not user input |
