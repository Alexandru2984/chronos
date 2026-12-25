# Simulation Engine

## Model

Chronos uses a discrete tick-based simulation. Each tick produces a new committed state from:

- previous committed state
- base rules
- optional conditional rules
- timeline events

The engine is implemented in `backend/internal/simulation` and is independent of HTTP and database code.

## Determinism

The same initial state, rules, and ordered event sequence produce the same resulting state.

Determinism measures:

- no wall-clock time
- no unordered map iteration in state processing (factions/relationships sorted by stable IDs)
- explicit integer arithmetic
- canonical JSON serialization for hashing (sorted factions/relationships)
- SHA-256 hash over canonical state

The canonical hash excludes database IDs, wall-clock timestamps, and operational metadata; it hashes the simulation state (tick, factions, relationships).

## State

Each faction has:

- `id`, `name`
- `population` (int64, >= 0)
- `food`, `energy`, `materials` (int64, >= 0)
- `technology` (0..1000)
- `stability` (0..1000)
- per-faction production/consumption modifiers (basis points, default 10000 = 100%)

Relationships:

- `source_faction_id`, `target_faction_id`
- `score` (-100..100)

## Default rules

- food production: 2 units per population unit per tick
- food consumption: 1 unit per population unit per tick
- energy production: 1 unit per population unit per tick
- energy consumption: 1 unit per population unit per tick
- materials production: `floor(population / 10)` per tick
- population growth: 100 basis points per tick (1.00%)
- shortage population decline: 200 basis points per tick (2.00%)
- shortage stability penalty: 20 points per tick
- normal stability recovery: 5 points per tick
- technology modifier: 10000 bp (100%)

## Tick execution order

For each tick:

1. Load previous committed state.
2. Apply scheduled events in stable order (priority, then ID) when `event.tick == resulting_tick`.
3. Evaluate conditional rules (stable order) against post-event state to derive effective rules for the tick.
4. Calculate resource production using population at beginning of production phase.
5. Calculate resource consumption.
6. Detect shortages.
7. Apply population changes.
8. Update stability.
9. Evaluate conditional events once (stable order) against post-stability state.
10. Persist new state and event records (handled by worker/store).
11. Publish committed progress notification (handled by worker).

## Shortage and clamping

A shortage exists when available food or energy (current + production) cannot satisfy the corresponding consumption requirement.

When shortage exists:

- `population -= floor(population * decline_bp / 10000)`
- `stability -= shortage_stability_pen`

When no shortage exists:

- `population += floor(population * growth_bp / 10000)`
- `stability += normal_stability_recovery`

Resources never go below zero. Stability is clamped to 0..1000. Technology is clamped to 0..1000. Relationship scores are clamped to -100..100.

## Events

Supported event kinds:

- **Scheduled**: executes at a specified tick.
- **Conditional**: executes once when condition becomes true (evaluated after stability updates).

Supported effect operations: `add`, `sub`, `set`.

Supported effect fields: `food`, `energy`, `materials`, `population`, `technology`, `stability`, `relationship_score`.

Conditions support operators: `gt`, `gte`, `lt`, `lte`, `eq`, `neq`, and logical `and`/`or` with children.

Events are persisted with status and execution tick. Scheduled/one-time conditional events are marked executed and are not re-applied.

## Conditional rules

Conditional rules are declarative JSON objects with:

- `id`, `name`, `priority`, `enabled`
- `condition` (same condition model as events)
- `overrides` (partial rule fields to apply when condition is true)

Rules are evaluated in stable order (priority, then ID). Invalid rules are rejected by validation.

## Canonical serialization

Canonical state JSON:

```json
{
  "tick": 2,
  "factions": [/* sorted by id */],
  "relationships": [/* sorted by source_faction_id, target_faction_id */]
}
```

Hash: `sha256(hex(canonical_json_bytes))`.

## Reference scenario

Initial faction:

- population=100, food=100, energy=100, materials=100, technology=10, stability=500

Default rules, no events.

After tick 1:

- population=101, food=200, energy=100, materials=110, technology=10, stability=505

After tick 2:

- population=102, food=301, energy=100, materials=120, technology=10, stability=510

This scenario is covered by automated backend tests.
