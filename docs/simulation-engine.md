# Simulation Engine

The engine is implemented in `backend/internal/engine` as pure Go functions. It has no dependency
on wall-clock time, HTTP, SQL, global random generators, or goroutine scheduling.

## State and numeric bounds

Core values are signed 64-bit integers (`int64`):

| Field | Valid range |
|---|---|
| population | 0 .. 1,000,000,000,000 (1e12) |
| food, energy, materials | 0 .. 1,000,000,000,000,000 (1e15) |
| technology | 0 .. 1000 |
| stability | 0 .. 1000 |
| relationship score | -100 .. 100 |
| production/consumption modifiers | -100 .. 1000 percent per resource |

During a tick, multiplication and addition use guarded helpers. A result exceeding a field's
maximum aborts the tick with a numerical overflow error; no value wraps silently. Event effects and
stability/technology clamps saturate at their documented bounds.

Factions are identified by stable IDs matching `^[a-z0-9][a-z0-9_-]{0,63}$`. Relationships are
directed `(source, target)` pairs; the status is derived from the sign of the score:
positive → `cooperation`, negative → `hostility`, zero → `neutral`.

## Default rules

| Rule | Default | Meaning |
|---|---|---|
| `food_production_per_pop` | 2 | food produced per population per tick |
| `food_consumption_per_pop` | 1 | food required per population per tick |
| `energy_production_per_pop` | 1 | energy produced per population per tick |
| `energy_consumption_per_pop` | 1 | energy required per population per tick |
| `materials_per_ten_pop` | 1 | `floor(population / 10) * rate` materials per tick |
| `growth_basis_points` | 100 | population growth when no shortage (1%) |
| `decline_basis_points` | 200 | population decline during shortage (2%) |
| `shortage_stability_penalty` | 20 | stability loss per shortage tick |
| `normal_stability_recovery` | 5 | stability recovery per normal tick |
| `tech_growth_basis_points` | 0 | `floor(technology * rate / 10000)` growth per tick |

One basis point is 0.01% (100 bp = 1%).

## Tick execution order

`AdvanceTick(prev State, cfg Config, tracker *Tracker)` executes exactly:

1. **Load previous committed state.** The caller loads the snapshot; the engine clones it and sets
   `tick = prev.tick + 1`.
2. **Apply scheduled events due at this tick** in stable event ID order. Each event fires at most
   once if one-time, or at most once per tick if repeating. Chance (if below 100%) draws from the
   explicit PRNG. Effects apply to the state before production.
3. **Evaluate conditional rules** (enabled, ordered by priority ascending then stable ID) against
   the state after scheduled events, aggregating their per-tick effects. No code is executed.
4. **Calculate resource production** using the population at the beginning of the production phase
   (after scheduled event effects). Production:
   - base = `population * production_rate + rule_bonus` (clamped ≥ 0), then faction production
     modifier percent applied with floor division;
   - materials base = `floor(population / 10) * materials_rate + rule_bonus`;
   - production is added to resources.
5. **Calculate resource consumption** using the same beginning population:
   - need = `population * consumption_rate + rule_consumption_delta` (clamped ≥ 0), then faction
     consumption modifier percent applied with floor division.
6. **Detect shortages**: a shortage exists if available food `<` food need OR available energy `<`
   energy need.
7. **Consume resources**: deduct food and energy needs; resources clamp at zero and never become
   negative.
8. **Apply population changes**: no shortage → `pop += floor(pop * growth_bp / 10000)` (clamped
   0..max, overflow checked); shortage → `pop -= floor(pop * decline_bp / 10000)` (clamped ≥ 0).
   Effective basis points include conditional rule deltas and are clamped 0..10000.
9. **Update stability and technology**: shortage applies shortfall penalty, otherwise recovery,
   plus conditional rule deltas, clamped 0..1000. Technology grows by
   `floor(tech * tech_growth_basis_points / 10000)` plus deltas, clamped 0..1000.
10. **Evaluate conditional events once** after stability updates. Predicates are evaluated against
    the post-stability state snapshot (so effects of one conditional event in this tick do not
    trigger another conditional event in the same tick; no recursive evaluation). Matching events
    are processed in stable ID order and their effects apply sequentially to the resulting state.
    One-time conditional events fire at most once; probability uses the explicit PRNG state.
11. **Return the normalized new state and execution records.** The caller persists them
    transactionally and publishes progress.

### Reference scenario

Initial single faction: population 100, food 100, energy 100, materials 100, technology 10,
stability 500; default rules, no events.

- Tick 1: population 101, food 200, energy 100, materials 110, technology 10, stability 505.
- Tick 2: population 102, food 301, energy 100, materials 120, technology 10, stability 510.

This is asserted exactly in `backend/internal/engine/engine_test.go` and in the API integration
tests.

### Shortage example

With food production 0 and food consumption 2 per population, a faction with population 200, food
0, energy 1000, stability 100 has food need 400 versus available 0: shortage. Food stays 0,
population drops by `floor(200 * 200 / 10000) = 4` to 196, stability drops by 20 to 80, and energy
is consumed normally.

## Declarative rules

Conditional rules have a stable ID, name, priority, enabled flag, condition tree, and effects.
Conditions support:

- comparisons: `gt`, `gte`, `lt`, `lte`, `eq`, `neq`;
- logical groups: `and`, `or` (nesting depth ≤ 4, up to 32 children per group);
- metrics:
  - faction: `population`, `food`, `energy`, `materials`, `technology`, `stability`;
  - aggregate: `total_population`, `total_food`, `total_energy`, `total_materials`,
    `avg_stability`, `min_stability`, `max_stability`;
  - relationship: `relationship_score` (requires source and target);
- faction selection: specific stable ID, or `*` with quantifier `any` (default) or `all`.

Conditional rule effects are additive per tick: production bonuses, consumption deltas,
technology/stability deltas, growth/decline basis-point deltas. All fields and operators are
validated; unknown metrics, operators, malformed condition types, out-of-range values, duplicate
IDs and excessive nesting are rejected with structured validation errors.

Rules can only be changed for a timeline before it advances beyond its base tick (`current_tick ==
base_tick`), which keeps deterministic replay exact. The universe's initial rule set can only be
changed before any simulation/fork exists.

## Event engine

Events have a stable ID, name, description, target faction (specific stable ID, `*`, or empty for
all factions), trigger, chance in basis points, effects, enabled flag, and `created_at_tick`.
Events added during simulation become effective for ticks strictly greater than their
`created_at_tick`.

### Triggers

- **Scheduled:** executes at `scheduled_tick` (must be > timeline current tick when created).
  `repeat_every = 0` means one-time; a positive value repeats every N ticks starting at
  `scheduled_tick`.
- **Conditional:** executes whenever its predicate is true after stability updates. Conditional
  events are one-time by default (`one_time: true`). Repeatable conditional events
  (`one_time: false`) may fire once per tick while the predicate holds.

### Effects

Food, energy, materials, population, technology, stability deltas, and directed relationship score
deltas. Resource and population changes clamp at 0..max; technology and stability clamp at 0..1000;
relationship scores clamp at -100..100 and status is recomputed. Relationship deltas within an
event are applied in sorted `(source, target)` order.

### Execution idempotency and history

Executions are recorded in `event_executions` with a unique constraint on
`(timeline_id, event_stable_id, tick)`. The engine tracks one-time and per-tick execution in a
`Tracker` initialized from persisted execution records before a job or replay starts. A one-time
event cannot execute twice after retry, restart, or replay. Changing the `enabled` flag or deleting
an event is rejected once the event has execution records, preserving history and replay fidelity.

### Deterministic randomness

Each state carries `rng_state`, an unsigned 64-bit splitmix64 state serialized as a decimal string.
It is derived from the universe seed at root tick 0 and inherited by forks at their fork tick. A
PRNG draw occurs only when an eligible event has `chance_basis_points` below 10000; `0` and
`10000` are treated as always. There is no global random generator.

## Canonical state serialization and hashing

`engine.CanonicalBytes` serializes state as compact UTF-8 JSON with no insignificant whitespace and
fixed key order:

```json
{
  "schema_version": 1,
  "tick": 2,
  "rng_state": "18201609923829866926",
  "factions": [
    {
      "id": "alpha",
      "name": "Alpha",
      "description": "",
      "population": 102,
      "food": 301,
      "energy": 100,
      "materials": 120,
      "technology": 10,
      "stability": 510,
      "production_modifiers": { "food": 0, "energy": 0, "materials": 0 },
      "consumption_modifiers": { "food": 0, "energy": 0, "materials": 0 }
    }
  ],
  "relationships": []
}
```

(The example is pretty-printed here for readability; the actual canonical bytes are compact, with
factions sorted by `id` and relationships sorted by `(source, target)`.)

- `rng_state` is a decimal string to avoid JSON precision loss.
- Faction and relationship slices are normalized/sorted before serialization.
- No database UUIDs, `created_at` timestamps, job IDs, user data, or other operational metadata are
  included.
- `state_hash` is the lowercase hexadecimal SHA-256 digest of these canonical bytes.

The same initial state, seed, rules, and ordered event history always yield the same canonical
bytes and hash. The replay endpoint recomputes ticks from the timeline's base snapshot using the
timeline config and event definitions, and compares each replayed hash with the stored snapshot
hash.

## Comparison semantics

`POST /api/v1/compare` accepts 2–8 timeline IDs owned by the user (or within a shared universe for
the shared endpoint).

- Default `compare_tick` is the minimum `current_tick` across selected timelines; an explicit
  `tick` must be between 0 and that minimum. Historical comparisons are capped at 5000 ticks.
- Aggregate metrics are sums across factions for population, food, energy, materials, technology
  and stability. Executed events are counted cumulatively up to the tick. Current tick is included
  in current-state diffs.
- Absolute difference = `other - baseline`.
- Percentage difference = `(other - baseline) / |baseline| * 100`. When `baseline == 0`, the
  percentage is `null` (rendered as `—`), never `NaN` or `Infinity`.
- Historical series cover ticks `0..compare_tick` with per-timeline metrics.
- The divergence tick is the first tick in `0..compare_tick` where canonical state hashes differ
  between the baseline and the other timeline (or `null` if identical).
- Event differences list `(event_id, tick)` executions present only in baseline or only in other.
- Entity differences provide side-by-side values, absolute deltas and percentage deltas per faction
  stable ID.
