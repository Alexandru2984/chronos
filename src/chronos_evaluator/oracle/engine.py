"""Tick engine implementing section 8.2 of the Chronos specification.

The engine favours an explicit transcription of the specification over speed. Python integers
cannot overflow, so the signed 64-bit range is enforced on every stored value instead.
"""

from __future__ import annotations

import hashlib
import json
import operator
from collections.abc import Callable, Mapping
from dataclasses import dataclass, field

from chronos_evaluator.oracle.model import (
    BASIS_POINTS,
    INT64_MAX,
    RESOURCES,
    STATE_FIELDS,
    AllOf,
    Comparison,
    ConditionalTrigger,
    Definition,
    Event,
    Faction,
    FactionEffect,
    Interpretation,
    Predicate,
    Rates,
    ScheduledTrigger,
)

_OPERATORS: dict[str, Callable[[int, int], bool]] = {
    "gt": operator.gt,
    "gte": operator.ge,
    "lt": operator.lt,
    "lte": operator.le,
    "eq": operator.eq,
    "neq": operator.ne,
}

FactionValues = Mapping[str, int]


class SimulationRangeError(ArithmeticError):
    """A value would leave the signed 64-bit range."""


@dataclass(frozen=True)
class Execution:
    event_id: str
    tick: int


@dataclass(frozen=True)
class State:
    """Committed state after `tick`.

    `fired` and `active` carry one-time and transition bookkeeping between ticks. They are
    derived from the inputs, so replay reproduces them, but they are not part of the hash.
    """

    tick: int
    factions: Mapping[str, FactionValues]
    relationships: Mapping[tuple[str, str], int]
    fired: frozenset[str] = frozenset()
    active: frozenset[str] = frozenset()


def initial_state(definition: Definition) -> State:
    return State(
        tick=0,
        factions={
            faction.key: {name: getattr(faction, name) for name in STATE_FIELDS}
            for faction in sorted(definition.factions, key=lambda item: item.key)
        },
        relationships={
            (item.source, item.target): item.score
            for item in sorted(definition.relationships, key=lambda r: (r.source, r.target))
        },
    )


def _clamp(value: int, low: int, high: int) -> int:
    return max(low, min(high, value))


def _bounded(name: str, value: int) -> int:
    """Clamp to the documented range of a field; quantities never become negative."""
    if name in ("technology", "stability"):
        return _clamp(value, 0, 1000)
    if value > INT64_MAX:
        raise SimulationRangeError(f"{name} exceeds the signed 64-bit range")
    return max(0, value)


def evaluate(predicate: Predicate, factions: Mapping[str, FactionValues]) -> bool:
    if isinstance(predicate, Comparison):
        actual = factions[predicate.faction][predicate.field]
        return _OPERATORS[predicate.operator](actual, predicate.value)
    if isinstance(predicate, AllOf):
        return all(evaluate(child, factions) for child in predicate.all)
    return any(evaluate(child, factions) for child in predicate.any)


def _identifier_key(order: str) -> Callable[[Event], tuple[int, int | str]]:
    def key(event: Event) -> tuple[int, int | str]:
        if order == "numeric" and event.id.isdecimal():
            return (0, int(event.id))
        return (1, event.id)

    return key


@dataclass
class _Working:
    """Mutable copy of a state while one tick is being computed."""

    factions: dict[str, dict[str, int]]
    relationships: dict[tuple[str, str], int]
    executions: list[Execution] = field(default_factory=list)

    def apply(self, event: Event, tick: int) -> None:
        for effect in event.effects:
            if isinstance(effect, FactionEffect):
                values = self.factions[effect.faction]
                values[effect.field] = _bounded(effect.field, values[effect.field] + effect.delta)
            else:
                pair = (effect.source, effect.target)
                self.relationships[pair] = _clamp(
                    self.relationships[pair] + effect.delta, -100, 100
                )
        self.executions.append(Execution(event.id, tick))


def _effective_rates(
    definition: Definition, factions: Mapping[str, FactionValues], precedence: str
) -> Rates:
    """Apply matching conditional rules so that the winning priority is applied last."""
    sign = 1 if precedence == "highest_number" else -1
    rates = definition.rates
    for rule in sorted(definition.conditional_rules, key=lambda r: (sign * r.priority, r.id)):
        if evaluate(rule.when, factions):
            rates = rates.model_copy(update=rule.rates)
    return rates


def _simulate_faction(
    faction: Faction, values: dict[str, int], rates: Rates, interpretation: Interpretation
) -> None:
    population = values["population"]
    technology_factor = BASIS_POINTS + values["technology"] * rates.technology_production_bp

    def scaled(amount: int, *factors: int) -> int:
        for factor in factors:
            amount = amount * factor // BASIS_POINTS
        return amount

    production = {
        "food": population * rates.food_production,
        "energy": population * rates.energy_production,
        "materials": population // rates.materials_divisor,
    }
    consumption = {
        "food": population * rates.food_consumption,
        "energy": population * rates.energy_consumption,
        "materials": 0,
    }

    shortage = False
    for name in RESOURCES:
        produced = scaled(production[name], technology_factor, faction.production_modifier_bp)
        required = scaled(consumption[name], faction.consumption_modifier_bp)
        available = values[name] + produced
        if available < required:
            shortage = True
            values[name] = 0 if interpretation.shortage_remainder == "consumed" else available
        else:
            values[name] = _bounded(name, available - required)

    if shortage:
        population -= population * rates.decline_bp // BASIS_POINTS
        stability = values["stability"] - rates.stability_penalty
    else:
        population += population * rates.growth_bp // BASIS_POINTS
        stability = values["stability"] + rates.stability_recovery
    values["population"] = _bounded("population", population)
    values["stability"] = _bounded("stability", stability)


def step(
    definition: Definition, previous: State, interpretation: Interpretation | None = None
) -> tuple[State, list[Execution]]:
    """Compute the state of `previous.tick + 1` following the order of section 8.2."""
    interpretation = interpretation or Interpretation()
    tick = previous.tick + 1
    events = sorted(definition.events, key=_identifier_key(interpretation.identifier_order))
    working = _Working(
        factions={key: dict(values) for key, values in previous.factions.items()},
        relationships=dict(previous.relationships),
    )

    # Step 2: scheduled events in stable identifier order.
    due = tick if interpretation.scheduled_tick == "produced_tick" else tick - 1
    for event in events:
        if isinstance(event.trigger, ScheduledTrigger) and event.trigger.tick == due:
            working.apply(event, tick)

    # Steps 3 to 7: production, consumption, shortages, population, stability.
    rates = _effective_rates(definition, working.factions, interpretation.rule_precedence)
    for faction in sorted(definition.factions, key=lambda item: item.key):
        _simulate_faction(faction, working.factions[faction.key], rates, interpretation)

    # Step 8: conditional events, evaluated once and never recursively.
    observed = {key: dict(values) for key, values in working.factions.items()}
    fired, active = set(previous.fired), set()
    for event in events:
        if not isinstance(event.trigger, ConditionalTrigger):
            continue
        view = working.factions if interpretation.predicate_state == "sequential" else observed
        if not evaluate(event.trigger.when, view):
            continue
        active.add(event.id)
        if event.trigger.once and event.id in fired:
            continue
        transition_only = interpretation.repeat_trigger == "on_transition"
        if not event.trigger.once and transition_only and event.id in previous.active:
            continue
        fired.add(event.id)
        working.apply(event, tick)

    state = State(
        tick=tick,
        factions=working.factions,
        relationships=working.relationships,
        fired=frozenset(fired),
        active=frozenset(active),
    )
    return state, working.executions


def canonical_json(state: State) -> str:
    """Canonical serialization: sorted keys, sorted entities, no whitespace, ASCII only."""
    document = {
        "format": "chronos-oracle-state/1",
        "tick": state.tick,
        "factions": [
            {"key": key, **{name: values[name] for name in STATE_FIELDS}}
            for key, values in sorted(state.factions.items())
        ],
        "relationships": [
            {"source": source, "target": target, "score": score}
            for (source, target), score in sorted(state.relationships.items())
        ],
    }
    return json.dumps(document, sort_keys=True, separators=(",", ":"), ensure_ascii=True)


def state_hash(state: State) -> str:
    return hashlib.sha256(canonical_json(state).encode("ascii")).hexdigest()


class OracleTimeline:
    """Append-only history of one timeline with historical forks."""

    def __init__(
        self,
        definition: Definition,
        interpretation: Interpretation | None = None,
        *,
        parent: OracleTimeline | None = None,
        fork_tick: int = 0,
    ) -> None:
        self.definition = definition
        self.interpretation = interpretation or Interpretation()
        self.parent = parent
        self.fork_tick = fork_tick
        if parent is None:
            self._states = [initial_state(definition)]
            self._executions: list[Execution] = []
        else:
            self._states = list(parent._states[: fork_tick + 1])
            self._executions = [item for item in parent._executions if item.tick <= fork_tick]

    @property
    def tick(self) -> int:
        return len(self._states) - 1

    @property
    def executions(self) -> tuple[Execution, ...]:
        return tuple(self._executions)

    def snapshot(self, tick: int) -> State:
        if not 0 <= tick <= self.tick:
            raise IndexError(f"tick {tick} is not committed")
        return self._states[tick]

    def advance(self, ticks: int) -> State:
        if ticks < 1:
            raise ValueError("ticks must be positive")
        for _ in range(ticks):
            state, executions = step(self.definition, self._states[-1], self.interpretation)
            self._states.append(state)
            self._executions.extend(executions)
        return self._states[-1]

    def fork(self, tick: int, definition: Definition | None = None) -> OracleTimeline:
        """Branch at a committed tick, optionally with changed rules or events."""
        if not 0 <= tick <= self.tick:
            raise ValueError(f"invalid fork tick {tick}")
        return OracleTimeline(
            definition or self.definition, self.interpretation, parent=self, fork_tick=tick
        )

    def replay(self) -> OracleTimeline:
        """Recompute the history from its origin and verify every state after the fork."""
        origin = self.parent.replay() if self.parent else None
        fresh = OracleTimeline(
            self.definition, self.interpretation, parent=origin, fork_tick=self.fork_tick
        )
        if self.tick > fresh.tick:
            fresh.advance(self.tick - fresh.tick)
        if fresh._states != self._states or fresh._executions != self._executions:
            raise AssertionError("replay diverged from the committed history")
        return fresh


def with_event_ids(definition: Definition, ids: Mapping[str, str]) -> Definition:
    """Relabel events with identifiers observed on a target so that ordering can be verified."""
    events = [replace_event_id(event, ids.get(event.id, event.id)) for event in definition.events]
    return definition.model_copy(update={"events": events})


def replace_event_id(event: Event, identifier: str) -> Event:
    return event.model_copy(update={"id": identifier})


__all__ = [
    "Execution",
    "OracleTimeline",
    "SimulationRangeError",
    "State",
    "canonical_json",
    "evaluate",
    "initial_state",
    "state_hash",
    "step",
    "with_event_ids",
]
