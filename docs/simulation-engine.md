# Simulation engine

The engine is implemented in `backend/internal/sim` as a pure function:

```go
next, executions, err := sim.Step(state, config)
```

It depends only on its arguments: the previous committed `State` and immutable `Config` (seed, rules, events). It never reads wall-clock time, database order, global random generators or shared mutable state.

## Tick execution order

1. Load the previous committed state (caller's responsibility; engine receives it explicitly).
2. Apply scheduled events whose `trigger.tick == state.Tick + 1` and whose ID is not in `executed_event_ids`, sorted lexicographically by ID.
3. Compute production for every faction, using the population at the start of the production phase:
   - `food += floor(pop * food_production_per_population)` with modifiers
   - `energy += floor(pop * energy_production_per_population)` with modifiers
   - `materials += floor(floor(pop / 10) * materials_production_per_ten_population)` with modifiers
   - Production modifiers and `technology * technology_production_bonus_per_point_bps` are basis points (1/100th of a percent) clamped to `[-10000, 10000]`; the result is `base + floor(base * bps / 10000)`.
4. Compute consumption with the same production-phase population:
   - `food_consumption = floor(pop * food_consumption_per_population)` with consumption modifiers
   - `energy_consumption = floor(pop * energy_consumption_per_population)` with consumption modifiers
   - Available food/energy is the post-production amount. A shortage exists when available food `<` food consumption **or** available energy `<` energy consumption. Resources are clamped to `[0, MaxResource]` and never become negative.
5. Apply population change using the production-phase population:
   - No shortage: `population += floor(population * population_growth_basis_points / 10000)`
   - Shortage: `population -= floor(population * shortage_population_decline_basis_points / 10000)`
   - Clamp `population >= 0`.
6. Update stability:
   - Shortage: `stability -= shortage_stability_penalty`
   - Otherwise: `stability += normal_stability_recovery + technology * technology_stability_bonus_per_point_bps`
   - Clamp to `[0, 1000]`.
7. Evaluate conditional events once in stable ID order, then conditional rules once in `(priority ASC, id ASC)` order, against the resulting state of that tick. No recursive re-evaluation occurs within the same tick. One-time events/rules record a deterministic marker in `executed_event_ids` (`"rule:<id>"` for conditional rules).
8. Advance the explicit PRNG state once via SplitMix64 and return the validated state and execution records. Persistence and progress notification are performed by the job runner.

## Default rules

| Rule | Value |
| --- | --- |
| food_production_per_population | 2 |
| food_consumption_per_population | 1 |
| energy_production_per_population | 1 |
| energy_consumption_per_population | 1 |
| materials_production_per_ten_population | 1 |
| population_growth_basis_points | 100 (1%) |
| shortage_population_decline_basis_points | 200 (2%) |
| shortage_stability_penalty | 20 |
| normal_stability_recovery | 5 |
| technology production/stability bonus per point | 0 |

## Reference scenario

Single faction `population=100, food=100, energy=100, materials=100, technology=10, stability=500`, default rules, no events:

| Tick | Population | Food | Energy | Materials | Technology | Stability |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 101 | 200 | 100 | 110 | 10 | 505 |
| 2 | 102 | 301 | 100 | 120 | 10 | 510 |

## Deterministic predicates and effects

Predicates are strictly declarative trees: comparison leaves (`gt`, `gte`, `lt`, `lte`, `eq`, `ne`) and `AND`/`OR` groups (2–8 children, max depth 4). Valid fields are `tick`, unscoped or faction-scoped resource names (`food:sol`), and `relationship:<source>:<target>`. Unscoped faction fields evaluate to true if any faction satisfies the comparison. No executable code is accepted.

Effects modify `food`, `energy`, `materials`, `population`, `technology`, `stability` on a target faction, or a diplomatic `relationship` score between two factions. Results are clamped to valid ranges; relationship status is derived from the resulting score (`>0 cooperation`, `<0 hostility`, `0 neutral`). All arithmetic uses `math/big` intermediates and saturating 64-bit bounds (`MaxResource = 2^61`, `MaxTick = MaxInt64/4`), preventing overflow.

## Canonical state serialization and SHA-256 hash

Canonical state is compact JSON (no whitespace, Go struct field order) of the following exact field order:

```
{
  "schema_version": 1,
  "tick": <int64>,
  "rng_state": "<decimal uint64 as string>",
  "factions": [ ... sorted by id ... ],
  "relationships": [ ... sorted by (source_faction_id, target_faction_id) ... ],
  "executed_event_ids": [ ... sorted lexicographically ... ]
}
```

Faction fields in order: `id`, `name`, `description` (omitted if empty), `population`, `food`, `energy`, `materials`, `technology`, `stability`, `production_modifiers`, `consumption_modifiers`. Modifier fields in order: `food`, `energy`, `materials`. Relationship fields in order: `source_faction_id`, `target_faction_id`, `score`, `status`.

`rng_state` is serialized as a decimal string to avoid precision loss in JSON consumers using IEEE-754 doubles. Empty slices are serialized as `[]`.

Database identifiers (universe ID, timeline ID, job ID), timestamps, event definitions and operational metadata are **excluded**. The state hash is lowercase hex `SHA-256(canonical_json)`, computed by `sim.Hash(state)` and stored in `snapshots.state_hash`.

Replaying `sim.Replay(snapshot0.State, config, N)` reproduces the identical canonical hash of tick `N`, provided the same rules and events apply.
