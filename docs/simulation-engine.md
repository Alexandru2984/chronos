# Deterministic Simulation Engine & Canonical Serialization

The simulation engine (`backend/internal/engine`) is completely independent of HTTP handlers, Gin, and PostgreSQL. Given the same initial state, seed, `RuleConfig`, conditional rules, and event definitions, it always produces byte-for-byte identical canonical JSON and identical SHA-256 state hashes.

## Determinism Guarantees

- No reliance on wall-clock time (`time.Now()` is never called in `internal/engine`).
- No iteration over unordered Go maps when producing state transitions or outputs; factions are sorted by `key`, relationships by `(source_faction_key, target_faction_key)`, rules and conditional events by `(priority ASC, key ASC)`, scheduled events by `key ASC`, and executed event keys lexicographically.
- Explicit serializable 64-bit PRNG (`DeterministicRNG`, SplitMix64) carried inside `SimulationState.RNGState`.
- Core simulation values use signed 64-bit integers (`int64`). Multiplication/division uses 128-bit intermediate math (`math/bits.Mul64` / `bits.Div64`) and saturating clamping to `[0, 10^15]` (`MaxSimValue`) to prevent integer overflow.

## Value Ranges & Default Laws

- `population`, `food`, `energy`, `materials`: `[0, 10^15]`
- `technology`, `stability`: `[0, 1000]`
- `relationship.score`: `[-100, 100]` (derived statuses: `>=60` allied, `>=20` cooperative, `>-20` neutral, `>-60` tense, `<=-60` hostile)

Default `RuleConfig`:

| Parameter | Default | Meaning |
| --- | --- | --- |
| `food_production_per_pop` | `2` | Base food produced per population unit |
| `food_consumption_per_pop` | `1` | Base food consumed per population unit |
| `energy_production_per_pop` | `1` | Base energy produced per population unit |
| `energy_consumption_per_pop` | `1` | Base energy consumed per population unit |
| `materials_production_num` / `den` | `1` / `10` | `floor(population * num / den)` |
| `population_growth_bps` | `100` | `1.00%` growth when no shortage exists |
| `shortage_population_decline_bps` | `200` | `2.00%` decline when shortage exists |
| `shortage_stability_penalty` | `20` | Stability loss during shortage |
| `normal_stability_recovery` | `5` | Stability recovery without shortage |
| `tech_production_bonus_bps` | `0` | Optional production bps bonus per technology point |
| `tech_consumption_modifier_bps` | `0` | Optional consumption bps modifier per technology point |

## Tick Execution Pipeline

For each tick `t = prev.Tick + 1`:

1. **Normalize & Clone State**: Deep-copy previous committed state and advance deterministic PRNG with `t`.
2. **Apply Scheduled Events**: Execute enabled scheduled events where `scheduled_tick == t` and not already in `executed_event_keys`, ordered by `key ASC`. Clamp modified values and record execution.
3. **Evaluate Declarative Rules & Calculate Production**: Using each faction's population at the start of Step 3 (`startPop`), accumulate matching enabled declarative rules in `(priority ASC, key ASC)` order and add food, energy, and materials production.
4. **Calculate Resource Consumption**: Using `startPop`, compute food and energy consumption requirements.
5. **Detect Shortages & Consume**: A shortage occurs when `food < foodCons` or `energy < energyCons`. Subtract consumption and clamp resources to `>= 0`.
6. **Population Changes**:
   - No shortage: `population += floor(startPop * effGrowthBps / 10000)`
   - Shortage: `population -= floor(startPop * effDeclineBps / 10000)` (clamped `>= 0`)
7. **Stability & Rule Tech Updates**: Apply `normal_stability_recovery` or `shortage_stability_penalty` (clamped `[0, 1000]`) and any active rule `technology_delta` (clamped `[0, 1000]`).
8. **Conditional Events (Single Pass, Non-Recursive)**: Snapshot post-Step-7 state, evaluate all eligible conditional events in `(priority ASC, key ASC)` order against that frozen snapshot, apply matching effects, clamp ranges, and add one-time event keys to `executed_event_keys`.
9. **Canonical Serialization & SHA-256 Hashing**: Normalize slices and compute canonical JSON + SHA-256 digest.
10. **Transactional Persistence & SSE Publication**: Persist snapshot, event executions, timeline `current_tick`, and job progress in one transaction, then broadcast progress via the SSE broker.

## Canonical Serialization Format

Canonical state is serialized by `engine.CanonicalJSON(state)` as compact UTF-8 JSON with fixed Go struct field ordering and pre-sorted slices:

```json
{
  "schema_version": 1,
  "tick": 1,
  "seed": 42,
  "rng_state": 123456789,
  "factions": [
    {
      "key": "alpha",
      "name": "Alpha",
      "population": 101,
      "food": 200,
      "energy": 100,
      "materials": 110,
      "technology": 10,
      "stability": 505,
      "production_modifiers": {"food_bps": 0, "energy_bps": 0, "materials_bps": 0},
      "consumption_modifiers": {"food_bps": 0, "energy_bps": 0}
    }
  ],
  "relationships": [],
  "executed_event_keys": []
}
```

Excluded from canonical bytes and SHA-256 hashes:
- Database UUIDs (`id`, `universe_id`, `timeline_id`, `owner_id`, `job_id`)
- Wall-clock timestamps (`created_at`, `updated_at`)
- Operational metadata (session info, job status, share records)
