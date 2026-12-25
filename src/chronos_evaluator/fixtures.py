"""Simulation fixtures, the ambiguity register and their verification against the oracle."""

from __future__ import annotations

import itertools
import json
from collections.abc import Iterator, Mapping
from functools import cache
from pathlib import Path
from typing import Annotated, Any, Literal, Self

from pydantic import Field, model_validator

from chronos_evaluator.oracle.engine import OracleTimeline
from chronos_evaluator.oracle.model import (
    Definition,
    Interpretation,
    Level,
    OracleModel,
    Quantity,
    Relationship,
)
from chronos_evaluator.paths import AMBIGUITIES, SIMULATION_FIXTURES
from chronos_evaluator.rubric import Rubric

Disposition = Literal["primary", "accepted", "review"]


class Option(OracleModel):
    value: str
    disposition: Disposition
    rationale: str


class Ambiguity(OracleModel):
    id: Annotated[str, Field(pattern=r"^AMB-\d{2}$")]
    spec_refs: Annotated[list[str], Field(min_length=1)]
    question: str
    parameter: str | None
    options: list[Option]
    treatment: str

    @model_validator(mode="after")
    def _options(self) -> Self:
        if self.parameter is None:
            if self.options:
                raise ValueError(f"{self.id}: options require an oracle parameter")
            return self
        default = getattr(Interpretation(), self.parameter)
        primary = [o.value for o in self.options if o.disposition == "primary"]
        if primary != [default]:
            raise ValueError(f"{self.id}: primary option must equal the oracle default {default}")
        for option in self.options:
            Interpretation.model_validate({self.parameter: option.value})
        return self


class AmbiguityRegister(OracleModel):
    register_version: str
    ambiguities: list[Ambiguity]


class ExpectedState(OracleModel):
    population: Quantity
    food: Quantity
    energy: Quantity
    materials: Quantity
    technology: Level
    stability: Level


class ExpectedExecution(OracleModel):
    event: str
    tick: int


class Expected(OracleModel):
    states: Annotated[dict[int, dict[str, ExpectedState]], Field(min_length=1)]
    executions: list[ExpectedExecution] | None = None
    relationships: dict[int, list[Relationship]] = Field(default_factory=dict)


class SimulationFixture(OracleModel):
    fixture_schema_version: Literal["1.0.0"]
    id: Annotated[str, Field(pattern=r"^[a-z0-9]+(-[a-z0-9]+)*$")]
    title: str
    provenance: Literal["specification", "derived"]
    spec_refs: Annotated[list[str], Field(min_length=1)]
    derivation: Annotated[str, Field(min_length=20)]
    checks: list[str]
    ambiguities: list[str]
    definition: Definition
    expected: Expected

    @property
    def last_tick(self) -> int:
        return max([*self.expected.states, *self.expected.relationships])


class Variant(OracleModel):
    """One combination of interpretations relevant to a fixture."""

    interpretation: Interpretation
    choices: dict[str, str]
    disposition: Disposition


class FixtureError(ValueError):
    """A fixture whose expectation disagrees with the specification oracle."""


@cache
def load_register(path: Path = AMBIGUITIES) -> AmbiguityRegister:
    return AmbiguityRegister.model_validate(json.loads(path.read_text(encoding="utf-8")))


@cache
def load_fixtures(directory: Path = SIMULATION_FIXTURES) -> Mapping[str, SimulationFixture]:
    fixtures: dict[str, SimulationFixture] = {}
    for path in sorted(directory.glob("*.json")):
        fixture = SimulationFixture.model_validate_json(path.read_text(encoding="utf-8"))
        if fixture.id != path.stem:
            raise FixtureError(f"{path.name}: id {fixture.id} does not match the file name")
        fixtures[fixture.id] = fixture
    if not fixtures:
        raise FixtureError(f"no fixtures found in {directory}")
    return fixtures


def variants(ambiguity_ids: list[str]) -> Iterator[Variant]:
    """Every combination of the listed ambiguities, primary interpretation first."""
    register = {item.id: item for item in load_register().ambiguities}
    entries = [register[key] for key in ambiguity_ids if register[key].parameter]
    order: dict[Disposition, int] = {"primary": 0, "accepted": 1, "review": 2}
    combinations = []
    for options in itertools.product(*(entry.options for entry in entries)):
        choices = {str(e.parameter): o.value for e, o in zip(entries, options, strict=True)}
        disposition = max((o.disposition for o in options), key=order.__getitem__, default=None)
        combinations.append(
            Variant(
                interpretation=Interpretation.model_validate(choices),
                choices=choices,
                disposition=disposition or "primary",
            )
        )
    yield from sorted(combinations, key=lambda variant: order[variant.disposition])


def _describe(actual: Any, expected: Any) -> str:
    return f"oracle {actual} != expected {expected}"


def verify_fixture(fixture: SimulationFixture, rubric: Rubric) -> list[str]:
    """Compare hand-derived expectations with the oracle; returns human-readable problems."""
    problems: list[str] = []
    known_checks = rubric.check_index()
    problems += [f"unknown check {check}" for check in fixture.checks if check not in known_checks]
    known = {item.id for item in load_register().ambiguities}
    if unknown := [item for item in fixture.ambiguities if item not in known]:
        return [*problems, f"unknown ambiguities {unknown}"]

    timeline = OracleTimeline(fixture.definition)
    timeline.advance(fixture.last_tick)
    timeline.replay()
    for tick, factions in fixture.expected.states.items():
        actual = timeline.snapshot(tick).factions
        for key, expected in factions.items():
            if dict(actual[key]) != expected.model_dump():
                detail = _describe(dict(actual[key]), expected.model_dump())
                problems.append(f"tick {tick}, {key}: {detail}")
    for tick, relationships in fixture.expected.relationships.items():
        scores = dict(timeline.snapshot(tick).relationships)
        wanted = {(r.source, r.target): r.score for r in relationships}
        if scores != wanted:
            problems.append(f"tick {tick} relationships: {_describe(scores, wanted)}")
    if fixture.expected.executions is not None:
        executed = [(item.event_id, item.tick) for item in timeline.executions]
        listed = [(item.event, item.tick) for item in fixture.expected.executions]
        if executed != listed:
            problems.append(f"executions: {_describe(executed, listed)}")
    return problems


def validate_fixtures(rubric: Rubric) -> dict[str, list[str]]:
    """Problems per fixture; every value is empty when all fixtures are valid."""
    return {key: verify_fixture(fixture, rubric) for key, fixture in load_fixtures().items()}
