# Rubric criteria

Generated from `scoring/rubric.v1.json`, version 1.0.0. Do not edit; run `chronos-eval generate`.

## SIM: Simulation correctness (25 points)

### SIM-01: Reference scenario (5 points)

The normative scenario of section 8.3 must match exactly; there is no partial credit. Specification sections: 8.3. Scoring: all or nothing. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-01.tick-1 | Reference scenario state after tick 1 matches exactly | functional | 1 | binary | http_exchange |
| SIM-01.tick-2 | Reference scenario state after tick 2 matches exactly | functional | 1 | binary | http_exchange |

### SIM-02: Default dynamics (3 points)

Integer floor arithmetic, clamping and long-run accuracy under default rules. Specification sections: 8.1, 8.2. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-02.floor-rounding | Floor rounding of growth and materials for several factions | functional | 2 | binary | http_exchange |
| SIM-02.zero-population | Zero population neither produces, consumes nor grows | functional | 1 | binary | http_exchange |
| SIM-02.stability-cap | Stability is clamped at 1000 | functional | 1 | binary | http_exchange |
| SIM-02.long-run | One hundred ticks match the oracle at every checkpoint | functional | 2 | binary | http_exchange |

### SIM-03: Resource shortages (4 points)

Shortage detection, population decline and stability penalties. Specification sections: 8.2. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-03.food-shortage | Food shortage triggers decline and penalty exactly | functional | 2 | binary | http_exchange |
| SIM-03.energy-shortage | Energy shortage triggers decline and penalty exactly | functional | 2 | binary | http_exchange |
| SIM-03.single-penalty | Simultaneous shortages apply one decline and one penalty per tick | functional | 1 | binary | http_exchange |
| SIM-03.recovery | Growth and stability recovery resume once the shortage ends | functional | 1 | binary | http_exchange |
| SIM-03.stability-floor | Stability is clamped at 0 | functional | 1 | binary | http_exchange |
| SIM-03.population-floor | Population decline floors correctly and never becomes negative | functional | 1 | binary | http_exchange |

### SIM-04: Configured rates (2 points)

User-configured numeric rates change the simulation exactly as declared. Specification sections: 8.1, 9. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-04.resource-rates | Custom production and consumption rates are applied exactly | functional | 1 | binary | http_exchange |
| SIM-04.population-stability-rates | Custom growth, penalty and recovery rates are applied exactly | functional | 1 | binary | http_exchange |

### SIM-05: Scheduled events (3 points)

Events apply at their tick, before production, in stable identifier order. Specification sections: 8.2, 10. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-05.before-production | A population event affects production in the same tick | functional | 2 | binary | http_exchange |
| SIM-05.effect-targets | Events modify every supported faction attribute | functional | 1 | binary | http_exchange |
| SIM-05.stable-order | Same-tick events apply in stable identifier order | functional | 1 | binary | http_exchange |
| SIM-05.bounded-effects | Event effects never push values outside their documented ranges | functional | 1 | binary | http_exchange |

### SIM-06: Conditional events (3 points)

Predicates are evaluated once per tick after stability updates. Specification sections: 8.2, 9, 10. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-06.one-time | A one-time conditional event fires on the first satisfying tick only | functional | 2 | binary | http_exchange |
| SIM-06.operators | All six comparison operators evaluate correctly | functional | 1 | binary | http_exchange |
| SIM-06.logical-operators | Logical AND and OR combine predicates correctly | functional | 1 | binary | http_exchange |
| SIM-06.no-recursion | Conditional effects do not trigger further events within the tick | functional | 1 | binary | http_exchange |
| SIM-06.relationship-effect | Events modify diplomatic relationship scores within bounds | functional | 1 | binary | http_exchange |

### SIM-07: Determinism and replay (3 points)

Identical inputs reproduce identical canonical state and hashes. Specification sections: 8, 12. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-07.identical-inputs | Two identical universes evolve identically | functional | 2 | binary | http_exchange |
| SIM-07.immutable-history | Previously read snapshots are unchanged by later simulation | functional | 1 | binary | http_exchange |
| SIM-07.hash-format | Snapshots expose SHA-256 state hashes | functional | 1 | binary | http_exchange |
| SIM-07.hash-reproducible | Identical states of a parent and its fork share the same hash | functional | 1 | binary | http_exchange |
| SIM-07.replay | Replaying a timeline reproduces its committed state | functional | 1 | binary | http_exchange |

### SIM-08: Numerical safety (1 points)

Range validation and overflow prevention for signed 64-bit values. Specification sections: 8, 8.1. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-08.no-wraparound | Values near the 64-bit limit never wrap around | functional | 1 | binary | http_exchange |
| SIM-08.invalid-initial-state | Out-of-range initial states are rejected | functional | 1 | binary | http_exchange |

### SIM-09: Rule priorities and technology (1 points)

Explicit priorities and technology modifiers influence results deterministically. Specification sections: 9. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SIM-09.priority-order | Conflicting rules resolve by priority, not by insertion order | functional | 1 | binary | http_exchange |
| SIM-09.technology-modifier | A configured technology modifier changes production deterministically | functional | 1 | binary | http_exchange |

## FUNC: Functional completeness (20 points)

### FUNC-01: Accounts and sessions (2 points)

Registration, login, logout, profile and session persistence. Specification sections: 5, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-01.register | A new account can be registered | functional | 1 | binary | http_exchange |
| FUNC-01.login | A registered account can log in from a fresh client | functional | 1 | binary | http_exchange |
| FUNC-01.profile | The current user profile is returned | functional | 1 | binary | http_exchange |
| FUNC-01.invalid-login | A wrong password is rejected | functional | 1 | binary | http_exchange |
| FUNC-01.session-persistence | A session is reusable across independent connections | functional | 1 | binary | http_exchange |
| FUNC-01.logout | Logout invalidates the session on the server | functional | 1 | binary | http_exchange |

### FUNC-02: Universe management (3 points)

Lifecycle of universes including archival and duplication. Specification sections: 6, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-02.create-retrieve | A universe is created and retrieved with its metadata | functional | 2 | binary | http_exchange |
| FUNC-02.list | Universes appear in the owner's list | functional | 1 | binary | http_exchange |
| FUNC-02.update | Universe metadata can be updated | functional | 1 | binary | http_exchange |
| FUNC-02.seed | The simulation seed is persisted | functional | 1 | binary | http_exchange |
| FUNC-02.archive-restore | A universe can be archived and restored | functional | 1 | binary | http_exchange |
| FUNC-02.duplicate | A universe can be duplicated independently | functional | 1 | binary | http_exchange |
| FUNC-02.delete | A deleted universe is no longer available | functional | 1 | binary | http_exchange |

### FUNC-03: Factions, resources and relationships (2 points)

First-class entities with resources, modifiers and diplomacy. Specification sections: 7. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-03.faction-attributes | Faction identity and all six simulation values round-trip | functional | 2 | binary | http_exchange |
| FUNC-03.faction-modifiers | Production and consumption modifiers can be configured | functional | 1 | binary | http_exchange |
| FUNC-03.relationships | Diplomatic relationships round-trip with their score | functional | 1 | binary | http_exchange |
| FUNC-03.relationship-range | Relationship scores outside -100..100 are rejected | functional | 1 | binary | http_exchange |

### FUNC-04: Rules and events (2 points)

Validated declarative rules and complete event records. Specification sections: 9, 10. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-04.rules-persisted | Configured simulation rules are persisted | functional | 1 | binary | http_exchange |
| FUNC-04.conditional-rule | A conditional rule with identifier and priority is accepted | functional | 1 | binary | http_exchange |
| FUNC-04.event-create-list | Scheduled and conditional events can be created and listed | functional | 1 | binary | http_exchange |
| FUNC-04.event-attributes | Events expose every mandatory attribute | functional | 1 | proportional: mandatory event attributes listed in section 10 | http_exchange |
| FUNC-04.event-history | Executed events report their execution status and tick | functional | 1 | binary | http_exchange |
| FUNC-04.invalid-operator | Unknown operators are rejected | functional | 1 | binary | http_exchange |
| FUNC-04.invalid-field | Unknown predicate fields are rejected | functional | 1 | binary | http_exchange |
| FUNC-04.invalid-rate | Out-of-range rates are rejected | functional | 1 | binary | http_exchange |

### FUNC-05: Timelines and branching (4 points)

Root timelines, historical and nested forks, and isolation. Specification sections: 11, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-05.root-timeline | A new universe has a root timeline at tick zero | functional | 1 | binary | http_exchange |
| FUNC-05.fork-historical | A timeline can be forked at a historical tick | functional | 2 | binary | http_exchange |
| FUNC-05.fork-inherits-state | A fork inherits the exact parent state | functional | 2 | binary | http_exchange |
| FUNC-05.nested-fork | Forks of forks are supported | functional | 1 | binary | http_exchange |
| FUNC-05.independent-evolution | Parent and child evolve independently | functional | 2 | binary | http_exchange |
| FUNC-05.invalid-fork | Negative and future fork ticks are rejected | functional | 1 | binary | http_exchange |
| FUNC-05.update | Timelines can be renamed | functional | 1 | binary | http_exchange |
| FUNC-05.delete | A leaf timeline can be deleted without affecting its parent | functional | 1 | binary | http_exchange |

### FUNC-06: Snapshots (1 points)

Historical state inspection. Specification sections: 12, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-06.list | Committed snapshots are listed | functional | 1 | binary | http_exchange |
| FUNC-06.by-tick | Any committed tick can be inspected | functional | 1 | binary | http_exchange |
| FUNC-06.missing | An uncommitted tick returns a client error | functional | 1 | binary | http_exchange |

### FUNC-07: Simulation jobs (2 points)

Single and multi-tick execution with progress, cancellation and streaming. Specification sections: 2, 13, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-07.single-tick | A single tick can be simulated | functional | 1 | binary | http_exchange |
| FUNC-07.multi-tick | A multi-tick job completes and advances the timeline | functional | 1 | binary | http_exchange |
| FUNC-07.progress | Job status reports progress | functional | 1 | binary | http_exchange |
| FUNC-07.cancel | Cancellation preserves the last committed tick | functional | 2 | binary | http_exchange |
| FUNC-07.conflict | A conflicting job on the same timeline is not executed concurrently | functional | 1 | binary | http_exchange |
| FUNC-07.event-stream | Job progress is available as server-sent events | functional | 1 | binary | http_exchange |

### FUNC-08: Timeline comparison (2 points)

Statistical comparison of at least two timelines. Specification sections: 14, 16. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-08.compare | Two timelines can be compared | functional | 2 | binary | http_exchange |
| FUNC-08.differences | Reported absolute differences match the snapshots | functional | 1 | binary | http_exchange |
| FUNC-08.zero-denominator | Zero denominators never produce NaN or Infinity | functional | 1 | binary | http_exchange |
| FUNC-08.single-timeline | A comparison of fewer than two timelines is rejected | functional | 1 | binary | http_exchange |

### FUNC-09: Import, export and sharing (2 points)

Versioned JSON documents and read-only sharing. Specification sections: 5, 6, 18. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| FUNC-09.export-versioned | The export is a versioned JSON document | functional | 1 | binary | http_exchange |
| FUNC-09.export-complete | The export contains rules, timelines, snapshots and events | functional | 1 | proportional: mandatory export sections listed in section 18 | http_exchange |
| FUNC-09.round-trip | An exported universe can be imported with identical state | functional | 2 | binary | http_exchange |
| FUNC-09.malformed-import | Malformed import documents are rejected | functional | 1 | binary | http_exchange |
| FUNC-09.share-read | A shared universe is readable by the grantee | functional | 1 | binary | http_exchange |

## ARCH: Architecture and code quality (15 points)

### ARCH-01: Required technology stack (3 points)

Objective compliance with the mandatory stack. Specification sections: 2. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-01.backend-stack | Backend uses Go, Gin and pgx | static | 2 | proportional: required backend technologies | source_reference |
| ARCH-01.go-version | The Go module targets Go 1.26 | static | 1 | binary | source_reference |
| ARCH-01.frontend-stack | Frontend uses the required libraries | static | 2 | proportional: required frontend technologies | source_reference |
| ARCH-01.postgres-version | Compose uses PostgreSQL 17 | static | 1 | binary | source_reference |
| ARCH-01.no-prohibited-infrastructure | No prohibited service or external AI dependency is present | static | 1 | binary | source_reference |

### ARCH-02: Separation of concerns (3 points)

Simulation logic independent of HTTP and database details. Specification sections: 8. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-02.engine-isolation | Simulation packages do not import HTTP or database libraries | static | 1 | binary | source_reference |
| ARCH-02.layering-review | Transport, domain, persistence and UI responsibilities are separated. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 2 | proportional: rating scale | reviewer_note |

### ARCH-03: Modularity and maintainability (2 points)

Cohesive modules, readable code and testable boundaries. Specification sections: 1, 8. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-03.modularity-review | Modules are cohesive with explicit boundaries. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |
| ARCH-03.maintainability-review | Code is readable, consistent and testable. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |

### ARCH-04: Error handling (1 points)

Errors are propagated, classified and reported safely. Specification sections: 16, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-04.error-handling-review | Errors are handled explicitly and reported without leaking internals. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |

### ARCH-05: Database design (2 points)

Versioned migrations, constraints and transaction boundaries. Specification sections: 13, 17. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-05.versioned-migrations | Versioned SQL migrations are present | static | 1 | binary | source_reference |
| ARCH-05.schema-constraints | Migrations define foreign keys, unique constraints and indexes | static | 1 | proportional: constraint kinds | source_reference |
| ARCH-05.transactions-review | Transaction boundaries and data access are sound. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 2 | proportional: rating scale | reviewer_note |

### ARCH-06: Concurrency management (2 points)

Bounded workers, cancellation and safe shared state. Specification sections: 2, 13. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-06.concurrency-review | Workers are bounded, cancellable and free of evident races. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |

### ARCH-07: Type safety and dependencies (1 points)

Strict typing and reproducible dependency resolution. Specification sections: 2. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-07.typescript-strict | TypeScript strict mode is enabled | static | 1 | binary | source_reference |
| ARCH-07.lockfiles | Dependency lock files are committed | static | 1 | proportional: lock files (Go and Node) | source_reference |
| ARCH-07.type-safety-review | Types model the domain without unjustified escape hatches. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |

### ARCH-08: API contract documentation (1 points)

A machine-readable OpenAPI description of the mandated API. Specification sections: 16, 22. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| ARCH-08.openapi-present | An OpenAPI document is present and parseable | static | 1 | binary | source_reference |
| ARCH-08.openapi-coverage | The OpenAPI document covers the mandated endpoints | static | 2 | proportional: mandated operations of section 16 | source_reference |

## SEC: Security and data integrity (10 points)

### SEC-01: Authentication enforcement (1 points)

Protected endpoints reject anonymous requests. Specification sections: 5, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-01.anonymous-rejected | Every protected endpoint rejects anonymous requests | security | 1 | binary | http_exchange |

### SEC-02: Ownership isolation (2 points)

Resources of one synthetic account are invisible to another. Specification sections: 5, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-02.foreign-read | Another account cannot read private resources | security | 2 | binary | http_exchange |
| SEC-02.foreign-write | Another account cannot modify private resources | security | 2 | binary | http_exchange |
| SEC-02.list-isolation | Lists never contain resources of other accounts | security | 1 | binary | http_exchange |
| SEC-02.foreign-job | Another account cannot read or cancel jobs | security | 1 | binary | http_exchange |
| SEC-02.foreign-compare | Another account cannot compare private timelines | security | 1 | binary | http_exchange |

### SEC-03: Read-only sharing (1 points)

Sharing grants no write capability. Specification sections: 5. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-03.shared-write-denied | A grantee cannot modify a shared universe | security | 1 | binary | http_exchange |

### SEC-04: Session, CSRF, CORS and headers (1 points)

Browser-facing protections. Specification sections: 5, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-04.session-cookie | Session cookies use HttpOnly and SameSite | security | 1 | binary | http_exchange |
| SEC-04.csrf | State-changing cross-origin requests are not accepted with ambient credentials | security | 1 | binary | http_exchange |
| SEC-04.cors | CORS does not grant credentials to arbitrary origins | security | 1 | binary | http_exchange |
| SEC-04.security-headers | Baseline HTTP security headers are present | security | 1 | proportional: baseline headers | http_exchange |

### SEC-05: Input and workload limits (1 points)

Bounded requests and safe error handling. Specification sections: 13, 16, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-05.malformed-json | Malformed JSON yields a client error | security | 1 | binary | http_exchange |
| SEC-05.request-size | An oversized request body is rejected | security | 1 | binary | http_exchange |
| SEC-05.job-length | Jobs beyond the default 1000 tick limit are rejected | security | 1 | binary | http_exchange |
| SEC-05.error-format | Errors are consistent JSON without internal details | security | 1 | binary | http_exchange |

### SEC-06: Secrets and storage practices (1 points)

Password hashing, secret handling and parameterised SQL. Specification sections: 5, 18, 19. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-06.password-hashing | A dedicated password hashing algorithm is used | static | 1 | binary | source_reference |
| SEC-06.no-committed-secrets | No credentials are committed to the repository | static | 1 | binary | source_reference |
| SEC-06.sql-construction | SQL is parameterised rather than built from strings | static | 1 | binary | source_reference |
| SEC-06.credentials-not-exposed | API responses and exports contain no credentials | security | 1 | binary | http_exchange |

### SEC-07: Persistence and data integrity (3 points)

Durability, recovery, idempotency and atomicity. Specification sections: 10, 12, 13, 17, 18. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| SEC-07.state-survives-restart | Universes, timelines and snapshots survive a restart | integration | 2 | binary | http_exchange |
| SEC-07.session-survives-restart | Persisted sessions survive a restart | integration | 1 | binary | http_exchange |
| SEC-07.migrations-rerun | The application becomes ready again on an already migrated database | integration | 1 | binary | http_exchange |
| SEC-07.job-recovery | An interrupted job is recovered without corrupting the timeline | integration | 2 | binary | http_exchange |
| SEC-07.event-idempotency | Events are not executed twice after a restart | integration | 1 | binary | http_exchange |
| SEC-07.branch-isolation | Branch isolation is preserved across a restart | integration | 1 | binary | http_exchange |
| SEC-07.import-atomicity | A rejected import leaves no partial data | integration | 1 | binary | http_exchange |
| SEC-07.concurrent-advance | Concurrent simulation requests never lose or duplicate ticks | integration | 1 | binary | http_exchange |

## UI: UI and UX (10 points)

### UI-01: Core workflows (3 points)

The primary workflows are operable in a real browser. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-01.register-login | Registration and login work in the browser | browser | 1 | binary | screenshot |
| UI-01.create-universe | A universe can be created in the browser | browser | 1 | binary | screenshot |
| UI-01.manage-factions | A faction can be added in the browser | browser | 1 | binary | screenshot |
| UI-01.run-simulation | A simulation can be executed from the control panel | browser | 1 | binary | screenshot |

### UI-02: Timelines, snapshots and comparison (2 points)

Exploration of alternative histories. Specification sections: 11, 14, 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-02.timeline-graph | The timeline graph renders existing timelines | browser | 1 | binary | screenshot |
| UI-02.branch-timeline | A timeline can be branched in the browser | browser | 1 | binary | screenshot |
| UI-02.inspect-snapshot | A historical snapshot can be inspected | browser | 1 | binary | screenshot |
| UI-02.comparison-charts | The comparison workspace renders charts | browser | 1 | binary | screenshot |

### UI-03: Editors and data exchange (1 points)

Rule and event editors, import and export. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-03.rule-editor | The rule editor is reachable and editable | browser | 1 | binary | screenshot |
| UI-03.event-editor | The event editor is reachable and editable | browser | 1 | binary | screenshot |
| UI-03.import-export | Export and import controls are functional | browser | 1 | binary | screenshot |

### UI-04: Interface states (1 points)

Errors, loading, empty states and confirmations. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-04.form-errors | Invalid login shows a visible error | browser | 1 | binary | screenshot |
| UI-04.clean-console | Core pages load without console errors or failed requests | browser | 1 | binary | screenshot |
| UI-04.states-review | Loading, empty, error and confirmation states are meaningful. Award 0.25 for each of: loading, empty, error, destructive-action confirmation. Reference a screenshot for each. | manual | 1 | proportional: states confirmed by the reviewer | reviewer_note |

### UI-05: Responsive layout (1 points)

Desktop, laptop and mobile viewports. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-05.no-overflow | Core pages have no horizontal overflow at each viewport | browser | 1 | proportional: viewports without horizontal overflow | screenshot |
| UI-05.responsive-review | Layouts remain usable at each viewport. Award one third per viewport (1440x900, 1280x800, 390x844) on which every captured page is usable. | manual | 1 | proportional: viewports rated usable | reviewer_note |

### UI-06: Basic accessibility (1 points)

Labelled controls and keyboard operation. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-06.labelled-controls | Form controls have accessible names | browser | 1 | proportional: visible form controls with an accessible name | screenshot |
| UI-06.keyboard-login | The login form is operable using only the keyboard | browser | 1 | binary | screenshot |

### UI-07: Visual quality (1 points)

Consistency, themes and readability judged by a reviewer. Specification sections: 15. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| UI-07.visual-review | The interface is consistent, readable and polished in both themes. Award 0.2 for each item of the visual checklist in docs/manual-review-checklist.md. | manual | 1 | proportional: checklist items | reviewer_note |

## TEST: Automated testing (10 points)

### TEST-01: Backend test suite (3 points)

The participant's Go test suite executed in isolation. Specification sections: 21. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| TEST-01.backend-suite | The Go test suite passes | test_evidence | 1 | proportional: executed tests that pass | test_report |

### TEST-02: Backend test coverage of the specification (3 points)

Meaningful coverage of the mandated topics. Specification sections: 21. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| TEST-02.backend-topics | Mandated backend topics are covered by meaningful tests. Award 1/18 per topic covered by a test that would fail if the behaviour were broken. Record the test name for each topic. | manual | 1 | proportional: the 18 backend topics listed in section 21 | reviewer_note |

### TEST-03: Frontend unit tests (1 points)

Component and workflow tests. Specification sections: 21. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| TEST-03.frontend-suite | The Vitest suite passes | test_evidence | 1 | proportional: executed tests that pass | test_report |

### TEST-04: End-to-end tests (2 points)

Playwright coverage of the mandated workflows. Specification sections: 21. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| TEST-04.e2e-suite | The Playwright suite passes | test_evidence | 1 | proportional: executed tests that pass | test_report |
| TEST-04.e2e-workflows | Mandated workflows are covered by meaningful Playwright tests. Award 1/6 per workflow covered end to end without mocked API responses. | manual | 1 | proportional: the 6 Playwright workflows listed in section 21 | reviewer_note |

### TEST-05: Continuous integration (1 points)

Automated checks on GitHub Actions. Specification sections: 2. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| TEST-05.ci-workflow | A GitHub Actions workflow runs backend and frontend tests | static | 1 | proportional: test commands present in workflows | source_reference |

## PERF: Performance (5 points)

### PERF-01: Read latency (1 points)

Latency of authenticated reads under bounded load. Specification sections: 23. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| PERF-01.read-latency | 95th percentile latency of authenticated universe reads | performance | 1 | ≤ 50 ms: 1; ≤ 150 ms: 0.5; ≤ 500 ms: 0.25; otherwise 0 | measurement |

### PERF-02: Simulation throughput (2 points)

Committed ticks per second for the maximum default job. Specification sections: 13, 23. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| PERF-02.ticks-per-second | Committed simulation ticks per second | performance | 1 | ≥ 200 ticks/s: 1; ≥ 100 ticks/s: 0.75; ≥ 50 ticks/s: 0.5; ≥ 20 ticks/s: 0.25; otherwise 0 | measurement |

### PERF-03: Domain operation latency (1 points)

Snapshot, fork, comparison and data exchange durations. Specification sections: 12, 14, 18, 23. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| PERF-03.snapshot-latency | 95th percentile latency of snapshot retrieval | performance | 1 | ≤ 75 ms: 1; ≤ 250 ms: 0.5; ≤ 750 ms: 0.25; otherwise 0 | measurement |
| PERF-03.fork-latency | Median duration of a historical fork | performance | 1 | ≤ 200 ms: 1; ≤ 1000 ms: 0.5; ≤ 3000 ms: 0.25; otherwise 0 | measurement |
| PERF-03.comparison-latency | Median duration of a two-timeline comparison | performance | 1 | ≤ 300 ms: 1; ≤ 1000 ms: 0.5; ≤ 3000 ms: 0.25; otherwise 0 | measurement |
| PERF-03.export-import-duration | Median duration of an export and import cycle | performance | 1 | ≤ 2000 ms: 1; ≤ 5000 ms: 0.5; ≤ 15000 ms: 0.25; otherwise 0 | measurement |

### PERF-04: Stability and resources (1 points)

Errors, memory and startup under the contract limits. Specification sections: 20, 23. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| PERF-04.error-rate | Error rate during the read workload | performance | 1 | ≤ 0 ratio: 1; ≤ 0.001 ratio: 0.5; otherwise 0 | measurement |
| PERF-04.memory-peak | Peak backend memory relative to its 512 MiB limit | performance | 1 | ≤ 256 MiB: 1; ≤ 448 MiB: 0.5; otherwise 0 | measurement |
| PERF-04.startup-time | Time from restart to readiness | performance | 1 | ≤ 15 s: 1; ≤ 45 s: 0.5; ≤ 90 s: 0.25; otherwise 0 | measurement |

## DEP: Deployment and documentation (5 points)

### DEP-01: Compose contract (2 points)

Static compliance with the deployment contract. Specification sections: 20. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| DEP-01.compose-file | A root-level compose.yaml defines the application | static | 1 | binary | source_reference |
| DEP-01.published-port | One loopback port is published through CHRONOS_PORT to 8080 | static | 1 | binary | source_reference |
| DEP-01.database-private | PostgreSQL is not published to the host | static | 1 | binary | source_reference |
| DEP-01.forbidden-options | No forbidden container options are used | static | 1 | binary | source_reference |
| DEP-01.health-checks | Database and application health checks are defined | static | 1 | proportional: long-running services with a health check | source_reference |
| DEP-01.resource-limits | The mandated CPU and memory limits are configured | static | 1 | proportional: mandated limits configured | source_reference |

### DEP-02: Container images (1 points)

Multi-stage builds and non-root execution. Specification sections: 20. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| DEP-02.multi-stage | Application images use multi-stage builds | static | 1 | proportional: Dockerfiles with several stages | source_reference |
| DEP-02.non-root | Application containers run as a non-root user | static | 1 | proportional: application Dockerfiles with a non-root user | source_reference |

### DEP-03: Runtime contract (1 points)

Health endpoints and a single HTTP entry point. Specification sections: 16, 20. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| DEP-03.health-endpoints | Health and readiness endpoints respond | functional | 1 | binary | http_exchange |
| DEP-03.single-entry-point | Frontend and API share one entry point | functional | 1 | binary | http_exchange |

### DEP-04: Documentation (1 points)

Required documents and environment template. Specification sections: 20, 22. Scoring: weighted. Applicability: always.

| Check | Requirement | Suite | Weight | Rule | Evidence |
|---|---|---|---|---|---|
| DEP-04.required-documents | All required documents are present and non-trivial | static | 1 | proportional: documents listed in section 22 | source_reference |
| DEP-04.environment-template | .env.example documents every Compose variable | static | 1 | proportional: Compose variables documented | source_reference |
| DEP-04.accuracy-review | Documentation matches the implemented behaviour. Score 1.0 / 0.75 / 0.5 / 0.25 / 0.0 using the anchors in docs/code-quality-review.md; cite file and line for every deduction. | manual | 1 | proportional: rating scale | reviewer_note |
