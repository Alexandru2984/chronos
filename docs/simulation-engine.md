# Simulation engine

The engine lives in [`backend/internal/sim`](../backend/internal/sim). It is a
pure package: no I/O, no clock, no global random generator and no dependency on
map iteration or database order. The backend is the only place it runs.

## Numbers

- All quantities are signed 64-bit integers. No floating point is used.
- `MaxQuantity` is 10^15. It is below 2^53, so every value is exact in
  JavaScript too.
- Additions saturate to `0..MaxQuantity`. Multiply-then-divide uses a 128-bit
  intermediate, rounds down and saturates.
- Population, food, energy and materials are never negative. Technology and
  stability are kept in `0..1000`; relationship scores in `-100..100`.
- Ratios are expressed in basis points (bp): 10000 bp = 100 %.

## Parameters

Rates are whole units **per 1000 population per tick**.

| Parameter | Default | Range | Meaning |
| --- | --- | --- | --- |
| `foodProductionRate` | 2000 | 0..1,000,000 | 2 food per population unit |
| `foodConsumptionRate` | 1000 | 0..1,000,000 | 1 food per population unit |
| `energyProductionRate` | 1000 | 0..1,000,000 | |
| `energyConsumptionRate` | 1000 | 0..1,000,000 | |
| `materialsProductionRate` | 100 | 0..1,000,000 | floor(population / 10) |
| `materialsConsumptionRate` | 0 | 0..1,000,000 | |
| `populationGrowthBp` | 100 | 0..10000 | growth without shortage |
| `shortageDeclineBp` | 200 | 0..10000 | decline under shortage |
| `shortageStabilityPenalty` | 20 | 0..1000 | |
| `stabilityRecovery` | 5 | 0..1000 | |
| `technologyProductionBpPerLevel` | 0 | 0..1000 | production bonus per technology point |
| `productionVarianceBp` | 0 | 0..5000 | random production swing |
| `cooperationBonusBp` | 0 | 0..10000 | production bonus per cooperative relationship |
| `hostilityStabilityPenalty` | 0 | 0..1000 | stability lost per tick per hostile relationship |

Each faction also has production and consumption modifiers for food, energy and
materials (0..100000 bp, default 10000).

## Tick order

Tick `n` is computed from the committed state of tick `n-1`:

1. Load the previous committed state.
2. Apply scheduled events due at `n`, in ascending event id order.
3. Production.
4. Consumption.
5. Shortages.
6. Population.
7. Stability.
8. Evaluate conditional events once, then apply the ones that are due.
9. Persist state and events in one transaction.
10. Publish progress (only after the commit).

Steps 3-7 are computed for every faction from the same snapshot, so faction
order cannot change a result.

### Formulas

With `pop` the population at the start of production:

```
bonus      = 10000 + technology * technologyProductionBpPerLevel
                   + cooperativeRelationships * cooperationBonusBp
produced   = floor(floor(floor(pop * rate / 1000) * modifier / 10000) * bonus / 10000)
consumed   = floor(floor(pop * rate / 1000) * modifier / 10000)
available  = stored + produced
shortage   = food available < food consumed  OR  energy available < energy consumed
stored'    = clamp(available - consumed, 0, MaxQuantity)

if shortage: pop'       = pop - floor(pop * shortageDeclineBp / 10000)
             stability' = stability - shortageStabilityPenalty
else:        pop'       = pop + floor(pop * populationGrowthBp / 10000)
             stability' = stability + stabilityRecovery
stability' = clamp(stability' - hostileRelationships * hostilityStabilityPenalty, 0, 1000)
```

A materials deficit does not count as a shortage. Relationships are directed;
only those whose source is the faction count towards its bonus or penalty.

### Reference scenario

One faction: population 100, food 100, energy 100, materials 100,
technology 10, stability 500, default parameters.

| Tick | Population | Food | Energy | Materials | Technology | Stability |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | 101 | 200 | 100 | 110 | 10 | 505 |
| 2 | 102 | 301 | 100 | 120 | 10 | 510 |

It is asserted by an engine test and again end to end in a browser test.

## Relationships

A relationship has a score and a status. Event effects change the score and the
status follows it: `>= 25` cooperative, `<= -25` hostile, otherwise neutral.
An initial definition may state a status explicitly.

## Rules

A rule overrides parameters for one faction (`appliesTo`) or all, while its
condition holds. Rules are data; nothing is compiled or executed.

```json
{
  "id": "rationing",
  "name": "Rationing",
  "priority": 10,
  "condition": { "field": "food", "operator": "lt", "value": 500 },
  "actions": [{ "parameter": "foodConsumptionRate", "operation": "multiply", "value": 8000 }]
}
```

- Every tick, for each faction, matching rules are applied to the timeline's
  parameters in ascending `priority`, then `id`.
- Operations: `set`, `add`, `multiply` (value in bp). Results are clamped to the
  parameter's range.
- A comparison without `faction` refers to the faction being evaluated.

### Conditions

A condition is exactly one of `{"and": [...]}`, `{"or": [...]}` or a
comparison. Fields: `tick`, `population`, `food`, `energy`, `materials`,
`technology`, `stability`, `relationship` (needs `target`). Operators: `gt`,
`gte`, `lt`, `lte`, `eq`, `ne`. Limits: 5 levels, 50 nodes. Rule conditions are
evaluated on the state after scheduled events; event conditions on the state
after stability, and must name a faction for faction fields.

## Events

```json
{
  "id": "solar-storm",
  "name": "Solar storm",
  "trigger": { "type": "scheduled", "tick": 40 },
  "effects": [{ "type": "energy", "faction": "*", "delta": -500 }],
  "chanceBp": 10000
}
```

- Triggers: `scheduled` (a tick) or `conditional` (a condition).
- Effects: `population`, `food`, `energy`, `materials`, `technology`,
  `stability` on a faction or `*`, or `relationship` with `source`, `target`
  and `delta`. At most 20 effects.
- Conditional events are one-time by default (`trigger.once`). A one-time event
  that ran is recorded in the state (`fired`) and never runs again in that
  history. A repeatable event runs when its condition **becomes** true; while it
  stays true it is `latched` and does not run again.
- All conditions are evaluated before any conditional effect is applied, so
  events cannot trigger each other within a tick. There is no recursion.
- Each event on a timeline has an activation window (`activeFrom`,
  `retiredAfter`), so events added or cancelled midway replay exactly.
- The database key `(timeline, tick, event)` makes a duplicate execution
  impossible, and a tick commits state and executions atomically, so a restart
  or retry cannot run an event twice.

## Randomness

Randomness is only used when `chanceBp < 10000` or `productionVarianceBp > 0`.
Each draw is the first 8 bytes of `SHA-256("seed|tick|parts...")`, where the
parts identify the event, or the faction and resource. There is no shared
stream, so adding something in one branch never shifts other draws. The modulo
reduction has a negligible bias; this is simulation noise, not cryptography.

## Determinism, snapshots and replay

The same seed, initial state, parameters, rules and events always produce the
same states. Every committed tick stores the full canonical state and its hash.

Replay re-simulates a timeline from tick 0. A branch uses each ancestor's
configuration for the ticks before the next fork. The result is compared with
the stored hash of **every** tick and with the event log. Replay never writes.

### Canonical serialization (version 1)

Compact JSON, no insignificant whitespace, integers only, fields in exactly this
order:

```
{"v":1,"tick":N,
 "factions":[{"key","population","food","energy","materials","technology",
              "stability",
              "productionModifiers":{"food","energy","materials"},
              "consumptionModifiers":{"food","energy","materials"}}],
 "relationships":[{"source","target","score","status"}],
 "fired":[...],"latched":[...]}
```

`factions` is sorted by `key`, `relationships` by `source` then `target`, and
`fired` and `latched` lexically. Names, descriptions, database ids, timestamps
and operational metadata are excluded. Identifiers are limited to
`[a-z0-9_-]`, so no string escaping ambiguity arises.

The state hash is the lowercase hexadecimal SHA-256 of these bytes. For the
reference scenario at tick 0, with faction key `alpha`:

```
{"v":1,"tick":0,"factions":[{"key":"alpha","population":100,"food":100,"energy":100,"materials":100,"technology":10,"stability":500,"productionModifiers":{"food":10000,"energy":10000,"materials":10000},"consumptionModifiers":{"food":10000,"energy":10000,"materials":10000}}],"relationships":[],"fired":[],"latched":[]}
3bc241e021eb83d8b454dccee1a62cbb1a85ddce2b747dd036c0e95839ae35ae
```

## Definition limits

50 factions, 100 rules, 500 events, 20 actions per rule, 20 effects per event.
Identifiers match `^[a-z0-9][a-z0-9_-]{0,47}$`. Unknown JSON fields are
rejected.
