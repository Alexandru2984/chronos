# Simulation engine

The engine is a pure Go package (`backend/internal/sim`) — no HTTP, database,
wall-clock, map-iteration or goroutine dependence. All core values are signed
64-bit integers. The same initial state, rules and ordered event sequence
always produce the same resulting state.

## Tick order (per tick)

1. Clone the previous committed state; advance tick by 1.
2. Apply **scheduled events** for this tick in `(priority, id)` order.
3. Evaluate **conditional rules**: those whose predicate holds on the
   post-scheduled-event state apply their rate deltas in `(priority, id)`
   order, producing effective rates for this tick (clamped ≥ 0).
4. Production & consumption, using each faction's population at the start of
   the production phase:
   - `foodProd = floor(pop × foodProductionPerPop × productionModifierBps / 10000)` (likewise consumption with the consumption modifier; same pattern for energy)
   - `materialsProd = floor(floor(pop / materialsDivisor) × productionModifierBps / 10000)`
   - Resource gains use saturating big-integer multiplication; additions
     saturate at `MaxInt64` instead of overflowing.
5. Shortage detection: food (resp. energy) availability after production is
   below consumption. Resources are clamped at 0, never negative.
6. Population: shortage → `pop −= floor(pop × declineBps / 10000)`;
   otherwise `pop += floor(pop × growthBps / 10000)`. Clamped ≥ 0.
7. Stability −= shortage penalty, or += recovery; clamped to `[0, 1000]`.
   Technology += `technologyGrowth` (default 0); clamped to `[0, 1000]`.
8. **Conditional events** are evaluated once, in `(priority, id)` order,
   against the resulting state. Each fires at most once per timeline ever
   (tracked via persisted execution records). Effects apply immediately to
   later predicates in the same tick, but firing never recurses.
9. The worker persists the new state transactionally, then publishes an SSE
   progress event.

Default rules: food production 2/pop, food & energy consumption 1/pop,
energy production 1/pop, materials divisor 10, growth 100 bps, decline
200 bps, shortage stability penalty 20, stability recovery 5.

### Reference scenario (must hold exactly)

Faction `pop=100, food=100, energy=100, materials=100, tech=10, stability=500`,
default rules, no events:

- Tick 1 → `pop 101, food 200, energy 100, materials 110, tech 10, stability 505`
- Tick 2 → `pop 102, food 301, energy 100, materials 120, tech 10, stability 510`

This is covered by `TestReferenceScenario` and by the API integration tests.

## Predicates, rules and events

- Predicate fields: `population, food, energy, materials, technology,
  stability, tick, relationship` (relationship needs source + target faction).
  Operators: `gt, gte, lt, lte, eq, neq`. Logic: flat `AND`/`OR` over ≤ 64
  conditions. Rules/events reference factions that must exist.
- Conditional rule effects adjust effective rates (`*_per_pop`, `growth_bps`,
  `decline_bps`, stability penalty/recovery, `technology_growth`) by a delta.
- Event effects mutate `food, energy, materials, population` (≥ 0),
  `technology, stability` (clamped 0–1000) or a relationship `score`
  (clamped −100…100; status derived: ≥ 25 cooperative, ≤ −25 hostile, else
  neutral). No arbitrary code is ever executed — only the validated
  declarative representation above.

## Canonical state & hashes

Stored snapshots are JSON objects
`{tick, factions:[{id,population,food,energy,materials,technology,stability,production_modifier_bps,consumption_modifier_bps}], relationships:[{source_faction_id,target_faction_id,score,status}]}`.

The SHA-256 **state hash** is computed over a canonical serialization that
excludes database identifiers and all operational metadata:

```json
{"tick":1,"factions":[{"population":101,"food":200,"energy":100,"materials":110,"technology":10,"stability":505,"production_modifier_bps":10000,"consumption_modifier_bps":10000}],"relationships":[{"source_index":0,"target_index":1,"score":40,"status":"cooperative"}]}
```

Factions are sorted by stable faction id and relationships by
`(source, target)`, but relationships reference factions by their sorted
*index* — timeline ids, universe ids, faction UUIDs and timestamps never
enter the hash. Note the hash therefore depends on the *relative order* of
faction ids; after import (which remaps ids) hashes are recomputed for the
new copy and remain internally consistent for replay/comparison within it.

## Determinism guarantees

- Factions/events/rules are always processed in explicit sorted order.
- No randomness is used by the current rule set (the universe `seed` is
  stored and exported for future use; identical inputs are deterministic
  regardless).
- Replay (`POST /timelines/:id/replay`) recomputes from the timeline's
  earliest snapshot using its current rules/event definitions and compares
  hashes. Caveat: if rules/events were edited after execution, replay uses
  the *current* definitions (see `docs/limitations.md`).
