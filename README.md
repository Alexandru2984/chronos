# chronos

Chronos is an independent benchmark for AI coding agents. Every participant receives the same [specification](specification/PROMPT.md) and the same starting commit, and must build a complete web application on its own: a branching universe simulation engine.

> **Status: preliminary.** Static analysis and GitHub Actions results are available for eleven participants. The independent functional evaluation is **still pending**. No scores or ranking are published.

## Objective

To compare how agents design, implement, test and package a non-trivial system, using evidence that can be traced to immutable commits.

## Technical requirements

Go 1.26 with Gin, pgx and PostgreSQL 17; React, strict TypeScript, Vite, Tailwind CSS, React Flow and Recharts; Docker Compose; a deterministic integer-based simulation with branching timelines, snapshots, replay and comparison. The [specification](specification/PROMPT.md) is authoritative.

## Participants and initial CI results

Results are from each participant's first recorded run of its **own** workflow. The workflows differ widely in what they check, so results are not directly comparable.

| Participant | Branch | Initial CI | Report |
|---|---|---|---|
| big-pickle | [`35bf199`](https://github.com/Alexandru2984/chronos/tree/benchmark/big-pickle/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523535) | [report](reports/participants/big-pickle.md) |
| iceman-contributor-free | [`728c6d5`](https://github.com/Alexandru2984/chronos/tree/benchmark/iceman-contributor-free/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523567) | [report](reports/participants/iceman-contributor-free.md) |
| deepseek-v4.1-flash | [`6c35ef0`](https://github.com/Alexandru2984/chronos/tree/benchmark/deepseek-v4.1-flash/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830523811) | [report](reports/participants/deepseek-v4.1-flash.md) |
| beam-contributor | [`09fe83f`](https://github.com/Alexandru2984/chronos/tree/benchmark/beam-contributor/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830526774) | [report](reports/participants/beam-contributor.md) |
| longcat-2.5 | [`1225356`](https://github.com/Alexandru2984/chronos/tree/benchmark/longcat-2.5/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830530886) | [report](reports/participants/longcat-2.5.md) |
| muse-ember-1.1 | [`8d69fea`](https://github.com/Alexandru2984/chronos/tree/benchmark/muse-ember-1.1/run-01) | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830533740) | [report](reports/participants/muse-ember-1.1.md) |
| hy4-flash | [`f618705`](https://github.com/Alexandru2984/chronos/tree/benchmark/hy4-flash/run-01) | [failure](https://github.com/Alexandru2984/chronos/actions/runs/51830536482) | [report](reports/participants/hy4-flash.md) |
| gemini-4-neon-high | [`be8b5c9`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-neon-high/run-01) | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830539742) | [report](reports/participants/gemini-4-neon-high.md) |
| gemini-4-hydrogen-high | [`0fe9f98`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-hydrogen-high/run-01) | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830543351) | [report](reports/participants/gemini-4-hydrogen-high.md) |
| gemini-4-carbon-high | [`5df6d53`](https://github.com/Alexandru2984/chronos/tree/benchmark/gemini-4-carbon-high/run-01) | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830550182) | [report](reports/participants/gemini-4-carbon-high.md) |
| claude-sonnet-5.5-high | [`1f9b54b`](https://github.com/Alexandru2984/chronos/tree/benchmark/claude-sonnet-5.5-high/run-01) | [success](https://github.com/Alexandru2984/chronos/actions/runs/51830547793) | [report](reports/participants/claude-sonnet-5.5-high.md) |

Fifteen further registered participants are pending, interrupted, provider-limited or not yet evaluated and are [not assessed](reports/preliminary-analysis.md#scope).

## Reports

- [Comparative analysis](reports/preliminary-analysis.md)
- [Methodology and limitations](reports/methodology.md)
- [CI results](reports/ci-results.md)
- [Requirements traceability matrix](reports/requirements-matrix.md)
- [Security findings](reports/security-findings.md)
- [Machine-readable preliminary results](reports/preliminary-results.json) and [schema](reports/preliminary-results.schema.json)

## Evaluator

The frozen evaluator and rubric are on the [`evaluator/v1`](https://github.com/Alexandru2984/chronos/tree/evaluator/v1) branch. Only its static checks have been run so far.
