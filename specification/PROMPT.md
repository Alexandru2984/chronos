# CHRONOS — Branching Universe Simulation Engine

## 1. Mission

Build Chronos, a complete, original, production-oriented web
application for creating fictional universes, defining their laws,
simulating their evolution, branching historical timelines, and
comparing alternative outcomes.

This is an independent agentic software engineering benchmark.

You are responsible for the complete implementation, including
architecture, backend, frontend, database, simulation algorithms,
testing, documentation and containerization.

Do not build a superficial dashboard or a CRUD-only prototype.
The simulation engine must be real, functional, deterministic,
persistent and independently testable.

Work autonomously. Make reasonable engineering decisions where
the specification intentionally leaves implementation details open.

Do not request additional user input unless an unavoidable blocker
prevents further progress.

## 2. Mandatory technology stack

Backend:
- Go 1.26
- Gin HTTP framework
- pgx PostgreSQL driver
- Standard Go concurrency primitives
- REST API
- Server-Sent Events
- OpenAPI documentation

Frontend:
- React
- TypeScript with strict mode
- Vite
- Tailwind CSS
- React Flow for timeline visualization
- Recharts for statistical visualization
- Responsive desktop and mobile layouts

Database:
- PostgreSQL 17
- Versioned SQL migrations
- Transactional persistence

Testing:
- Go testing
- Vitest
- Playwright

Infrastructure:
- Docker
- Docker Compose
- Multi-stage builds
- GitHub Actions

Do not introduce Redis, Kafka, MongoDB, external AI APIs,
commercial dependencies or additional infrastructure services.

The backend must contain the authoritative simulation engine.
Do not implement simulation logic exclusively in the frontend.

## 3. Repository and working environment

The operator provides a dedicated working directory and an
identical baseline Git commit for every benchmark participant.

Read the applicable AGENTS.md instructions before beginning.

Read BENCHMARK_RUN_ID and BENCHMARK_BRANCH from the environment.

Create your own local Git branch using BENCHMARK_BRANCH before
making any implementation changes.

Never modify the main branch.

Make small, meaningful commits after each completed feature,
implementation phase or fix.

Commit messages must be concise and written in English.

Do not add AI attribution, Co-authored-by trailers, generated-by
messages, artificial contributors or automated attribution.

All repository documentation must be written in English.

Do not push during implementation.
The benchmark operator will publish your branch after evaluation.

Do not access other benchmark implementations, directories,
branches, transcripts or results.

Never modify the host operating system, existing VPS services,
global configuration, Cloudflare configuration, host NGINX
configuration or unrelated repositories.

Do not access credentials belonging to unrelated applications.

## 4. Product concept

Chronos allows users to construct fictional worlds and explore
alternative histories through deterministic simulations.

Example:

A universe begins with three civilizations, limited resources,
different technological capabilities and diplomatic relationships.

At tick 100, the user creates three alternative timelines:

- A cooperative future.
- An isolationist future.
- A future affected by resource scarcity.

Each timeline evolves independently from the same historical state.

Users can inspect historical snapshots, compare statistical
outcomes and identify which decisions caused divergences.

The application must support original user-created universes,
not only hardcoded demonstration scenarios.

## 5. Authentication and authorization

Implement:

- User registration.
- Login and logout.
- Secure password hashing.
- Secure session management.
- User profile.
- Ownership-based authorization.
- Private universes.
- Read-only sharing.
- Account-level isolation.

Every protected API endpoint must enforce authorization
on the backend.

Never rely exclusively on frontend authorization.

Do not store plaintext passwords or session credentials.

## 6. Universe management

Users must be able to:

- Create a universe.
- Edit its metadata.
- Duplicate a universe.
- Archive and restore a universe.
- Delete a universe with confirmation.
- Configure its simulation seed.
- Configure its initial state.
- Configure simulation rules.
- View all associated timelines.
- Import and export universe definitions.

Each universe has:

- Unique identifier.
- Owner.
- Name.
- Description.
- Creation timestamp.
- Modification timestamp.
- Simulation seed.
- Schema version.
- Initial simulation configuration.

## 7. Entity system

Support civilizations or factions as first-class entities.

Each faction has:

- Stable identifier.
- Name.
- Description.
- Population.
- Food.
- Energy.
- Materials.
- Technology level.
- Stability.
- Production modifiers.
- Consumption modifiers.

Support diplomatic relationships between factions.

Relationships must include:

- Source faction.
- Target faction.
- Relationship score from -100 to 100.
- Cooperation or hostility status.

Users must be able to configure entities and relationships
through the frontend.

## 8. Deterministic simulation engine

Implement a discrete tick-based simulation engine.

The same initial state, seed, rules and ordered event sequence
must always produce the same resulting state.

Do not depend on:

- Wall-clock time.
- Unordered map iteration.
- Database retrieval order.
- Global random generators.
- Goroutine scheduling order.

Use stable entity ordering.

Use explicit deterministic random state where randomness is needed.

Simulation calculations must be independent of HTTP handlers
and database implementation details.

Use signed 64-bit integers for core simulation values.

Validate numerical ranges and prevent integer overflow.

### 8.1 Initial state

Each faction starts with:

- population >= 0
- food >= 0
- energy >= 0
- materials >= 0
- technology between 0 and 1000
- stability between 0 and 1000

The default simulation rules are:

- food production: 2 units per population unit per tick
- food consumption: 1 unit per population unit per tick
- energy production: 1 unit per population unit per tick
- energy consumption: 1 unit per population unit per tick
- materials production: floor(population / 10)
- population growth: 100 basis points per tick
- shortage population decline: 200 basis points per tick
- shortage stability penalty: 20 points per tick
- normal stability recovery: 5 points per tick

One basis point equals 0.01 percent.

### 8.2 Tick execution order

For each tick:

1. Load the previous committed state.
2. Apply scheduled events in stable identifier order.
3. Calculate resource production.
4. Calculate resource consumption.
5. Detect shortages.
6. Apply population changes.
7. Update stability.
8. Evaluate conditional events.
9. Persist the new state and event records.
10. Publish a committed progress notification.

Use the population at the beginning of the production phase
for all production and consumption calculations.

A shortage exists when available food or energy cannot satisfy
the corresponding consumption requirement.

Resources must never become negative.

When no shortage exists:

population += floor(population * growth_basis_points / 10000)

When a shortage exists:

population -= floor(population * decline_basis_points / 10000)

Clamp population to zero or above.

Apply the configured stability penalty or recovery.

Clamp stability to the range 0 through 1000.

Conditional events are evaluated once after stability updates.
Their effects apply to the resulting state of that tick.
Do not recursively evaluate additional conditional events
within the same tick.

### 8.3 Reference test scenario

Initial faction:

population = 100
food = 100
energy = 100
materials = 100
technology = 10
stability = 500

Default rules, no events.

Expected state after tick 1:

population = 101
food = 200
energy = 100
materials = 110
technology = 10
stability = 505

Expected state after tick 2:

population = 102
food = 301
energy = 100
materials = 120
technology = 10
stability = 510

This scenario must pass exactly.

## 9. Rule engine

Users must be able to configure simulation rules.

Support:

- Resource production rates.
- Resource consumption rates.
- Population growth rates.
- Population decline rates.
- Stability penalties.
- Stability recovery.
- Technology modifiers.

Implement a validated declarative rule representation.

Support conditional rules using:

- greater than
- greater than or equal
- less than
- less than or equal
- equal
- not equal

Support logical AND and OR.

Do not execute arbitrary JavaScript, shell commands, SQL,
Go source code or dynamically supplied executable code.

Rules must have stable identifiers and explicit priorities.

Reject invalid fields, invalid operators and out-of-range values.

## 10. Event engine

Support scheduled and conditional events.

Scheduled events execute at a specified tick.

Conditional events execute when their configured predicate
becomes true.

Supported event effects:

- Increase or decrease food.
- Increase or decrease energy.
- Increase or decrease materials.
- Increase or decrease population.
- Modify technology.
- Modify stability.
- Modify diplomatic relationship scores.

Every event must include:

- Stable identifier.
- Name.
- Description.
- Trigger configuration.
- Effect configuration.
- Execution status.
- Associated timeline.
- Execution tick.

Support one-time conditional events.

An event must not execute twice accidentally after restart,
retry or replay.

Persist event execution history.

## 11. Timeline engine

Every universe begins with a root timeline at tick zero.

A timeline contains:

- Stable identifier.
- Universe identifier.
- Parent timeline identifier, if any.
- Fork tick.
- Name.
- Description.
- Current tick.
- Simulation configuration.
- Status.

Support:

- Root timeline creation.
- Timeline branching.
- Nested branching.
- Branching from historical ticks.
- Independent advancement of timelines.
- Timeline renaming.
- Timeline archiving.
- Timeline deletion with appropriate validation.

A child timeline must inherit the exact committed state of its
parent at the selected fork tick.

Changes in a child timeline must never mutate its parent,
siblings or historical snapshots.

Reject invalid fork ticks.

Prevent cyclic timeline relationships.

The timeline graph must be displayed interactively.

## 12. Snapshots and replay

Persist historical simulation states.

Users must be able to inspect any committed tick.

Support:

- Snapshot retrieval.
- Historical state inspection.
- State comparison.
- Deterministic replay.
- Timeline reconstruction.

A replay using identical inputs must reproduce identical
canonical simulation state.

Define a canonical state serialization format.

Provide SHA-256 state hashes.

Exclude database identifiers, wall-clock timestamps and
operational metadata from deterministic state hashes.

Document the canonical serialization format.

## 13. Simulation execution

Support:

- Single-tick advancement.
- Multi-tick advancement.
- Asynchronous simulation jobs.
- Job progress.
- Cancellation.
- Failure reporting.
- Restart recovery.

Use bounded Go worker concurrency.

Do not create unlimited goroutines.

Do not allow multiple conflicting simulation jobs to modify
the same timeline concurrently.

Persist each committed tick transactionally.

Cancellation must preserve the last successfully committed tick.

Recover interrupted jobs safely after application restart.

Enforce configurable execution limits.

The default maximum job length is 1000 ticks.

## 14. Comparison engine

Allow users to compare at least two timelines.

Support comparisons of:

- Population.
- Food.
- Energy.
- Materials.
- Technology.
- Stability.
- Executed events.
- Current simulation tick.

Display:

- Absolute differences.
- Percentage differences where mathematically defined.
- Historical charts.
- Timeline divergence points.
- Side-by-side entity state.

Do not produce NaN or Infinity for zero denominators.

## 15. Frontend requirements

Build a polished, original interface.

The application must include:

- Authentication pages.
- Universe dashboard.
- Universe creation wizard.
- Universe editor.
- Faction editor.
- Resource configuration.
- Rule editor.
- Event editor.
- Interactive timeline graph.
- Simulation control panel.
- Live simulation progress.
- Historical state inspector.
- Timeline comparison workspace.
- Import and export interface.
- User settings.

Design requirements:

- Responsive layouts.
- Consistent visual language.
- Accessible forms.
- Keyboard navigation.
- Meaningful loading states.
- Empty states.
- Error states.
- Confirmation dialogs for destructive actions.
- Dark and light themes.
- Readable charts and timeline labels.

Do not use placeholder pages for mandatory functionality.

Do not use fake statistics or mock API responses in production.

## 16. REST API

Use /api/v1 as the API prefix.

Implement and document at least:

GET    /healthz
GET    /readyz

POST   /api/v1/auth/register
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
GET    /api/v1/auth/me

GET    /api/v1/universes
POST   /api/v1/universes
GET    /api/v1/universes/:id
PATCH  /api/v1/universes/:id
DELETE /api/v1/universes/:id

GET    /api/v1/universes/:id/timelines
POST   /api/v1/universes/:id/timelines

GET    /api/v1/timelines/:id
PATCH  /api/v1/timelines/:id
DELETE /api/v1/timelines/:id

POST   /api/v1/timelines/:id/fork
POST   /api/v1/timelines/:id/simulate

GET    /api/v1/timelines/:id/snapshots
GET    /api/v1/timelines/:id/snapshots/:tick

GET    /api/v1/timelines/:id/events
POST   /api/v1/timelines/:id/events

GET    /api/v1/jobs/:id
POST   /api/v1/jobs/:id/cancel
GET    /api/v1/jobs/:id/stream

POST   /api/v1/compare

GET    /api/v1/universes/:id/export
POST   /api/v1/universes/import

Additional endpoints are allowed when required.

Use appropriate HTTP status codes.

Provide consistent JSON error responses.

Validate all request bodies.

Document request and response schemas using OpenAPI.

## 17. Database requirements

Use PostgreSQL as the authoritative persistent data store.

Implement versioned migrations.

Use foreign keys, unique constraints, indexes and appropriate
transaction boundaries.

Persist:

- Users.
- Sessions.
- Universes.
- Factions.
- Relationships.
- Timeline definitions.
- Simulation rules.
- Scheduled events.
- Conditional events.
- Event execution records.
- Snapshots.
- Simulation jobs.
- Sharing permissions.

Do not store essential application state exclusively in memory.

Avoid unnecessary N+1 queries.

Ensure timeline isolation at the database and application levels.

## 18. Import and export

Use versioned JSON documents.

Export complete universe definitions, rules, timelines,
snapshots and event histories.

Do not export authentication credentials or session tokens.

Validate imported data before persistence.

Reject malformed documents, cyclic references and invalid
simulation values.

Import operations must be transactional.

## 19. Security requirements

Implement:

- Parameterized SQL queries.
- Password hashing.
- Secure session handling.
- CSRF protection where applicable.
- Input validation.
- Authorization on every protected resource.
- Request size limits.
- Simulation execution limits.
- Safe error handling.
- Appropriate HTTP security headers.
- Restricted CORS configuration.

Do not expose database credentials.

Do not commit secrets.

Do not add arbitrary code execution capabilities.

Use synthetic demonstration data only.

## 20. Deployment contract

Deliver a root-level compose.yaml.

The operator must be able to start the application using:

docker compose -p PROJECT_NAME up -d --build

The application must expose one HTTP entry point.

The frontend and API must be accessible through that entry point.

Use CHRONOS_PORT to configure the published host port.

Bind the published port exclusively to 127.0.0.1.

Use port 8080 as the internal HTTP entry point.

Do not publish PostgreSQL directly to the host.

Do not use fixed container names.

Do not use host networking.

Do not use privileged containers.

Do not mount the Docker socket.

Do not mount unrelated host directories.

Use independent Compose networks and volumes.

Use non-root application containers.

Provide database and application health checks.

Provide automatic database migration execution.

Provide a documented .env.example.

Provide multi-stage Docker builds.

Runtime resource limits:

- Backend: 1 CPU, 512 MiB RAM.
- Frontend: 0.25 CPU, 128 MiB RAM.
- PostgreSQL: 0.5 CPU, 512 MiB RAM.

Do not configure public DNS, Cloudflare Tunnels or host NGINX.

The deployment team handles external access after the benchmark.

## 21. Testing requirements

Write meaningful automated tests.

Backend tests must cover:

- Reference simulation scenario.
- Deterministic execution.
- Resource shortage behavior.
- Population changes.
- Numerical boundaries.
- Invalid rule rejection.
- Scheduled event execution.
- Conditional event execution.
- Event execution idempotency.
- Timeline branching.
- Historical snapshot integrity.
- Parent and child isolation.
- Replay consistency.
- Concurrent simulation job rejection.
- Job cancellation.
- Authentication.
- Authorization.
- Import validation.

Frontend tests must cover critical components and user workflows.

Playwright tests must cover:

- Registration and login.
- Universe creation.
- Faction creation.
- Simulation execution.
- Timeline branching.
- Timeline comparison.

Do not weaken tests to hide implementation defects.

## 22. Documentation

Provide:

- README.md
- docs/architecture.md
- docs/simulation-engine.md
- docs/api.md
- docs/deployment.md
- docs/testing.md
- docs/security.md
- docs/limitations.md
- OpenAPI specification

Document actual behavior.

Do not claim features are implemented when they are incomplete.

Include reproducible build and startup commands.

## 23. Implementation priorities

Priority 1:
- Correct deterministic simulation engine.
- Persistent universes and timelines.
- Working authentication and authorization.
- Historical snapshots and branching.
- Functional REST API.
- Working containerized application.

Priority 2:
- Rule and event engines.
- Asynchronous execution.
- Timeline comparison.
- Complete frontend workflows.
- Automated tests.

Priority 3:
- Visual polish.
- Advanced visualization.
- Additional usability improvements.
- Performance optimization.
- Comprehensive documentation.

Prefer working core functionality over superficial breadth.

## 24. Final verification

Before finishing:

- Run backend tests.
- Run frontend tests.
- Run TypeScript checks.
- Build the backend.
- Build the frontend.
- Validate Docker Compose configuration.
- Verify migration files.
- Check for accidentally committed secrets.
- Verify Git status.
- Commit remaining completed work.

Only start containers if the benchmark environment explicitly
provides an isolated Docker runtime.

Do not access the production host Docker socket.

Do not modify existing host services to make tests pass.

## 25. Final report

Provide a factual summary containing:

- Completed features.
- Incomplete features.
- Architectural decisions.
- Test commands and results.
- Known bugs.
- Known limitations.
- Security considerations.
- Deployment instructions.
- Final Git commit.

Never fabricate test results.

Do not hide failures.

Do not compare your implementation with other models.

Begin implementation immediately after creating your assigned
Git branch.
