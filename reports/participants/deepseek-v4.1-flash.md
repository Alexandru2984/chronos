# deepseek-v4.1-flash

Preliminary static analysis. No participant code was built or executed, and the independent functional evaluator has not been run against this application.

[Comparative report](../preliminary-analysis.md) · [Requirements matrix](../requirements-matrix.md) · [CI results](../ci-results.md) · [Methodology](../methodology.md)

## Identity

| Field | Value |
|---|---|
| Model identifier | `opencode-go/deepseek-v4.1-flash` (exact version not verified) |
| Provider | opencode-go |
| Harness | OpenCode 2.5.0, `opencode run --standalone` inside a bubblewrap sandbox |
| Reasoning configuration | `--thinking` output enabled; no effort level set by the runner |
| Run identifier | `deepseek-v4.1-flash/run-01` |
| Branch | [`benchmark/deepseek-v4.1-flash/run-01`](https://github.com/Alexandru2984/chronos/tree/benchmark/deepseek-v4.1-flash/run-01) |
| Analyzed commit | [`6c35ef0f1a2746bea97a532682b90a71e967a502`](https://github.com/Alexandru2984/chronos/commit/6c35ef0f1a2746bea97a532682b90a71e967a502) |
| Baseline | `1a786d5e5886067f220e873083dacf83e4cc322c` |
| Commits / files changed | 5 / 96 |
| Insertions / deletions | 27,979 / 1 |
| Active execution time | 2,103 s (runner) |
| Provider waiting (actual / requested) | 0 s / 0 s |
| Completion status | session_finished |
| Model turns | 114 |
| Tokens | input 369,077; output 224,101; reasoning 75,554; cache read 18,888,576 |
| Monetary cost | not available |
| CI | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523811) |

## Evidence provenance

- The local checkout, the published branch and the CI head commit are the same object (`6c35ef0`).
- Source was read from Git-tracked files of that commit.
- Token and step counts are summed from harness events. A step is one model turn, not necessarily one HTTP request. The harness reports zero cost, which is not treated as a price.
- Completion report: the final message preserved in the harness event log was used for the claims table.

## Summary

One of the more complete implementations statically: factions and
relationships CRUD, rules, events, replay verification, link-based read-only
sharing, transactional fork and import, and database-enforced job exclusivity.
Its main problem is at the deployment boundary: the origin check and the NGINX
configuration appear to be incompatible, which would block browser writes in
the Compose deployment and is the likely reason the CI browser tests failed.

## Architecture overview

`engine` (pure) → `jobs` (bounded workers, SSE broker) → `store` (pgx,
transactional operations) → `api` (handlers split by resource). Embedded SQL
migrations.

## Feature evidence

- **Present:** nearly every feature in the specification has a route and a
  matching store implementation, including replay
  (`POST /timelines/:id/replay`), share links, duplicate, password change and a
  multi-step creation wizard.
- **Design choice:** read-only sharing is by revocable bearer link rather than
  per-account grants (disclosed). Anyone holding a link can read the universe.
- **Partial:** rule changes are allowed only before a timeline has advanced
  past its base tick.

## Simulation analysis

- [`AdvanceTick`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/engine/sim.go#L174): scheduled events
  in identifier order, conditional rules by priority then identifier,
  production, consumption, shortage, population, stability, technology, then
  conditional events evaluated against a post-stability copy so effects do not
  cascade.
- The reference scenario and shortage, branching and replay tests passed in CI.
- Overflow is checked for production and consumption arithmetic and event
  effects are clamped. The modifier helper still multiplies without a check
  ([`applyModifier`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/engine/sim.go#L415)).
- Optional event chance uses an explicit seeded generator stored in the state.
- Technology grows only if a configured rate is non-zero (default zero).
- Snapshots are full state per tick with SHA-256; forks copy snapshots,
  events and executions up to the fork tick in one transaction
  ([`ForkTimeline`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/store/timelines.go#L78)).

## Backend analysis

- **Jobs:** database claim with `FOR UPDATE`, a partial unique index allowing
  one active job per timeline, per-tick transaction that re-checks
  cancellation and the expected current tick
  ([`jobs.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/store/jobs.go#L194)). Running jobs are
  marked `interrupted` after restart and are not resumed (disclosed); queued
  jobs are picked up.
- **Authorization:** centralised ownership helpers that answer 404 for foreign
  resources.
- **Limits:** request and import body limits, job tick limit, total tick cap.
- Store files are large (the universe store exceeds 1,100 lines).

## Frontend analysis

About 7,300 lines: dedicated pages and components for the wizard, rule
conditions, events, comparison and shared view; SSE job progress; theme
context; toast and confirmation components. Component tests exist. Visual
quality, responsiveness and accessibility require runtime review.

## Defensive security observations

- bcrypt (cost 12); session and share tokens stored as SHA-256 digests;
  HttpOnly, SameSite=Lax cookie; `Secure` configurable.
- Origin check on state-changing requests (see CI analysis for its functional
  problem), exact-match CORS list, authentication rate limiting, security
  headers in the proxy.
- Share links are unauthenticated capabilities; they can be revoked.
- SQL is assembled by concatenating constant column lists (flagged by the
  static heuristic for review). No user input was seen in the concatenated
  parts that were inspected.
- Compose supplies a default database password; the database is not published.

## Test quality

Among the stronger suites: engine tests with named behaviours plus API
integration tests against PostgreSQL covering authorization, branching
isolation and replay, event idempotency, job conflict and cancellation, SSE,
import/export, sharing and comparison. Two Playwright workflows. No test
exercises the reverse proxy path.

## CI analysis

Backend and frontend jobs passed. In the `compose` job the stack became ready
but both browser tests stayed on the registration page. The probable cause is
`proxy_set_header Host $host`
([`nginx.conf`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/frontend/nginx.conf)) combined with an exact
`scheme://Host` comparison
([`server.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/api/server.go#L197-L233)). The Vite
development proxy keeps the original `Host`
([`vite.config.ts`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/frontend/vite.config.ts#L10-L14)), which is consistent
with the tests passing locally and failing through NGINX. No backend log was
preserved, so this is inferred with high confidence. See
[CI results](../ci-results.md#deepseek-v41-flash).

## Deployment analysis

Loopback-only entry point, non-root multi-stage images, health checks, limits,
`no-new-privileges`, automatic migrations. If the inference above is right, the
deployment serves pages and reads but rejects browser writes on any
non-default port.

## Agent claims versus evidence

| Claim in completion report | Assessment |
|---|---|
| Backend vet, build and tests pass | supported (CI) |
| Frontend type check, tests and build pass | supported (CI) |
| Playwright tests pass | partially_supported: reported against the development server; the same tests failed against the Compose stack |
| Database-enforced single active job | supported (static) |
| Overflow protection | partially_supported (one unchecked helper) |
| Restart recovery: running to interrupted, queued resumed | supported (static) |
| No known open bugs | contradicted by the CI browser failure |
| Containers not started | supported, disclosed |

## Strengths

- Strong transactional and concurrency design.
- Broad feature coverage with meaningful integration tests.
- CI that actually starts the stack, which is what exposed the proxy defect.

## Limitations

- Probable browser-blocking defect in the documented deployment.
- No job resume after restart.
- Large files in the store and handler layers.

## Evidence references

- [`backend/internal/engine/sim.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/engine/sim.go)
- [`backend/internal/jobs/manager.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/jobs/manager.go)
- [`backend/internal/store/jobs.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/store/jobs.go)
- [`backend/internal/api/server.go`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/api/server.go)

## Pending runtime checks

- Confirm or refute the proxy origin failure.
- Reference scenarios and replay through the API.
- Cancellation, restart and share revocation behaviour.

## Provisional static rubric checks

The evaluator's read-only static suite (frozen version 1.0.0) was run on this commit. It covers only the static checks of the rubric; all functional, security, integration, browser, test-evidence, performance and manual checks remain unresolved. Checks not listed here passed their static heuristic, which is not proof of correct behaviour.

| Check | Status | Detail |
|---|---|---|
| `SEC-06.sql-construction` | requires_manual_review | SQL is assembled from strings. Inspected instances concatenate constant column lists, not user input |
