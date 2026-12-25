# gemini-4-neon-high

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `agy/gemini-4-neon-high` (exact version not verified) |
| Provider | agy |
| Harness | Interactive AGY CLI session |
| Reasoning configuration | high (from the participant label; not independently verified) |
| Run identifier | `gemini-4-neon-high/run-01` |
| Branch | [`benchmark/gemini-4-neon-high/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-neon-high/run-01) |
| Analyzed commit | [`be8b5c9e7a8bb55f40937fe10d60f3b29094e58a`](https://github.com/Alexandru2984/chronos/commit/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 5 / 94 |
| Insertions / deletions | 22,178 / 1 |
| Active execution time | not available |
| Provider waiting (actual / requested) | not available |
| Completion status | not available |
| Model turns | not available |
| Tokens | not available |
| Monetary cost | not available |
| CI | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830539742) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`be8b5c9`).
- Source was read from Git-tracked files of that commit.
- No telemetry for the successful interactive session was preserved. The saved AGY runner state records an earlier launch that was blocked on a permission prompt after a few seconds; it is not the run that produced this code.
- Completion report: none was preserved for this session, so agent claims are not assessed.

## Summary

A complete and disciplined implementation in static terms: clamped integer
engine, state-held idempotency, transactional ticks and forks, resumable jobs,
replay that compares hashes, session-bound CSRF tokens and a hardened Compose
file. No significant defect was identified in the parts inspected. CI passed,
but it neither started the stack nor ran the browser test.

## Architecture overview

`engine` (pure) → `repository` → `service` → `api`, plus `jobs` (runner and
broker). The service and handler files are large (about 900 to 1,000 lines
each).

## Feature evidence

- **Present:** authentication with profile and password change, universe CRUD
  and duplicate, link-based sharing with shared views, import/export with an
  explicit validator, timelines, fork, replay, rules, events, jobs with SSE and
  cancel, comparison, theme, wizard and tabbed workspace.
- **Partial:** rules and events can be created and deleted but not edited;
  factions and relationships are replaced as a set.

## Simulation analysis

- [`ExecuteTick`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/engine/engine.go): scheduled events by
  key, conditional rules (priority, then key) applied as rate modifiers
  evaluated on the pre-production state, production, consumption, population,
  stability, then conditional events evaluated against one post-stability state,
  so their effects do not cascade within a tick.
- Saturating helpers clamp to a maximum simulation value.
- Technology modifiers default to zero.
- Executed one-time event keys are part of the state, so branches inherit them.
- [`ReplayTimeline`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/service/service.go) re-executes ticks
  and compares each hash with the stored snapshot.

## Backend analysis

- Tick commit locks the timeline row and checks tick sequence; fork copies
  snapshots, rules and events in one transaction.
- A partial unique index enforces one active job per timeline.
- Restart recovery re-queues unfinished jobs from the last committed tick and
  closes those already cancelled or complete.
- Central `RequireUniverseAccess` and `RequireTimelineAccess` checks.

## Frontend analysis

About 6,300 lines with components per workspace tab, condition builder, rule
editor, graph, charts, confirm dialog, theme and auth contexts, and component
tests. Strict TypeScript. Visual quality and accessibility require runtime
review.

## Defensive security observations

- Argon2id; hashed session tokens; session-bound CSRF token compared in
  constant time; CORS allow-list; security headers; body limit.
- Read-only sharing by revocable link.
- No authentication rate limiting was found.
- `read_only` and `no-new-privileges` in Compose. A default database password is
  provided; the database is not published.

## Test quality

Engine tests for the reference scenario, ordering, shortage, boundaries, rule
rejection and idempotency; middleware, auth, broker and import-validation
tests; one end-to-end API lifecycle test against PostgreSQL; three Vitest
files; a single Playwright scenario. API integration breadth is narrower than
in several other submissions.

## CI analysis

Success: `go vet`, race-enabled tests with PostgreSQL, frontend type check,
tests and build, Compose validation. Images are not built, the stack is not
started and Playwright is not run. See [CI results](../ci-results.md).

## Deployment analysis

Multi-stage non-root images, loopback publishing, health and readiness checks,
limits, automatic migrations. Runtime behaviour is unverified.

## Agent claims versus evidence

Not assessed: this was an interactive session and no final completion report was
preserved. Saved runner state for this participant describes an earlier failed
launch, not the implementation session (see
[methodology](../methodology.md)).

## Strengths

- Consistent transaction, authorization and recovery design.
- Replay with hash verification.

## Limitations

- Rule and event editing is incomplete.
- No rate limiting; limited API test breadth; large service and handler files.

## Evidence references

- [`backend/internal/engine/engine.go`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/engine/engine.go)
- [`backend/internal/jobs/runner.go`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/jobs/runner.go)
- [`backend/internal/repository/timeline_repo.go`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/repository/timeline_repo.go)
- [`backend/internal/api/middleware.go`](https://github.com/Alexandru2984/chronos/blob/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a/backend/internal/api/middleware.go)

## Pending runtime checks

- Reference scenarios, rule-modifier timing and event order.
- Recovery after restart; sharing revocation.
- Compose startup and browser workflow.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

All 26 static checks passed their heuristic.
