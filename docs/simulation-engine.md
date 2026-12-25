# Simulation Engine

## Model

Chronos uses a discrete tick-based simulation. The authoritative state is a `State`:

```json
{
  "tick": 0,
  "factions": [
    {
      "key": "alpha",
      "name": "Alpha",
      "population": 100,
      "food": 100,
      "energy": 100,
      "materials": 100,
      "technology": 10,
      "stability": 500
    }
  ],
  "relationships": [
    {"source":"a","target":"b","score":0,"status":"neutral"}
  ]
}
```

Core values use signed 64-bit integers in the engine. Validation rejects negative resources, out-of-range technology/stability (0..1000), invalid relationships, duplicate faction keys, and negative ticks.

## Default rules

- food production: `2 * population` per tick
- food consumption: `1 * population` per tick
- energy production: `1 * population` per tick
- energy consumption: `1 * population` per tick
- materials production: `floor(population / 10)`
- population growth: `100` basis points per tick (1.00%) when no shortage
- shortage population decline: `200` basis points per tick (2.00%) when shortage
- shortage stability penalty: `20` points
- normal stability recovery: `5` points

## Tick execution order

For each tick (advancing from `T` to `T+1`):

1. Load previous committed state at `T` (canonicalized).
2. Apply scheduled events whose `triggerTick == T+1` in stable key/id order.
3. Calculate resource production using beginning-of-tick population.
4. Calculate resource consumption using beginning-of-tick population.
5. Detect shortages (food or energy insufficient).
6. Apply population change (growth or decline).
7. Update stability (recovery or penalty), clamp 0..1000.
8. Evaluate conditional events once (stable order); apply effects to resulting state.
9. Persist new state/snapshot and event execution records; publish progress via job status/SSE.
10. Resulting state tick is `T+1`.

Resources never become negative. Population never becomes negative.

## Determinism

Determinism is ensured by:

- pure engine function (`ApplyTick`) with no I/O
- canonical sorting by faction key and relationship (source,target)
- stable event ordering by key then id
- no wall-clock dependence
- explicit integer arithmetic with overflow checks
- canonical JSON serialization for hashing (Go `encoding/json` over canonicalized struct)

## Canonical hash

The state hash is SHA-256 over the canonical JSON bytes of the `State` struct (including `tick`, sorted `factions`, sorted `relationships`). Database IDs, timestamps, and job metadata are excluded.

## Events

- **Scheduled**: executes at a specific tick (`triggerTick`).
- **Conditional**: evaluated once after stability updates; executes when condition is true.

Supported effect operations include deltas for food/energy/materials/population/technology/stability and relationship score/status changes. Events are marked executed and recorded in `event_executions` (unique per event+tick) to prevent double execution.

## Reference scenario

Initial: population=100, food=100, energy=100, materials=100, technology=10, stability=500, defaults, no events.

- After tick 1: population=101, food=200, energy=100, materials=110, technology=10, stability=505
- After tick 2: population=102, food=301, energy=100, materials=120, technology=10, stability=510

Covered by `backend/internal/simulation/engine_test.go`.
