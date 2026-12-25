# Known limitations

These are deliberate, documented simplifications of the delivered system —
not hidden gaps.

1. **Replay uses current definitions.** `POST /timelines/:id/replay`
   recomputes from the earliest snapshot with the timeline's *current* rules
   and event definitions. Editing rules/events after execution can therefore
   make a replay diverge from the stored hash (which is exactly what the
   replay response reports via `match: false`). Snapshots themselves are
   immutable, so historical states are always inspectable as committed.

2. **Faction/relationship definitions vs. committed state.** Faction and
   relationship tables are the universe's initial-state definitions. Editing
   them refreshes the root timeline's tick-0 snapshot only while that
   timeline is still at tick 0 (and affects newly created timelines/forks
   made afterwards). Already-committed snapshots and forked timelines are
   never rewritten.

3. **Forking copies definitions.** A forked timeline receives copies of the
   parent's rules and event definitions (execution history is *not* copied).
   To make a child diverge, edit its own rules/events (e.g. disable an
   inherited event) — parent and siblings are unaffected.

4. **Relationship status is derived** from the score (≥ 25 cooperative,
   ≤ −25 hostile, otherwise neutral) rather than stored independently.

5. **The universe seed is stored but currently unused by the engine.** The
   rule set contains no random elements, so determinism does not depend on
   randomness; the seed is persisted and exported for future stochastic
   rules. Identical inputs always produce identical outputs with or without
   changing the seed.

6. **Predicates are flat** (single `AND`/`OR` over ≤ 64 conditions, one
   condition in the UI builder). Nested boolean expressions are not
   supported; API clients can still send multi-condition flat predicates.

7. **Snapshot listing bounds.** `GET .../snapshots?full=1` refuses more than
   2000 snapshots (use the tick/hash listing plus per-tick fetches beyond
   that). Comparison divergence scanning loads hashes for shared ticks.

8. **Single-node deployment.** The worker pool, SSE hub and job claiming are
   designed for one backend instance against one PostgreSQL database
   (job claiming itself is safe under `SKIP LOCKED`). Horizontal scaling of
   SSE subscribers across replicas is not implemented.

9. **Sharing is read-only only** (no write-role shares), per the product
   specification's sharing requirement.

10. **No production secrets management** is bundled: database credentials and
    cookie-secure mode come from environment variables supplied by the
    deployment environment (`.env` / orchestrator secrets).
