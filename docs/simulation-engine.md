# Deterministic Simulation Engine & Canonical Serialization

## Determinism Guarantees

The simulation engine (`backend/internal/engine`) is a pure, side-effect-free state machine:

1. **Zero Wall-Clock or Environment Dependency**: Tick transitions depend solely on `(previousCanonicalState, ruleSet, timelineEvents)`.
2. **Zero Floating-Point Arithmetic**: All core simulation quantities (`population`, `food`, `energy`, `materials`, `technology`, `stability`, relationship `score`, and rates in basis points) use signed 64-bit integers (`int64`).
3. **Overflow Prevention**: Intermediate multiplications and floor divisions (`floor((a * b) / denom)` and `floor((a * b * c) / 10^8)`) use `math/big.Int` Euclidean division (`(*big.Int).Div`) and saturate cleanly within `[0, math.MaxInt64]`, preventing silent `int64` wraparound even at extreme boundaries.
4. **Stable Canonical Ordering**: Before and after every tick, factions are sorted strictly by `id` ascending, diplomatic relationships by `(source_faction_id, target_faction_id)` ascending, conditional rules by `(priority ASC, id ASC)`, events by `id` ascending, and `executed_event_ids` lexicographically ascending. Map iteration order and SQL row order never influence simulation results.
5. **Explicit Seed-Driven PRNG**: When an event effect specifies `random_variance > 0`, `DeterministicJitter(seed, tick, "eventID:effectIdx", variance)` hashes the inputs with SHA-256 and mixes the 64-bit word through `SplitMix64` to produce a reproducible offset in `[-variance, +variance]`. Global `math/rand` is never used.

## Units & Default Simulation Rules

One basis point (`1 bps`) equals `0.01%` (`10,000 bps = 1.00 unit per population unit per tick`, or `100%`).

| Parameter | Default Value | Effective Meaning |
|---|---|---|
| `food_production_bps` | `20000` | `2` food units per population unit per tick |
| `food_consumption_bps` | `10000` | `1` food unit per population unit per tick |
| `energy_production_bps` | `10000` | `1` energy unit per population unit per tick |
| `energy_consumption_bps` | `10000` | `1` energy unit per population unit per tick |
| `materials_production_bps` | `1000` | `floor(population * 1000 / 10000) == floor(population / 10)` |
| `materials_consumption_bps` | `0` | `0` materials consumed per tick |
| `population_growth_bps` | `100` | `+1.00%` (`floor(pop * 100 / 10000)`) when no shortage |
| `shortage_population_decline_bps` | `200` | `-2.00%` (`floor(pop * 200 / 10000)`) on shortage |
| `shortage_stability_penalty` | `20` | `-20` stability points per shortage tick |
| `normal_stability_recovery` | `5` | `+5` stability points per non-shortage tick |
| `tech_production_modifier_bps` | `0` | `+0 bps` per technology point by default |
| `tech_consumption_reduction_bps` | `0` | `-0 bps` per technology point by default |

## Exact Per-Tick Execution Order

For transition `T - 1 -> T`:

1. **Normalize Previous State**: Clone the committed canonical state at `T - 1` and set `tick = T`.
2. **Scheduled Events**: Filter pending scheduled events with `target_tick == T` not yet in `executed_event_ids`, sort by `event.id ASC`, apply effects in order (clamping resources `>= 0`, `technology` and `stability` to `[0, 1000]`, relationship `score` to `[-100, 100]`), and record executions.
3. **Snapshot Production-Phase Population**: Record `basePop = faction.population` for every faction after scheduled events. All production and consumption formulas in steps 4–5 use `basePop`.
4. **Evaluate Declarative Conditional Rules & Calculate Production**: For each faction in `faction.id ASC` order, evaluate enabled conditional rules in `(priority ASC, rule.id ASC)` order against the pre-production world state to derive effective rates, then compute `food`, `energy`, and `materials` produced from `basePop`.
5. **Calculate Consumption & Detect Shortages**: Compute `food`, `energy`, and `materials` required from `basePop`. A shortage occurs if `(initialFood + producedFood) < foodRequired` OR `(initialEnergy + producedEnergy) < energyRequired`. Deduct consumption using `big.Int` totals and clamp remaining stockpiles to `[0, math.MaxInt64]`.
6. **Population Update**:
   - No shortage: `population += floor(population * population_growth_bps / 10000)`
   - Shortage: `population -= floor(population * shortage_population_decline_bps / 10000)`
   - Clamp `population >= 0`.
7. **Stability Update**:
   - No shortage: `stability = clamp(stability + normal_stability_recovery, 0, 1000)`
   - Shortage: `stability = clamp(stability - shortage_stability_penalty, 0, 1000)`
8. **Conditional Events (Single Non-Recursive Pass)**: Capture `postStabilityState`, evaluate all eligible conditional events (`T >= min_tick`, and not already in `executed_event_ids` when `one_time == true`) against `postStabilityState` in `event.id ASC` order, and apply triggered effects without re-evaluating additional conditional events during tick `T`.
9. **Transactional Persistence & Notification**: Serialize canonical JSON, compute SHA-256 `state_hash`, commit the snapshot + event execution rows + timeline/job tick counters in one PostgreSQL transaction, and emit an SSE progress event.

## Canonical State Serialization Format

Canonical state hashes are computed over the compact UTF-8 JSON serialization of `CanonicalWorldState` with fixed Go struct field ordering, zero map types, zero floating-point numbers, and zero operational metadata (database UUIDs and wall-clock timestamps are completely excluded):

```json
{
  "schema_version": 1,
  "tick": 1,
  "seed": 1,
  "factions": [
    {
      "id": "civ-alpha",
      "name": "Alpha",
      "population": 101,
      "food": 200,
      "energy": 100,
      "materials": 110,
      "technology": 10,
      "stability": 505,
      "shortage": false,
      "production_modifiers": {
        "food_bps": 0,
        "energy_bps": 0,
        "materials_bps": 0
      },
      "consumption_modifiers": {
        "food_bps": 0,
        "energy_bps": 0,
        "materials_bps": 0
      }
    }
  ],
  "relationships": [],
  "executed_event_ids": []
}
```

`state_hash` is the 64-character lowercase hexadecimal `SHA-256` digest of these exact UTF-8 bytes. During deterministic replay (`POST /api/v1/timelines/:id/replay`), Chronos re-executes `StepTick` from `fork_tick` to `current_tick` and verifies that every recomputed `state_hash` matches the stored snapshot hash byte-for-byte.
