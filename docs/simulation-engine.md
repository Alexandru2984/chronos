# Simulation engine

The engine lives in `backend/internal/sim` and is pure Go. It has no HTTP,
database, wall-clock or goroutine-scheduling dependencies, which makes every
run reproducible.

## Tick execution order

For each tick the engine performs exactly these steps:

1. Clone the previous committed state.
2. Apply scheduled events due at this tick in stable event-identifier order.
3. Calculate production from the population at the start of the production phase.
4. Calculate consumption.
5. Detect shortages per faction (available food or energy below requirement).
6. Apply population growth or decline.
7. Update stability (and technology growth), clamped to legal ranges.
8. Evaluate conditional rules (priority descending, then id) and conditional
   events (id order) once against the post-stability state.

Resources are never negative. When a shortage exists for a faction, its
population declines by `floor(population * decline_bp / 10000)`; otherwise it
grows by `floor(population * growth_bp / 10000)`. Shortages subtract the
configured stability penalty, otherwise stability recovers. Both stability and
technology are clamped to `[0, 1000]`.

Conditional events are not re-evaluated recursively within the same tick.

## Default rules

| Rule | Default |
|------|--------:|
| Food production per population | 2 |
| Food consumption per population | 1 |
| Energy production per population | 1 |
| Energy consumption per population | 1 |
| Materials production divisor | 10 (`floor(population / 10)`) |
| Population growth | 100 bp (1%) |
| Population decline | 200 bp (2%) |
| Shortage stability penalty | 20 |
| Stability recovery | 5 |
| Technology growth | 0 bp |

One basis point equals 0.01%. Faction-level production/consumption modifiers
are also basis-point multipliers (10000 = 1.0).

## Reference scenario

Initial faction: population 100, food 100, energy 100, materials 100,
technology 10, stability 500, no events.

| tick | population | food | energy | materials | technology | stability |
|------|-----------:|-----:|-------:|----------:|-----------:|----------:|
| 1    | 101        | 200  | 100    | 110       | 10         | 505       |
| 2    | 102        | 301  | 100    | 120       | 10         | 510       |

Both rows are asserted byte-for-byte in `internal/sim/engine_test.go` and again
through the HTTP API in `internal/api/api_test.go`.

## Determinism guarantees

- Entity and relationship slices are sorted by stable identifier.
- Event evaluation uses sorted identifiers; conditional rules use explicit
  priority first.
- No map iteration affects results; Go's deterministic JSON encoding handles
  modifier maps.
- Randomness, where an extension needs it, comes from `SplitMix64` seeded by
  the timeline seed. The default rule set consumes no random values.
- Arithmetic saturates at safe bounds instead of wrapping: population and
  resources cap at `2^62`, technology/stability at 1000, relationship scores at
  ±100.

## Canonical state serialization

Snapshots are hashed with SHA-256 over a versioned JSON document
(`sim.CanonicalFormat = "chronos-state"`):

```json
{
  "format": "chronos-state",
  "version": 1,
  "tick": 12,
  "seed": 42,
  "config": { "...": "full simulation configuration" },
  "factions": [
    {"id": "alpha", "state": {"population": 1, "food": 2, "energy": 3, "materials": 4, "technology": 5, "stability": 6}}
  ],
  "relationships": [
    {"source_id": "alpha", "target_id": "beta", "score": -20}
  ],
  "executions": ["event_id:tick"]
}
```

Serialization rules:

- UTF-8 JSON, no insignificant whitespace.
- Struct field order fixed by Go type definitions.
- Slices sorted by identifier.
- Execution entries formatted as `event_id:tick` and sorted.
- Database identifiers, timestamps and operational metadata are excluded.

A replay from the same committed start state, configuration and event set must
reproduce the same canonical bytes and therefore the same hash. `GET
/timelines/:id/snapshots/:tick` recomputes and verifies the hash before
returning it.

## Events

Events are stored per timeline. Scheduled events fire at exactly one tick;
conditional events evaluate their predicate after stability updates. A
one-time conditional event fires only once, while repeatable ones may fire on
every matching tick. Each execution is recorded as `(timeline_id, event_id,
tick)` with a unique constraint, so retries, replays and restarts can never
apply an effect twice.

## Forking and isolation

A fork copies the parent's committed state at the requested tick plus all event
definitions and execution history up to that tick. The child derives a new
deterministic seed and stores its own configuration snapshot. Parent, sibling
and historical snapshots are never written by child advancement.

## Jobs

Jobs are persisted and processed by a bounded worker pool. Progress is published
after each committed tick. Cancellation sets a flag checked between ticks;
pending jobs are cancelled immediately. On restart, pending and running jobs
are marked failed with an interruption reason, leaving committed ticks intact.
