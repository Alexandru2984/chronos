# Limitations

This file records known limitations and deliberate scope boundaries of the implementation.

## Simulation and rules
- Simulation values are signed 64-bit integers; there are no fractional resources. Extreme values
  near the configured maxima return an overflow error and fail the job without committing the tick.
- Technology growth is a simple deterministic percentage growth plus conditional/event deltas; there
  is no technology tree or per-faction research model.
- Conditional rules apply as additive per-tick deltas and flat production/consumption bonuses to
  all factions (they do not target a single faction, unlike conditional events). Targeting a faction
  is available through conditional events and their `target_faction_id`.
- Conditional event predicates are evaluated against the post-stability state; effects of multiple
  conditional events in the same tick do not recursively trigger additional events (by design).
- Probability basis points `0` and `10000` both mean 100% (always). To express never, disable the
  event.
- Rules for a timeline can only be changed before the timeline advances beyond its base tick. The
  universe's initial definition (factions, relationships, seed, initial rules) locks once the root
  advances or another timeline exists. Changing initial definitions requires duplicating the
  universe; changing future rules on a branch is possible at its base tick (for example after
  forking at a historical tick).
- Events are immutable after creation except for name, description, and enabled flag (and enabled
  cannot change after execution). Deleting an event with execution history is blocked. Editing an
  event's effects or trigger requires deleting a pending event and creating a new one.

## Job execution and recovery
- Jobs are not resumed mid-run after a process crash or restart; running jobs are marked
  `interrupted` with the last committed tick preserved. Queued jobs are resumed. A new simulation
  job can be started from the preserved tick.
- The default maximum ticks per job is 1000 (`CHRONOS_MAX_JOB_TICKS`). The absolute timeline tick
  limit is 1,000,000.
- Job progress SSE uses an in-process broker with database polling fallback and is designed for a
  single backend process. Multiple backend replicas against one database still enforce job
  uniqueness via the database index, but cross-replica live updates rely on the 1-second poller in
  the SSE handler rather than shared pub/sub.
- Cancellation is cooperative: the engine finishes committing the current tick in progress (or
  observes cancellation before committing) and stops; the last successfully committed tick is
  preserved.

## Comparison
- Comparisons are capped at 8 timelines and 5000 history ticks. Comparing longer histories requires
  specifying an earlier tick or is rejected with a validation error.
- Aggregate comparison metrics are sums across factions (including technology and stability);
  averages are not reported in the comparison summary, though faction-level side-by-side values are
  available.
- Divergence tick detection is based on canonical state hash differences. If two timelines have
  identical canonical states at every tick up to the comparison tick, `divergence_tick` is null even
  if they were forked from different parents.
- Executed-event differences are computed at the compare tick (used for the pair's event lists);
  current-state comparisons include current tick and cumulative metrics separately.

## Frontend and UX
- The UI limits simulation requests to 1000 ticks per job in the form (matching the default
  `CHRONOS_MAX_JOB_TICKS`); if the server limit is configured lower, the server rejects larger
  values with an error message.
- Snapshot range requests are capped at 5000 ticks per request; the UI slider loads one snapshot at
  a time and the timeline chart requests full state snapshots in that range.
- The interactive timeline graph lays out nodes hierarchically in creation order; it is not a
  general graph editor (timelines are only created via fork).
- Dark-mode chart tooltips use a hardcoded light tooltip style for readability; Recharts inline
  styles are allowed by the CSP (`style-src 'unsafe-inline'`).
- Accessibility: forms use labels, error association, dialog roles, focus handling and keyboard
  Escape/close behavior. A full focus trap inside modals beyond initial focus and Escape handling is
  not implemented. Automated accessibility audits were not run.

## Authentication and sharing
- No email verification, password reset, OAuth/SSO, MFA, or account deletion endpoint (universe
  deletion exists; account deletion is not exposed in the UI).
- Sharing is read-only via revocable link tokens, not per-user ACL grants. Tokens are shown once;
  if lost, revoke and create a new link.
- Auth rate limiting is in-memory per IP and resets on restart; multi-instance deployments should
  add ingress rate limiting.

## Infrastructure and verification
- No Docker daemon was available in the benchmark sandbox. `docker compose config` validated the
  stack definition, but the built images and containers were not started here. CI includes a
  Compose + Playwright job; local verification used native Go/Node processes and a local
  PostgreSQL server (version 18.7) whereas Compose uses `postgres:17-alpine`.
- Database migrations are embedded in the backend binary and run automatically on startup. There
  is no separate migration downgrade tool; rollback is by redeploying a previous application
  revision and restoring a backup if a future migration is destructive.
- Snapshot storage grows linearly with committed ticks (one JSONB state row per tick per timeline).
  There is no automatic snapshot compaction or retention policy; archives and unused timelines can
  be deleted (non-root leaves) or universes deleted to reclaim space.
- The frontend bundle is a single large chunk (approximately 900 kB uncompressed / 260 kB gzipped)
  including React Flow and Recharts; code splitting was not added.
- Import/export schema version is 1 only; future versions must be migrated explicitly.
