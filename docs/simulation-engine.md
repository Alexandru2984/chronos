# Simulation Engine

## Canonical state

State is serialized as JSON:

```json
{"tick":0,"factions":[{"id":"...","name":"...","population":0,"food":0,"energy":0,"materials":0,"technology":0,"stability":0}],"relationships":[{"source":"...","target":"...","score":0,"status":"neutral"}]}
```

Factions and relationships are sorted by stable identifiers before serialization. Database IDs/timestamps are excluded. SHA-256 of this canonical JSON is the state hash.

## Tick execution

1. Load previous committed state.
2. Apply scheduled events in stable ID order.
3. Calculate resource production using population at beginning of production phase.
4. Calculate resource consumption.
5. Detect shortages (food or energy insufficient).
6. Apply population changes (growth or decline).
7. Update stability (penalty or recovery, clamped 0-1000).
8. Evaluate conditional events once.
9. Persist state and event records.
10. Publish progress notification.

## Determinism

No wall-clock time, unordered map iteration, DB retrieval order, global RNG, or goroutine scheduling affects results. Explicit deterministic ordering by stable IDs.
