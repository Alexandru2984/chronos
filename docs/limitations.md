# Limitations

- Single-node progress delivery: SSE subscribers are tracked in-process. Multiple backend replicas would need a shared broker for live SSE events; job state and committed ticks remain consistent through PostgreSQL, and `/api/v1/jobs/:id` can be polled as a fallback.
- Blueprint editing (factions, relationships, root rules/events) is only permitted while the root timeline is at tick 0. For running simulations, per-timeline rules and events provide configuration changes; existing factions and relationships cannot be added or removed mid-simulation.
- Timeline parent pointers are immutable; reparenting is not supported. Forking is the only way to create new branches, and timelines cannot be merged.
- The deterministic SplitMix64 PRNG state is maintained and advanced every tick for reproducibility, but default rules and effects do not consume randomness.
- Conditional rules are evaluated once per tick in fixed priority order and do not recursively trigger other conditional rules in the same tick, by design.
- Comparison aligns timelines at `min(current_tick)` (or an earlier requested tick) and loads up to 1000 snapshots and 1000 event executions per timeline.
- Session expiry is fixed at token creation (no rolling renewal).
- Login rate limiting is per-process in-memory; a multi-replica deployment should add a shared limiter at the edge.
- No email delivery, account recovery, or third-party identity providers are implemented.
