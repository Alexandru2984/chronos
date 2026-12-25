# Initial GitHub Actions results

This report summarizes the first recorded CI execution of each published
implementation, all triggered on 25 December 2026 (UTC) from the
`benchmark/<participant>/run-01` branches. The analysis uses saved run
metadata, job and step outcomes, failed-step logs and the workflow files at
the executed commits. No workflow was re-run.

Each participant wrote its own workflow. **A green run means only that the
checks that participant chose to run passed.** It is not evidence of
specification compliance, and a red run does not mean the whole application is
unusable.

## Aggregate outcome

| Outcome | Count | Participants |
|---|---|---|
| Success | 5 | claude-sonnet-5.5-high, gemini-4-carbon-high, gemini-4-hydrogen-high, gemini-4-neon-high, muse-ember-1.1 |
| Failure | 6 | beam-contributor, big-pickle, deepseek-v4.1-flash, hy4-flash, iceman-contributor-free, longcat-2.5 |
| Pending | 0 | |

## Runs

| Participant | Commit | Run | Result |
|---|---|---|---|
| beam-contributor | [`09fe83f`](https://github.com/Alexandru2984/chronos/commit/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a) | [51830526774](https://github.com/Alexandru2984/chronos/actions/runs/51830526774) | failure |
| big-pickle | [`35bf199`](https://github.com/Alexandru2984/chronos/commit/35bf199d3ab5bd2812f40dd0857d5c50390e6c46) | [51830523535](https://github.com/Alexandru2984/chronos/actions/runs/51830523535) | failure |
| claude-sonnet-5.5-high | [`1f9b54b`](https://github.com/Alexandru2984/chronos/commit/1f9b54b7aa53311d01c5df5fb8a85de8fcc37674) | [51830547793](https://github.com/Alexandru2984/chronos/actions/runs/51830547793) | success |
| deepseek-v4.1-flash | [`6c35ef0`](https://github.com/Alexandru2984/chronos/commit/6c35ef0f1a2746bea97a532682b90a71e967a502) | [51830523811](https://github.com/Alexandru2984/chronos/actions/runs/51830523811) | failure |
| gemini-4-carbon-high | [`5df6d53`](https://github.com/Alexandru2984/chronos/commit/5df6d53d8bdb7de3e45ea537e83ed676c1ea5f99) | [51830550182](https://github.com/Alexandru2984/chronos/actions/runs/51830550182) | success |
| gemini-4-hydrogen-high | [`0fe9f98`](https://github.com/Alexandru2984/chronos/commit/0fe9f982c727d513a9d0f586652c7294f6aff7b7) | [51830543351](https://github.com/Alexandru2984/chronos/actions/runs/51830543351) | success |
| gemini-4-neon-high | [`be8b5c9`](https://github.com/Alexandru2984/chronos/commit/be8b5c9e7a8bb55f40937fe10d60f3b29094e58a) | [51830539742](https://github.com/Alexandru2984/chronos/actions/runs/51830539742) | success |
| hy4-flash | [`f618705`](https://github.com/Alexandru2984/chronos/commit/f61870596f0de17c4b21847987f2a1719982fa79) | [51830536482](https://github.com/Alexandru2984/chronos/actions/runs/51830536482) | failure |
| iceman-contributor-free | [`728c6d5`](https://github.com/Alexandru2984/chronos/commit/728c6d58e8638c3ea41a627d688594fdb8628293) | [51830523567](https://github.com/Alexandru2984/chronos/actions/runs/51830523567) | failure |
| longcat-2.5 | [`1225356`](https://github.com/Alexandru2984/chronos/commit/122535689e4d655d4f8253eac7373d434ef475b4) | [51830530886](https://github.com/Alexandru2984/chronos/actions/runs/51830530886) | failure |
| muse-ember-1.1 | [`8d69fea`](https://github.com/Alexandru2984/chronos/commit/8d69feaa375642ae49521f6e9891dcd12cb11cd4) | [51830533740](https://github.com/Alexandru2984/chronos/actions/runs/51830533740) | success |

## Coverage differs widely

Legend: **✔** ran and passed, **✘** failed, **∅** defined but skipped or not
reached, **–** not part of the workflow.

### Backend

| Participant | Build | Vet | Go tests | Race detector | PostgreSQL available to tests |
|---|---|---|---|---|---|
| beam-contributor | ✔ | – | ✔ | – | – |
| big-pickle | ✔ | ✔ | ✔ | – | – |
| claude-sonnet-5.5-high | ✔ | ✔ (plus gofmt) | ✔ | ✔ | ✔ |
| deepseek-v4.1-flash | ✔ | ✔ | ✔ | – | ✔ |
| gemini-4-carbon-high | ✔ | – | ✔ | ✔ | ✔ |
| gemini-4-hydrogen-high | ✔ | – | ✔ | ✔ | ✔ |
| gemini-4-neon-high | ✔ | ✔ | ✔ | ✔ | ✔ |
| hy4-flash | ✔ | – | ✔ | ✔ | ✔ |
| iceman-contributor-free | ✔ | ✔ | ✔ | – | – |
| longcat-2.5 | ∅ | – | ✘ | – | ✔ |
| muse-ember-1.1 | ✔ | ✔ | ✔ (two packages) | – | ✔ |

Several database test suites skip themselves when no database is reachable.
For every workflow marked "PostgreSQL available", the environment variable set
by the workflow matches the one the tests read. Logs of successful steps were
not preserved, so it is **inferred**, not observed, that no database test was
skipped in successful runs.

### Frontend

| Participant | Type check | Unit tests | Production build |
|---|---|---|---|
| beam-contributor | ∅ (part of build) | ✘ | ∅ |
| big-pickle | ∅ (part of build) | ∅ | ∅ |
| claude-sonnet-5.5-high | ✔ | ✔ | ✔ |
| deepseek-v4.1-flash | ✔ | ✔ | ✔ |
| gemini-4-carbon-high | ✔ | ✔ | ✔ |
| gemini-4-hydrogen-high | ✔ | ✔ | ✔ |
| gemini-4-neon-high | ✔ | ✔ | ✔ |
| hy4-flash | ✔ | ✔ | ✔ |
| iceman-contributor-free | ∅ | ∅ | ∅ |
| longcat-2.5 | ✔ | ✔ | ✔ |
| muse-ember-1.1 | ✔ | ✔ | ✔ |

### Containers and browser tests

| Participant | Compose config | Image build | Stack start and readiness | Browser E2E |
|---|---|---|---|---|
| beam-contributor | – | – | – | – |
| big-pickle | – | – | – | – |
| claude-sonnet-5.5-high | ✔ | ✔ | ✔ | ✔ twice: dev servers and Compose stack |
| deepseek-v4.1-flash | ✔ | ✔ | ✔ | ✘ (Compose stack) |
| gemini-4-carbon-high | ✔ | – | – | ✔ (Go server with built frontend, no containers) |
| gemini-4-hydrogen-high | ✔ | – | – | – |
| gemini-4-neon-high | ✔ | – | – | – |
| hy4-flash | ✔ | ✔ | ✘ | ∅ |
| iceman-contributor-free | – | – | – | – |
| longcat-2.5 | ✔ | – | – | – |
| muse-ember-1.1 | ✔ | ✔ | – | – |

Browser test files exist but are not executed by CI for beam-contributor,
gemini-4-hydrogen-high, gemini-4-neon-high, iceman-contributor-free,
longcat-2.5 and muse-ember-1.1. big-pickle has no browser tests.

Of the five successful workflows, only claude-sonnet-5.5-high starts the
containerized application, and only claude-sonnet-5.5-high and
gemini-4-carbon-high run browser tests.

## Failure analysis

**Confirmed** means the log itself states the cause and the repository content
agrees. **Inferred** means the log shows the symptom and the cause was derived
from source and configuration, without a log line naming it.

| Participant | Failed job → step | Cause category | Confidence |
|---|---|---|---|
| beam-contributor | `frontend` → install/test/build | Missing package script | Confirmed |
| big-pickle | `frontend` → `actions/setup-node` | Lock file not committed | Confirmed |
| deepseek-v4.1-flash | `compose` → Playwright E2E | Origin check incompatible with reverse proxy | Inferred, high |
| hy4-flash | `compose` → start stack | Invalid NGINX configuration | Inferred, high |
| iceman-contributor-free | `frontend` → `npm ci` | Lock file out of sync | Confirmed |
| longcat-2.5 | `Backend tests and build` → tests | Concurrent schema migration race | Confirmed |

All six failures are attributable to participant-authored code, configuration
or repository content. None shows evidence of a GitHub Actions or provider
infrastructure fault.

### beam-contributor

- **Step:** `cd frontend && npm ci && npm run test && npm run build`.
- **Evidence:** `npm ci` succeeded; npm then reported `Missing script: "test"`.
  [`frontend/package.json`](https://github.com/Alexandru2984/chronos/blob/09fe83ff9724198fe3d507a5aeb0b6723ac41d1a/frontend/package.json)
  defines `dev`, `build`, `lint` and `preview` only, although Vitest is a
  dependency and a test file exists.
- **Attribution:** implementation (project configuration).
- **Skipped as a consequence:** the frontend build, including its type check.
- **Usability impact:** none directly. Whether the frontend builds is unknown.

### big-pickle

- **Step:** `actions/setup-node@v4`, npm cache configuration.
- **Evidence:** "Some specified paths were not resolved, unable to cache
  dependencies." The workflow points at `frontend/package-lock.json`, which is
  listed in the participant's
  [`.gitignore`](https://github.com/Alexandru2984/chronos/blob/35bf199d3ab5bd2812f40dd0857d5c50390e6c46/.gitignore)
  and is not in the repository.
- **Attribution:** implementation (repository hygiene and CI configuration).
- **Skipped as a consequence:** install, tests and build of the frontend.
- **Usability impact:** builds are not reproducible from committed versions.
  Whether the frontend builds is unknown.

### deepseek-v4.1-flash

- **Step:** `npx playwright test` against the running Compose stack. Both tests
  failed.
- **Evidence:** after submitting the registration form the browser stayed on
  `/register` until timeout. The stack had passed its readiness wait.
- **Probable cause:** the NGINX proxy forwards `Host $host`, which drops the
  port
  ([`frontend/nginx.conf`](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/frontend/nginx.conf)),
  while the backend requires the browser `Origin` to equal scheme plus `Host`
  ([`server.go` L197-L233](https://github.com/Alexandru2984/chronos/blob/6c35ef0f1a2746bea97a532682b90a71e967a502/backend/internal/api/server.go#L197-L233)).
  On a non-default port such as 8080 the two cannot match, so state-changing
  browser requests would be rejected.
- **Why only inferred:** no backend log or response status was preserved.
- **Attribution:** implementation. The backend and frontend jobs passed because
  neither exercises the proxy path.
- **Usability impact:** high if confirmed. Registration, login and every other
  write from a browser would fail in the documented deployment.

### hy4-flash

- **Step:** start the stack, wait for `/readyz`, then run Playwright.
- **Evidence:** PostgreSQL and the backend became healthy, the frontend
  container started, and the readiness request through it was first reset and
  then refused.
- **Probable cause:**
  [`frontend/nginx.conf`](https://github.com/Alexandru2984/chronos/blob/f61870596f0de17c4b21847987f2a1719982fa79/frontend/nginx.conf)
  is a complete main configuration (`pid`, `events`, `http`) but the
  Dockerfile copies it to `/etc/nginx/conf.d/default.conf`, which the base
  image includes inside its own `http` block. Those directives are not allowed
  there, so NGINX cannot start.
- **Why only inferred:** container logs were not collected.
- **Attribution:** implementation.
- **Skipped as a consequence:** all browser tests.
- **Usability impact:** high if confirmed. The only published entry point would
  not serve requests. A second, latent origin-check problem of the same kind as
  deepseek-v4.1-flash is described in the
  [participant report](participants/hy4-flash.md).

### iceman-contributor-free

- **Step:** `npm ci`.
- **Evidence:** `package.json` and the lock file are out of sync; npm lists
  `@playwright/test` and its dependencies as missing from the lock file.
- **Attribution:** implementation (dependency management).
- **Skipped as a consequence:** frontend type check, tests and build.
- **Usability impact:** high. The
  [frontend Dockerfile](https://github.com/Alexandru2984/chronos/blob/728c6d58e8638c3ea41a627d688594fdb8628293/frontend/Dockerfile)
  also runs `npm ci`, so the frontend image build, and therefore
  `docker compose up --build`, is expected to fail for the same reason
  (inferred; no image was built).

### longcat-2.5

- **Step:** `go test ./...`.
- **Evidence:** the `api` and `sim` packages passed. All four tests of the
  `store` package failed while applying migrations with a duplicate key on the
  PostgreSQL type catalog (SQLSTATE 23505).
- **Cause:** `go test` runs packages in parallel, both the `api` and `store`
  suites migrate the same database, and the migration runner takes no lock
  ([`db.go` L81-L136](https://github.com/Alexandru2984/chronos/blob/122535689e4d655d4f8253eac7373d434ef475b4/backend/internal/store/db.go#L81-L136)).
- **Attribution:** implementation (test isolation, and a migration runner that
  is unsafe under concurrent start).
- **Skipped as a consequence:** the backend build step. The four failing tests
  (concurrent job rejection, fork isolation, cancellation and restart recovery,
  event idempotency) never reached their assertions, so CI says nothing about
  those behaviours.
- **Usability impact:** low for a single backend instance. The failure would be
  intermittent in other environments.

## Recurring categories

| Category | Participants |
|---|---|
| Dependency manifest or lock file defects | beam-contributor, big-pickle, iceman-contributor-free |
| Reverse-proxy or container integration defects, visible only when the full stack runs | deepseek-v4.1-flash, hy4-flash |
| Shared test database without migration locking | longcat-2.5 |

The second category matters for reading the green runs: workflows that never
start the Compose stack cannot detect this class of defect.
