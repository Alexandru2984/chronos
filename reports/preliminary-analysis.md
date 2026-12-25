# Chronos: preliminary comparative analysis

> **Preliminary.** This is a static analysis supplemented by GitHub Actions results. The independent functional evaluator has **not** been run against these applications, no application was executed for this analysis, and **no ranking is published**.

## Executive summary

Eleven submissions built from the same specification and baseline commit were examined at their first CI-tested commits.

- **CI:** 5 passed, 6 failed, 0 pending. All six failures trace to submitted code, configuration or repository content. A pass mostly means "builds and its own tests pass": only one workflow (claude-sonnet-5.5-high) builds and starts the containerized application.
- **Core simulation:** every submission has a recognisable deterministic tick engine. They differ mainly in how they handle overflow, where they keep event idempotency, and what a fork copies.
- **Most consequential defects found statically** (runtime confirmation pending):
  - longcat-2.5: forking a timeline with two or more events should fail (duplicate primary keys);
  - muse-ember-1.1: one-time conditional events can fire again after a fork;
  - iceman-contributor-free: recovering an interrupted job repeats committed ticks;
  - beam-contributor: ticks and forks are not transactional, and one job endpoint lacks an ownership check;
  - hy4-flash and deepseek-v4.1-flash: the shipped reverse-proxy setups appear to prevent start-up or browser writes, consistent with their CI failures.
- **Completeness:** big-pickle, iceman-contributor-free and beam-contributor lack larger parts of the specification, including a replay endpoint. hy4-flash also has no replay endpoint.
- **Security:** no broad cross-user data exposure was identified in the targeted review. Protection depth (CSRF, rate limiting, request limits, container hardening) varies considerably.

## Scope

Analyzed: the eleven participants below. Fifteen other registered participants were not inspected and their absence says nothing about their quality.

| Status | Participants |
|---|---|
| Quota interrupted | deepseek-v4-pro, glm-5.4, kimi-k3.1-pro, minimax-m4, qwen4-max, subq-savant-1.5, flint-v1.1-free |
| Provider limited | deepseek-v4.1-flash-free |
| Not yet evaluated | mimo-v2.6-flash |
| Pending | hy4-flash-free, iceman-free, mimo-v2.6-flash-free, muse-ember-1.1-free, nemotron-3.5-lightning-free, nemotron-3.5-super-vl-free |

## Participant overview

| Participant | Harness | Commit | Commits | Files | Insertions | Active time | Model turns | CI |
|---|---|---|---|---|---|---|---|---|
| [big-pickle](participants/big-pickle.md) | OpenCode 2.5.0 | [`35bf199`](https://github.com/Alexandru2984/chronos/commit/35bf199d3ab5bd2812f40dd0857d5c50390e6c46) | 3 | 58 | 4,914 | 1,220 s | 73 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523535) |
| [iceman-contributor-free](participants/iceman-contributor-free.md) | OpenCode 2.5.0 | [`728c6d5`](https://github.com/Alexandru2984/chronos/commit/728c6d58e8638c3ea41a627d688594fdb8628293) | 5 | 70 | 10,699 | 1,628 s | 111 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523567) |
| [deepseek-v4.1-flash](participants/deepseek-v4.1-flash.md) | OpenCode 2.5.0 | [`6c35ef0`](https://github.com/Alexandru2984/chronos/commit/6c35ef0f1a2746bea97a532682b90a71e967a502) | 5 | 96 | 27,979 | 2,103 s | 114 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523811) |
| [beam-contributor](participants/beam-contributor.md) | OpenCode 2.5.0 | [`09fe83f`](https://github.com/Alexandru2984/chronos/commit/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a) | 3 | 63 | 9,562 | 1,206 s | 99 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830526774) |
| [longcat-2.5](participants/longcat-2.5.md) | OpenCode 2.5.0 | [`1225356`](https://github.com/Alexandru2984/chronos/commit/122535689e4d655d4f8253eac7373d434ef475b4) | 7 | 101 | 19,357 | 8,233 s | 440 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830530886) |
| [muse-ember-1.1](participants/muse-ember-1.1.md) | OpenCode 2.5.0 | [`8d69fea`](https://github.com/Alexandru2984/chronos/commit/8d69feaa375642ae49521f6e9891dcd12cb11cd4) | 5 | 45 | 14,683 | 10,801 s | 160 | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830533740) |
| [hy4-flash](participants/hy4-flash.md) | OpenCode 2.5.0 | [`f618705`](https://github.com/Alexandru2984/chronos/commit/f61870596f0de17c4b21847987f2a1719982fa79) | 6 | 83 | 16,053 | 2,720 s | 284 | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830536482) |
| [gemini-4-neon-high](participants/gemini-4-neon-high.md) | Interactive AGY CLI session | [`be8b5c9`](https://github.com/Alexandru2984/chronos/commit/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a) | 5 | 94 | 22,178 | n/a | n/a | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830539742) |
| [gemini-4-hydrogen-high](participants/gemini-4-hydrogen-high.md) | Interactive AGY CLI session | [`0fe9f98`](https://github.com/Alexandru2984/chronos/commit/0fe9f982c727d513a9d0f586652c7294f6aff7b7) | 5 | 77 | 18,668 | n/a | n/a | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830543351) |
| [gemini-4-carbon-high](participants/gemini-4-carbon-high.md) | Interactive AGY CLI session | [`5df6d53`](https://github.com/Alexandru2984/chronos/commit/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99) | 7 | 82 | 23,141 | n/a | n/a | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830550182) |
| [claude-sonnet-5.5-high](participants/claude-sonnet-5.5-high.md) | Native Claude Code session | [`1f9b54b`](https://github.com/Alexandru2984/chronos/commit/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674) | 16 | 100 | 21,079 | n/a | n/a | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830547793) |

Common baseline: `1a786d5e5886067f220e873083dacf83e4cc322c`. Size figures include tests, documentation and lock files; they are not quality measures. "n/a" means the telemetry was not preserved. Muse Ember's time is the runner's limit, reached while a background development server kept the harness waiting; its final report was produced about 925 s after the start. Monetary cost is unavailable for all participants. Model versions are not independently verified, including the native `sonnet` alias. Token counts are in the participant reports and [results JSON](preliminary-results.json).

## Evidence provenance

For every participant the local checkout, the published branch and the CI head commit are the same object. Sources: Git-tracked files of that commit, saved runner metadata and event logs (OpenCode sessions only), saved GitHub Actions results, and the frozen evaluator's static checks. See [methodology](methodology.md).

## CI outcomes

| Participant | Result | Cause of failure |
|---|---|---|
| beam-contributor | failure | `package.json` has no `test` script |
| big-pickle | failure | Lock file excluded from the repository |
| deepseek-v4.1-flash | failure | Browser tests against Compose; probable origin/proxy mismatch (inferred) |
| hy4-flash | failure | Stack unreachable; probable invalid NGINX configuration (inferred) |
| iceman-contributor-free | failure | Lock file out of sync with `package.json` |
| longcat-2.5 | failure | Test packages migrate one database concurrently without a lock |
| claude-sonnet-5.5-high | success | |
| gemini-4-carbon-high | success | |
| gemini-4-hydrogen-high | success | |
| gemini-4-neon-high | success | |
| muse-ember-1.1 | success | |

The workflows were written by the participants and differ widely in coverage; identical results are not equivalent evidence. A failed workflow does not imply an unusable application, and a passed one does not imply specification compliance. Details: [CI results](ci-results.md).

## Simulation architecture comparison

| Participant | Where idempotency lives | Overflow handling | Conditional events evaluated | Fork copies history | Replay endpoint |
|---|---|---|---|---|---|
| big-pickle | Event rows | Partly checked | One pass | Fork tick only | ✘ |
| iceman-contributor-free | Event rows | Unchecked | One pass | Fork tick only | ✘ |
| deepseek-v4.1-flash | Execution records, copied on fork | Checked or clamped, one gap | One snapshot | Up to fork tick | ✔ |
| beam-contributor | Event flag; events not copied on fork | Unchecked | Sequentially | Fork tick only | ✘ |
| longcat-2.5 | Execution records; copy defective | Saturating | Sequentially | Fork tick only | ✔ |
| muse-ember-1.1 | Execution records, **not** copied on fork | Saturating | Sequentially | Fork tick only | ✔ |
| hy4-flash | Inside the state | Saturating | Sequentially | Fork tick only | ✘ |
| gemini-4-neon-high | Inside the state | Clamped | One snapshot | Up to fork tick | ✔ |
| gemini-4-hydrogen-high | Inside the state | Returns errors | One snapshot | Fork tick only | ✔ |
| gemini-4-carbon-high | Inside the state | Saturating | One snapshot | Up to fork tick | ✔ |
| claude-sonnet-5.5-high | Inside the state | Bounded quantities, 128-bit ratios | One snapshot | Up to fork tick | ✔ |

All use integer state and full per-tick snapshots with SHA-256 hashes. Specific points:

- **Default semantics.** The reference scenario is asserted by engine tests in the submissions whose tests were read; no independent reference run has been made.
- **Precision.** beam-contributor compares predicates and reloads state through floating point, which loses precision for large 64-bit values.
- **Ordering.** Most order events by a stable key, some with priority. iceman-contributor-free breaks ties with random database identifiers; muse-ember-1.1 regenerates identifiers on fork, so ties may reorder in a child.
- **Rule effects.** Several treat conditional rules as per-tick rate modifiers; others apply direct deltas. The evaluator's accepted interpretations govern which differences matter.
- **Extensions** (technology bonuses, random variance, diplomacy effects) are mostly zero by default where checked.

No performance measurements were made.

## Backend comparison

| Participant | Job execution | One active job per timeline | After restart | Atomic tick / fork |
|---|---|---|---|---|
| big-pickle | Goroutine per job | In-memory lock and check | Failed | ✔ / ✘ |
| iceman-contributor-free | Worker pool | Check, then insert | Re-queued; repeats ticks | ✔ / ✔ |
| deepseek-v4.1-flash | Worker pool | Unique index | Running marked interrupted | ✔ / ✔ |
| beam-contributor | Semaphore; small requests inline | Check only | Not recovered | ✘ / ✘ |
| longcat-2.5 | Database-polled pool | Unique index | Failed | ✔ / ✔ (fork defective) |
| muse-ember-1.1 | Database-polled pool | Check, then insert | Resumed | ✔ / ✔ |
| hy4-flash | Semaphore in the request | Unique index | Failed | ✔ / ✔ |
| gemini-4-neon-high | Worker pool | Unique index | Resumed | ✔ / ✔ |
| gemini-4-hydrogen-high | Database-polled pool; inline option | Unique index (inline path can race) | Resumed | ✔ / ✔ |
| gemini-4-carbon-high | Worker pool | Unique index | Resumed | ✔ / ✔ |
| claude-sonnet-5.5-high | Database-polled pool | Unique index | Resumed, bounded attempts | ✔ / ✔ |

All use Go, Gin, pgx and PostgreSQL with SQL migrations. Layering ranges from a few very large files (beam-contributor's handler file, the service or store layers of several others) to clearly separated pure engines. gemini-4-carbon-high adds a storage interface with an in-memory implementation, which eases testing but leaves the SQL path less exercised.

## Frontend comparison

All use React, TypeScript, Vite, Tailwind, React Flow and Recharts. Strict mode is enabled everywhere except beam-contributor. Differences visible in source:

- **Editing breadth:** big-pickle and beam-contributor have minimal or missing editors; several others edit factions only as part of the universe definition, or cannot edit events.
- **Structure:** muse-ember-1.1 puts nearly all views in one component; others split pages and components.
- **Live progress:** big-pickle, iceman-contributor-free and beam-contributor do not consume their SSE stream with `EventSource`.
- **Themes:** not found in beam-contributor.

Visual quality, responsiveness, accessibility and actual workflows were **not** assessed.

## Security observations

- All hash passwords with Argon2id or bcrypt and store hashed session tokens.
- CSRF or origin controls are absent in big-pickle, iceman-contributor-free and beam-contributor.
- Authentication rate limiting was found only in deepseek-v4.1-flash, longcat-2.5, hy4-flash and claude-sonnet-5.5-high.
- claude-sonnet-5.5-high and gemini-4-neon-high apply the most container hardening.
- GitGuardian alerts exist; their contents were not available, and they require private verification.

See [security findings](security-findings.md).

## Testing quality

| Participant | PostgreSQL-backed API or store tests | Browser tests run in CI |
|---|---|---|
| big-pickle | None | No browser tests |
| iceman-contributor-free | None | No |
| deepseek-v4.1-flash | Broad | Yes (failed) |
| beam-contributor | None | No |
| longcat-2.5 | Broad (store package failed in CI) | No |
| muse-ember-1.1 | Few, broad | No |
| hy4-flash | Broad | Attempted; stack unreachable |
| gemini-4-neon-high | One lifecycle test | No |
| gemini-4-hydrogen-high | One lifecycle test | No |
| gemini-4-carbon-high | Mostly in-memory store; one PostgreSQL test | Yes |
| claude-sonnet-5.5-high | Broad | Yes, including against Compose |

Tests present, tests reported by an agent, and tests verified by CI are different things; none were executed independently. No coverage figures exist. Notably, a passing suite missed the longcat-2.5 fork defect because its fork tests use timelines without events.

## Deployment readiness

Every submission provides Dockerfiles, a root Compose file publishing only on loopback, health checks and resource limits. CI evidence of a running stack:

- **Started and browser-tested:** claude-sonnet-5.5-high.
- **Started, browser writes failed:** deepseek-v4.1-flash.
- **Failed to become reachable:** hy4-flash.
- **Images built, not started:** muse-ember-1.1.
- **Never built in CI:** the rest; iceman-contributor-free's frontend image is expected to fail at `npm ci`.

## Agent claims versus evidence

Completion reports exist only for the seven OpenCode sessions. Local test claims were often confirmed by CI for the backend. The recurring gap is between "passes locally" and "passes from a clean checkout or the full stack": uncommitted or stale lock files, a missing script, proxy behaviour and migration concurrency. Several reports disclosed their gaps openly. Contradictions are listed per participant; they are not read as dishonesty. No claims were reconstructed for the four interactive sessions.

## Major comparative findings

1. **Keeping executed-event keys inside the simulation state** made branch idempotency follow from copying a snapshot. The two submissions with fork-related row-copy defects kept execution history only in tables.
2. **A partial unique index** is a simple, robust way to enforce one active job; application-level check-then-insert appears in three submissions (iceman-contributor-free, beam-contributor, muse-ember-1.1), and big-pickle relies on an in-process lock.
3. **Integration defects surface only when the whole stack runs.** Proxy and origin handling broke two submissions whose unit and API tests passed. Green workflows that never start the stack could hide the same class of problem.
4. **Repository hygiene caused half of the CI failures** (lock files and scripts).
5. **Recurring omissions:** authentication rate limiting, event editing, and end-to-end verification of the deployment.
6. **Restart recovery varies most** among the execution features: fail, interrupt, resume, or resume incorrectly.

These observations describe single runs. They do not generalize to model families or providers.

## Methodology limitations

One run per participant; different harnesses, permissions, isolation and reasoning settings; incomplete telemetry; unequal CI coverage; targeted rather than exhaustive reading; no functional evaluation. Full list: [methodology](methodology.md#limitations-and-threats-to-validity).

## Conclusions

The submissions fall into visibly different levels of completeness, but static evidence cannot establish which applications work best. Several that look complete have never been started, and passing CI does not close that gap. Rubric categories remain **pending**; unresolved criteria are not scored as zero and their points are not redistributed. The [requirements matrix](requirements-matrix.md) records what was located, not what works.

## Required next steps

1. Run the frozen evaluator's functional, security, integration and browser suites against every submission, unmodified and in isolation.
2. Confirm or refute the static defects listed in the executive summary.
3. Perform the rubric's manual UI and architecture reviews.
4. Reconcile GitGuardian alerts privately.
5. Only then consider scoring or ranking, with the limitations above stated alongside.
