# Limitations

This document records known limitations of the current implementation so they
are not mistaken for completed behaviour.

## Simulation scope

- One tick is a global step; there are no per-faction staggered phases.
- Production rates are integers per population unit. Fractional rates require
  scaling by using modifiers (basis points).
- The default engine consumes no randomness; the deterministic `SplitMix64`
  helper exists but no built-in rule uses it.
- Rules and events apply globally/per faction; there is no per-tile geography,
  spatial movement or combat model.
- Materials shortages do not affect population or stability by default; only
  food and energy count as survival shortages.
- Conditional rules share the conditional-event predicate vocabulary but do
  not themselves produce execution-history rows.

## Scale and performance

- A job request is capped at 1000 ticks, and each timeline stores every tick's
  full snapshot. Long-running universes grow linearly in storage.
- Comparison divergence scans at most 5000 ticks and chart series are sampled
  to at most 200 points per timeline.
- Replay is synchronous and bounded by `current_tick + 1000`.
- The worker pool is process-local; multiple backend replicas would each run
  their own workers, though the database uniqueness constraint still prevents
  two active jobs on one timeline.

## Frontend

- The timeline graph uses simple depth/row positioning rather than a full
  automatic layered layout; very large branch trees may need panning.
- Charts show aggregate population/food/stability history and faction-level
  side-by-side values; they do not plot every resource for every faction over
  time.
- Export is available to read-only shared users as well as owners. Documents
  contain no credentials or session tokens; revoking a share removes access
  immediately.

## Operations

- No horizontal pod autoscaling, external metrics or log shipping; logs go to
  the container stdout.
- Backups are the operator's responsibility (`pg_dump` against the named
  volume). There is no automated backup or point-in-time recovery.
- Login rate limiting and SSE fan-out are per instance.
- Migrations are forward-only in this release; down migrations are not
  provided.

## Browser support

- Modern evergreen browsers with ES2022 support, `fetch`, `EventSource` and
  CSS custom properties. Internet Explorer is not supported.
