# Simulation Engine & Canonical Serialization

## Deterministic Guarantees

The simulation engine (`backend/internal/sim`) is pure and deterministic:
- **No wall-clock time** is read during tick execution.
- **No unordered map iteration** affects calculations or outputs; all slices (`Factions`, `Relationships`, `Rules`, `ScheduledEvents`, `ConditionalEvents`, `FiredOneTimeEvents`) are sorted by stable identifiers before execution and before hashing.
- **Explicit deterministic PRNG**: Uses SplitMix64 (`InitRNG(seed)`, `NextRNG(state)`), persisted in every snapshot as `rng_state`.
- **Signed 64-bit integer arithmetic**: Core quantities use `int64` with overflow-safe helpers (`SafeAdd`, `SafeSub`, `SafeMul`, `MulDivFloor` using `math/bits` 128-bit intermediate multiplication/division).

## Tick Execution Order

For each discrete tick `N -> N + 1`:
1. Clone and sort the committed state from tick `N`.
2. Apply pending, non-cancelled `ScheduledEvents` with `trigger_tick == N + 1` in `stable_key ASC` order.
3. Capture pre-production population (`prodPop`) for each faction.
4. Compute food, energy, and materials production using `prodPop`, effective rule rates, faction `production_modifiers` (basis points, default `10000` = 1.0x), and `tech_modifier_bp`.
5. Compute food and energy consumption using `prodPop`, effective rule rates, and faction `consumption_modifiers` (basis points, default `10000` = 1.0x).
6. Detect shortages (`available < consumption`), clamp post-consumption resources to `>= 0`.
7. Update population (`+floor(pop * pop_growth_bp / 10000)` when no shortage; `-floor(pop * pop_decline_bp / 10000)` on shortage, clamped `>= 0`).
8. Update stability (`+normal_stability_recovery` or `-shortage_stability_penalty`, clamped `[0, 1000]`) and apply any rule `tech_delta` (clamped `[0, 1000]`).
9. Advance `rng_state` once.
10. Evaluate eligible `ConditionalEvents` once against the post-stability state snapshot (non-recursive within the same tick), applying matched effects in `stable_key ASC` order and recording `OneTime` triggers.
11. Serialize canonical state and compute SHA-256 `state_hash`.

## Canonical State Serialization Format

`sim.CanonicalSerialize` produces deterministic JSON using fixed-field structs with sorted collections:
- `schema_version` (`1`)
- `tick`
- `seed`
- `rng_state`
- `config` (all 10 integer simulation parameters)
- `factions` (sorted by `stable_key ASC`)
- `relationships` (sorted by `source_faction_key ASC, target_faction_key ASC`)
- `rules` (sorted by `priority ASC, stable_key ASC`)
- `fired_one_time_events` (sorted `stable_key ASC`)
- `executed_scheduled_events` (sorted `stable_key ASC`)

Database UUIDs (`id`, `timeline_id`, `universe_id`), wall-clock timestamps (`created_at`, `updated_at`), and operational metadata (`job_id`) are **excluded** from canonical serialization so identical inputs always yield identical SHA-256 state hashes across timelines, imports, and replays.
