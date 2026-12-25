"""Canonical, validated description of a universe used by the oracle and the fixtures."""

from __future__ import annotations

from typing import Annotated, Literal, Self

from pydantic import BaseModel, ConfigDict, Field, model_validator

INT64_MAX = 2**63 - 1
INT64_MIN = -(2**63)
BASIS_POINTS = 10_000

RESOURCES = ("food", "energy", "materials")
STATE_FIELDS = ("population", *RESOURCES, "technology", "stability")

FieldName = Literal["population", "food", "energy", "materials", "technology", "stability"]
Operator = Literal["gt", "gte", "lt", "lte", "eq", "neq"]
Key = Annotated[str, Field(pattern=r"^[A-Za-z0-9][A-Za-z0-9 _-]{0,62}$")]
Quantity = Annotated[int, Field(strict=True, ge=0, le=INT64_MAX)]
Level = Annotated[int, Field(strict=True, ge=0, le=1000)]
Delta = Annotated[int, Field(strict=True, ge=INT64_MIN, le=INT64_MAX)]
Rate = Annotated[int, Field(strict=True, ge=0, le=1_000_000)]
RelationshipScore = Annotated[int, Field(strict=True, ge=-100, le=100)]


class OracleModel(BaseModel):
    model_config = ConfigDict(extra="forbid", frozen=True)


class Rates(OracleModel):
    """Numeric rules of section 8.1. `technology_production_bp` is an evaluator extension."""

    food_production: Rate = 2
    food_consumption: Rate = 1
    energy_production: Rate = 1
    energy_consumption: Rate = 1
    materials_divisor: Annotated[int, Field(strict=True, ge=1, le=1_000_000)] = 10
    growth_bp: Annotated[int, Field(strict=True, ge=0, le=BASIS_POINTS)] = 100
    decline_bp: Annotated[int, Field(strict=True, ge=0, le=BASIS_POINTS)] = 200
    stability_penalty: Level = 20
    stability_recovery: Level = 5
    technology_production_bp: Annotated[int, Field(strict=True, ge=0, le=BASIS_POINTS)] = 0


class Faction(OracleModel):
    key: Key
    description: str = ""
    population: Quantity
    food: Quantity
    energy: Quantity
    materials: Quantity
    technology: Level
    stability: Level
    # Evaluator extension: the specification requires modifiers but defines no formula.
    production_modifier_bp: Annotated[int, Field(strict=True, ge=0, le=1_000_000)] = BASIS_POINTS
    consumption_modifier_bp: Annotated[int, Field(strict=True, ge=0, le=1_000_000)] = BASIS_POINTS


class Relationship(OracleModel):
    source: Key
    target: Key
    score: RelationshipScore

    @model_validator(mode="after")
    def _distinct(self) -> Self:
        if self.source == self.target:
            raise ValueError("a relationship needs two different factions")
        return self


class Comparison(OracleModel):
    faction: Key
    field: FieldName
    operator: Operator
    value: Delta


class AllOf(OracleModel):
    all: Annotated[list[Predicate], Field(min_length=1)]


class AnyOf(OracleModel):
    any: Annotated[list[Predicate], Field(min_length=1)]


Predicate = Comparison | AllOf | AnyOf


class FactionEffect(OracleModel):
    faction: Key
    field: FieldName
    delta: Delta


class RelationshipEffect(OracleModel):
    source: Key
    target: Key
    delta: Annotated[int, Field(strict=True, ge=-200, le=200)]


Effect = FactionEffect | RelationshipEffect


class ScheduledTrigger(OracleModel):
    tick: Annotated[int, Field(strict=True, ge=1)]


class ConditionalTrigger(OracleModel):
    when: Predicate
    once: bool = True


class Event(OracleModel):
    id: Key
    description: str = ""
    trigger: ScheduledTrigger | ConditionalTrigger
    effects: Annotated[list[Effect], Field(min_length=1)]


class ConditionalRule(OracleModel):
    """Evaluator extension: replaces rates while its predicate holds."""

    id: Key
    priority: Annotated[int, Field(strict=True, ge=0, le=1_000_000)]
    when: Predicate
    rates: Annotated[dict[str, int], Field(min_length=1)]

    @model_validator(mode="after")
    def _known_rates(self) -> Self:
        Rates.model_validate(self.rates)
        return self


def _references(predicate: Predicate) -> set[str]:
    if isinstance(predicate, Comparison):
        return {predicate.faction}
    children = predicate.all if isinstance(predicate, AllOf) else predicate.any
    return set().union(*(_references(child) for child in children))


class Definition(OracleModel):
    """Everything that determines a simulation outcome."""

    seed: Annotated[int, Field(strict=True, ge=0, le=INT64_MAX)] = 1
    rates: Rates = Rates()
    conditional_rules: list[ConditionalRule] = []
    factions: Annotated[list[Faction], Field(min_length=1)]
    relationships: list[Relationship] = []
    events: list[Event] = []

    @model_validator(mode="after")
    def _references_exist(self) -> Self:
        keys = [faction.key for faction in self.factions]
        if len(set(keys)) != len(keys):
            raise ValueError("faction keys must be unique")
        pairs = [(r.source, r.target) for r in self.relationships]
        if len(set(pairs)) != len(pairs):
            raise ValueError("relationships must be unique")
        for ids in ([e.id for e in self.events], [r.id for r in self.conditional_rules]):
            if len(set(ids)) != len(ids):
                raise ValueError("identifiers must be unique")
        used = {key for pair in pairs for key in pair}
        for rule in self.conditional_rules:
            used |= _references(rule.when)
        for event in self.events:
            if isinstance(event.trigger, ConditionalTrigger):
                used |= _references(event.trigger.when)
            for effect in event.effects:
                if isinstance(effect, FactionEffect):
                    used.add(effect.faction)
                elif (effect.source, effect.target) not in pairs:
                    raise ValueError(f"event {event.id} targets an unknown relationship")
        if unknown := used - set(keys):
            raise ValueError(f"unknown factions referenced: {sorted(unknown)}")
        return self


class Interpretation(OracleModel):
    """Selectable readings of ambiguous rules; defaults are the primary interpretation.

    See fixtures/ambiguities.v1.json for the rationale and disposition of every option.
    """

    scheduled_tick: Literal["produced_tick", "following_tick"] = "produced_tick"
    predicate_state: Literal["after_stability", "sequential"] = "after_stability"
    repeat_trigger: Literal["while_true", "on_transition"] = "while_true"
    rule_precedence: Literal["highest_number", "lowest_number"] = "highest_number"
    shortage_remainder: Literal["consumed", "retained"] = "consumed"
    identifier_order: Literal["lexicographic", "numeric"] = "lexicographic"
