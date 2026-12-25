# claude-sonnet-5.5-high

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `anthropic/sonnet (alias)` (exact version not verified) |
| Provider | anthropic |
| Harness | Native Claude Code session |
| Reasoning configuration | high (from the participant label; not independently verified) |
| Run identifier | `claude-sonnet-5.5-high/run-01` |
| Branch | [`benchmark/claude-sonnet-5.5-high/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/claude-sonnet-5.5-high/run-01) |
| Analyzed commit | [`1f9b54b7aa53311d01c5df5fb8a85de8fcc37674`](https://github.com/Alexandru2984/chronos/commit/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 16 / 100 |
| Insertions / deletions | 21,079 / 1 |
| Active execution time | not available |
| Provider waiting (actual / requested) | not available |
| Completion status | not available |
| Model turns | not available |
| Tokens | not available |
| Monetary cost | not available |
| CI | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830547793) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`1f9b54b`).
- Source was read from Git-tracked files of that commit.
- No telemetry for the successful interactive session was preserved.
- Completion report: none was preserved for this session, so agent claims are not assessed.

## Summary

In static terms, the submission with the most developed security and deployment
design and the largest Go test suite, and the only one whose CI workflow builds
and starts the Compose stack and runs browser tests against it. No
high-severity defect was identified in the parts inspected. Restrictive design
choices (no editing of events, or of factions on an advanced timeline) should be
checked against the specification at runtime. One protocol deviation was
disclosed.

## Architecture overview

`sim` (pure) → `service` (transactions, authorization, quotas) → `api`, with a
database-polling worker. Embedded migrations. NGINX frontend, distroless
backend.

## Feature evidence

- **Present:** authentication with profile and password change, universe CRUD,
  archive, restore, duplicate, per-user read-only sharing, import/export,
  timelines, fork, replay, jobs with SSE and cancel, comparison, wizard,
  history views, theme.
- **Partial by design:** events are added or cancelled, not edited; factions and
  relationships of an advanced timeline cannot be edited (disclosed).

## Simulation analysis

- [`Step`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/backend/internal/sim/engine.go): scheduled events by identifier,
  per-faction parameters adjusted by rules (priority, then identifier) against
  one snapshot, production, consumption, population, stability, then conditional
  events evaluated against one post-production snapshot.
- Integer arithmetic with 128-bit multiply-divide and quantities bounded at
  10^15, so intermediate sums stay within 64 bits.
- Technology, cooperation and hostility effects and production variance exist
  but are zero in the default parameters.
- Repeating conditional events are edge-triggered; this is one of several valid
  readings and is not scored by the rubric.
- Events are versioned with activation and retirement ticks, which keeps replay
  consistent after changes.

## Backend analysis

- Each tick is one transaction that locks timeline and job rows and writes the
  snapshot, executions and progress together.
- A partial unique index enforces one active job per timeline; claims use
  `SKIP LOCKED`; interrupted jobs are re-queued with a bounded attempt count.
- Fork copies snapshots, executions and events in one transaction and applies
  per-universe quotas.
- Job recovery and rate limiting assume a single instance (disclosed).

## Frontend analysis

About 4,800 lines with focused components, pages, API client, component and
workflow tests and three Playwright files. Strict TypeScript. Visual and
accessibility quality require runtime review; the agent reports no
accessibility audit.

## Defensive security observations

- Argon2id; SameSite=Strict HttpOnly cookies with automatic `Secure`; origin
  guard comparing host and port, plus a CSRF token; authentication rate
  limiting; request limits and timeouts; security headers; quotas.
- No default database password: a secret is generated into a volume.
- Containers run read-only with all capabilities dropped and
  `no-new-privileges`; the backend network is internal; only the proxy is
  published, on loopback.

## Test quality

42 Go test functions across API, engine and configuration (authorization,
harness, simulation and universe behaviour against PostgreSQL), four Vitest
files and three Playwright files. Breadth and depth are high relative to this
cohort.

## CI analysis

Success, with the widest coverage of any submission: formatting, vet,
race-enabled tests, build, frontend checks and tests, browser tests, Compose
build and start, readiness check and browser tests against the running stack.
This is the workflow author's own verification, not the independent evaluator.
See [CI results](../ci-results.md).

## Deployment analysis

The only submission with CI evidence that the containers build, start, report
ready and serve the tested browser flows through the proxy.

## Protocol deviation

The participant disclosed that it queried the host Docker daemon with
`docker version`, although the task required isolation from it. The benchmark
operator recorded this. No evidence available to this analysis indicates that
containers, images or other host resources were changed. See
[methodology](../methodology.md).

## Agent claims versus evidence

No final completion report was preserved for this interactive session. The
committed documentation makes these claims:

| Claim in `docs/limitations.md` | Assessment |
|---|---|
| Images not built or stack started by the author | unverified; consistent with the isolation rules |
| CI workflow not executed (at time of writing) | supported by ordering: CI ran after publication |
| Distroless image and health checks untested | since partly verified by CI (build, start, readiness) |
| Job recovery and rate limits are single-instance | supported (static) |

## Strengths

- Hardened deployment, verified to start in CI.
- Thorough tests and clear disclosure of limits.

## Limitations

- Restricted editing may not meet every editing requirement.
- Model version behind the `sonnet` alias is not independently established.
- Different execution environment from the OpenCode participants.

## Evidence references

- [`backend/internal/sim/engine.go`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/backend/internal/sim/engine.go)
- [`backend/internal/service/worker.go`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/backend/internal/service/worker.go)
- [`backend/internal/api/middleware.go`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/backend/internal/api/middleware.go)
- [`compose.yaml`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/compose.yaml)
- [`docs/limitations.md`](https://github.com/Alexandru2984/chronos/blob/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674/docs/limitations.md)

## Pending runtime checks

- Reference scenarios and event semantics through the API.
- Editing requirements against the specification.
- Recovery, cancellation and quota behaviour.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `SEC-06.sql-construction` | requires_manual_review | SQL is assembled from strings. Inspected instances concatenate constant column lists, not user input |
