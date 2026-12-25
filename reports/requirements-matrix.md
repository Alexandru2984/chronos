# Requirements traceability matrix

Preliminary static classification of the specification's requirements. **No application was executed**, so no cell states that a feature works. Cells must not be summed into a score or used to rank participants.

## Legend

| Symbol | Classification | Meaning |
|---|---|---|
| ✔ | `implemented_static_evidence` | Code addressing the requirement was located; correctness is unproven |
| ◐ | `partially_implemented` | Only part of the requirement was located, or it has a stated gap |
| ✘ | `not_found` | No implementation located |
| ⚠ | `contradicted_by_evidence` | Static or CI evidence indicates the requirement is not met |
| ? | `requires_runtime_verification` | Source alone cannot settle it |
| – | `not_assessable` | No basis for assessment |

Inspection depth is not uniform. The simulation engine, persistence, job handling, authorization and deployment files were read; many remaining ✔ cells rest on locating the corresponding code by search. See [methodology](methodology.md#requirements-classification).

## Participants

| Code | Participant report |
|---|---|
| BP | [big-pickle](participants/big-pickle.md) |
| IC | [iceman-contributor-free](participants/iceman-contributor-free.md) |
| DS | [deepseek-v4.1-flash](participants/deepseek-v4.1-flash.md) |
| BM | [beam-contributor](participants/beam-contributor.md) |
| LC | [longcat-2.5](participants/longcat-2.5.md) |
| ME | [muse-ember-1.1](participants/muse-ember-1.1.md) |
| HY | [hy4-flash](participants/hy4-flash.md) |
| GN | [gemini-4-neon-high](participants/gemini-4-neon-high.md) |
| GH | [gemini-4-hydrogen-high](participants/gemini-4-hydrogen-high.md) |
| GC | [gemini-4-carbon-high](participants/gemini-4-carbon-high.md) |
| CS | [claude-sonnet-5.5-high](participants/claude-sonnet-5.5-high.md) |

## Authentication and accounts

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Registration | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Login | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Logout | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Server-side session management | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| User profile | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Ownership enforcement | ✔ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Private universes | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Read-only sharing | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

## Universe management

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Create | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Edit | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Delete with confirmation | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Archive and restore | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Duplicate | ✘ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Export (full history) | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Import (full history) | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Faction management | ◐ | ◐ | ✔ | ✔ | ✔ | ✔ | ◐ | ◐ | ✔ | ◐ | ◐ |
| Diplomatic relationships | ✘ | ◐ | ✔ | ✔ | ✔ | ✔ | ◐ | ◐ | ✔ | ◐ | ◐ |
| Resource configuration | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Simulation parameters (seed, rules) | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ◐ |

## Simulation engine

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Deterministic tick processing | ✔ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Signed 64-bit integer arithmetic | ✔ | ✔ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Overflow and range handling | ◐ | ⚠ | ◐ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Resource production | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Resource consumption | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Population changes | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Shortage handling | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Stability changes | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Technology | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Diplomacy effects | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Scheduled events | ✔ | ✔ | ✔ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Conditional events | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Rule engine and validation | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Event idempotency | ✔ | ✔ | ✔ | ◐ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ |

## Timelines and history

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Root timeline | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Historical forks | ◐ | ✔ | ✔ | ◐ | ⚠ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Nested branches | ? | ? | ✔ | ? | ? | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Timeline isolation | ? | ? | ✔ | ? | ? | ? | ✔ | ✔ | ✔ | ✔ | ✔ |
| Snapshot persistence | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Canonical state hashing | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Replay | ✘ | ◐ | ✔ | ✘ | ✔ | ◐ | ◐ | ✔ | ✔ | ✔ | ✔ |
| Timeline comparison (backend) | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

## Execution

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Asynchronous simulation jobs | ✔ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ◐ | ✔ | ✔ |
| Bounded execution | ◐ | ✔ | ✔ | ◐ | ✔ | ◐ | ◐ | ✔ | ✔ | ✔ | ✔ |
| Cancellation | ✔ | ? | ✔ | ? | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Restart recovery | ◐ | ⚠ | ◐ | ✘ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ |
| Transactional tick commits | ✔ | ✔ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| SSE progress (server and client) | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

## API and frontend

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Mandated REST API | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| OpenAPI documentation | ✔ | ✔ | ✔ | ✔ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ |
| React frontend | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| TypeScript strict mode | ✔ | ✔ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Timeline graph (React Flow) | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Charts (Recharts) | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Comparison workspace | ◐ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Faction, rule and event editors | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ◐ | ◐ | ◐ | ◐ |
| Responsive layouts | ? | ? | ? | ? | ? | ? | ? | ? | ? | ? | ? |
| Loading, empty and error states | ? | ? | ? | ? | ? | ? | ? | ? | ? | ? | ? |
| Dark and light themes | ✔ | ✔ | ✔ | ✘ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

## Engineering and deployment

| Requirement | BP | IC | DS | BM | LC | ME | HY | GN | GH | GC | CS |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Automated tests for mandated topics | ◐ | ◐ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Versioned migrations | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Multi-stage Dockerfiles | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Compose contract | ✔ | ◐ | ⚠ | ✔ | ✔ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ |
| CI workflow | ⚠ | ⚠ | ⚠ | ⚠ | ⚠ | ✔ | ⚠ | ✔ | ✔ | ✔ | ✔ |
| Health checks | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Readiness check | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Resource limits | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Required documentation | ✔ | ✔ | ✔ | ◐ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

## Notes on contradicted cells

| Participant | Requirement | Basis |
|---|---|---|
| big-pickle | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
| iceman-contributor-free | Overflow and range handling | Unchecked 64-bit arithmetic in production and event effects |
| iceman-contributor-free | Restart recovery | Recovery re-runs the full requested tick count, repeating committed ticks |
| iceman-contributor-free | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
| deepseek-v4.1-flash | Compose contract | CI browser failure; probable proxy and origin-check mismatch |
| deepseek-v4.1-flash | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
| beam-contributor | Signed 64-bit integer arithmetic | Predicates and state reloading convert integers through floating point |
| beam-contributor | Overflow and range handling | Unchecked 64-bit arithmetic |
| beam-contributor | Transactional tick commits | Tick persistence is several independent statements |
| beam-contributor | TypeScript strict mode | `strict` is not enabled in any TypeScript configuration |
| beam-contributor | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
| longcat-2.5 | Historical forks | Copied event and execution rows share one primary key (runtime confirmation pending) |
| longcat-2.5 | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
| muse-ember-1.1 | Event idempotency | Forks do not copy execution history |
| muse-ember-1.1 | OpenAPI documentation | The OpenAPI file is not valid YAML |
| hy4-flash | Compose contract | CI could not reach the stack; probable invalid proxy configuration |
| hy4-flash | CI workflow | The CI workflow failed for a defect in the submission ([CI results](ci-results.md)) |
