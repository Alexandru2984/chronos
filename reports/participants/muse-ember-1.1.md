# muse-ember-1.1

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/muse-ember-1.1` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `muse-ember-1.1/run-01` |
| Branch | [`benchmark/muse-ember-1.1/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/muse-ember-1.1/run-01) |
| Analyzed commit | [`8d69feaa375642ae49521f6e9891dcd12cb11cd4`](https://github.com/Alexandru2984/chronos/commit/8d69feaa375642ae49521f6e9891dcd12cb11cd4) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 5 / 45 |
| Insertions / deletions | 14,683 / 1 |
| Active execution time | 10,801 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | timeout |
| Model turns | 160 |
| Tokens | input 187,957; output 107,488; reasoning 13,381; cache read 17,946,368 |
| Monetary cost | not available |
| CI | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830533740) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`8d69fea`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

A complete-looking backend with safe arithmetic, queued-job recovery and a
passing CI run, delivered when the active time limit was reached. Two
correctness gaps stand out in static analysis: **forks do not inherit event
execution history**, and the one-active-job rule is not enforced by the
database.

## Architecture overview

`sim` (pure) → `store` (persistence, worker) → `api` (three files). One SQL
migration. The frontend is essentially a single file of about 2,200 lines
(`App.tsx`).

## Feature evidence

- **Present:** authentication with profile and password change, universe CRUD
  and duplicate, factions and relationships, shares, timelines, fork, replay,
  events, executions, jobs with SSE and cancel, comparison, export/import.
- **Partial:** events are one-time only; no repeating schedule.
- **Invalid artifact:** the served `openapi.yaml` does not parse as YAML.

## Simulation analysis

- [`Step`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/internal/sim/engine.go): scheduled events ordered by
  priority then identifier, conditional rules applied as rate modifiers,
  production, consumption, population, stability, technology, then conditional
  events.
- Saturating addition and `big.Int` intermediate multiplication; integer
  predicates.
- Conditional events are evaluated sequentially against the changing state.
- **Fork idempotency gap:**
  [`ForkTimeline`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/internal/store/store.go) copies the snapshot and
  event definitions (with new identifiers) but no `event_executions` rows. A
  one-time conditional event that already fired in the parent is therefore
  eligible to fire again in the child. Scheduled events are protected by their
  tick guard. The agent's report notes that forks copy definitions but not this
  consequence.
- Because copied events get new identifiers, ties between equal-priority events
  may be ordered differently in a child than in its parent.

## Backend analysis

- Fork and tick commit run in transactions.
- Jobs are claimed with `SKIP LOCKED`; after restart, running jobs are
  re-queued and resume from the latest snapshot.
- **Job exclusivity** is a check followed by an insert, with no unique
  constraint on the `jobs` table, so concurrent requests could create two
  active jobs for one timeline.
- Replay uses current event and rule definitions (disclosed).

## Frontend analysis

About 2,600 lines, strict TypeScript, React Flow, Recharts, SSE, theme support.
Concentrating nearly all views in one component file limits maintainability
and testability. Accessibility and responsiveness need runtime review.

## Defensive security observations

- bcrypt (cost 12), hashed session tokens, HttpOnly SameSite=Lax cookie with
  configurable `Secure`.
- Origin hostname check on state-changing requests; security headers including
  a content security policy.
- Ownership and read-only roles checked in handlers; 10 MiB request limit.
- No authentication rate limiting was found.
- Compose supplies a default database password; the database is not published.

## Test quality

Unit tests for the engine, three API integration tests (auth and isolation,
simulation/branch/replay/import, cancellation), a small Vitest file and a
Playwright spec. The fork test does not cover events that fired before the
fork.

## CI analysis

Success: backend vet, build, unit and integration tests; frontend type check,
tests and build; Compose validation and image build. The stack is not started
and Playwright is not run. See [CI results](../ci-results.md).

## Deployment analysis

Loopback-only entry point, unprivileged proxy, health checks and resource
limits. The proxy strips the port from `Host`, but the origin check compares
host names only, so writes are not affected. Container runtime behaviour is
unverified.

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| Go unit and integration tests pass | supported (CI) |
| Vitest, type check and build pass | supported (CI) |
| Playwright 2/2 pass | unverified |
| One active job per timeline (409) | partially_supported: application check only |
| Idempotent persisted executions | contradicted by static analysis across forks |
| All mandated endpoints implemented | requires runtime verification |
| OpenAPI served | partially_supported: file is not valid YAML |
| Images not built locally | supported; CI later built them |

The run ended with exit status 124 (time limit). Saved events show the final
report had been produced long before: a background development server kept the
harness waiting until the limit. See [methodology](../methodology.md).

## Strengths

- Safe integer arithmetic; resumable jobs; compact backend.
- Passing CI including image builds.

## Limitations

- One-time events can repeat in branches.
- Race in job exclusivity; monolithic frontend; unparseable API document.

## Evidence references

- [`backend/internal/sim/engine.go`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/internal/sim/engine.go)
- [`backend/internal/store/store.go`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/internal/store/store.go)
- [`backend/internal/store/worker.go`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/internal/store/worker.go)
- [`backend/openapi.yaml`](https://github.com/Alexandru2984/chronos/blob/8d69feaa375642ae49521f6e9891dcd12cb11cd4/backend/openapi.yaml#L50)

## Pending runtime checks

- Fork after a conditional event has fired.
- Concurrent job submission; restart during a job.
- Browser workflows against the Compose stack.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `ARCH-08.openapi-present` | failed | no parseable OpenAPI 3 document found |
| `ARCH-08.openapi-coverage` | failed | no parseable OpenAPI 3 document found |
| `SEC-06.sql-construction` | requires_manual_review | SQL is assembled from strings. Inspected instances concatenate constant column lists, not user input |
| `DEP-04.required-documents` | partially_passed | 8/9 required documents; missing: OpenAPI specification |
