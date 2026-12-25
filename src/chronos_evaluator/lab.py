"""Scenario helpers that build universes from canonical definitions and observe their state."""

from __future__ import annotations

import copy
import hashlib
import time
from collections.abc import Callable, Iterable, Mapping
from dataclasses import dataclass, field
from typing import Any

from chronos_evaluator.client import Api, Record, shape_error
from chronos_evaluator.fixtures import SimulationFixture, variants
from chronos_evaluator.oracle import (
    ConditionalTrigger,
    Definition,
    Event,
    FactionEffect,
    OracleTimeline,
    ScheduledTrigger,
)
from chronos_evaluator.oracle.engine import with_event_ids
from chronos_evaluator.oracle.model import STATE_FIELDS
from chronos_evaluator.outcomes import (
    Blocked,
    ContractMismatch,
    NeedsReview,
    Outcome,
    ParticipantFailure,
    prerequisite,
)
from chronos_evaluator.results import Attribution

TERMINAL = frozenset({"completed", "failed", "cancelled"})

FactionState = dict[str, int]


@dataclass(frozen=True)
class Account:
    email: str
    username: str
    password: str = field(repr=False)


def synthetic_account(identity: str, label: str) -> Account:
    """Reproducible synthetic identity that is unique to one evaluation and purpose."""
    nonce = hashlib.sha256(identity.encode()).hexdigest()[:10]
    password = f"Synthetic-{nonce}-{label}-9!"
    return Account(f"{label}-{nonce}@example.com", f"{label}_{nonce}", password)


@dataclass
class Universe:
    id: str
    name: str
    root_id: str
    definition: Definition
    faction_ids: dict[str, str]
    event_ids: dict[str, str] = field(default_factory=dict)


@dataclass(frozen=True)
class Observation:
    """Canonical view of one snapshot of the target."""

    tick: int
    factions: dict[str, FactionState]
    faction_ids: dict[str, str | None]
    relationships: dict[tuple[str, str], int]
    hash: str | None


@dataclass(frozen=True)
class JobResult:
    job_id: str | None
    status: str
    elapsed_seconds: float
    record: Record | None


def slug(key: str) -> str:
    return key.lower().replace(" ", "-").replace("_", "-")


def exact_integer(value: Any, name: str) -> int:
    """Accept JSON integers and decimal strings; reject everything with a fraction."""
    if isinstance(value, str) and value.lstrip("-").isdecimal():
        return int(value)
    if isinstance(value, float) and value.is_integer() and abs(value) < 2**53:
        return int(value)
    if isinstance(value, bool) or not isinstance(value, int):
        raise ParticipantFailure(f"{name} is not an integer: {value!r}")
    return value


class Lab:
    """Drives one authenticated account through canonical scenarios."""

    def __init__(self, api: Api, account: Account, *, job_timeout: float) -> None:
        self.api = api
        self.account = account
        self.job_timeout = job_timeout
        self._counter = 0

    @property
    def trusted(self) -> bool:
        return self.api.adapter.trusted

    def unique_name(self, label: str) -> str:
        self._counter += 1
        return f"{label} {self._counter:03d}"

    # --- Construction ----------------------------------------------------------------------

    @staticmethod
    def _faction_index(
        definition: Definition, faction_ids: Mapping[str, str]
    ) -> dict[str, dict[str, Any]]:
        return {
            faction.key: {
                "faction_slug": slug(faction.key),
                "faction_name": faction.key,
                "faction_description": faction.description or f"Synthetic faction {faction.key}",
                "faction_id": faction_ids.get(faction.key, slug(faction.key)),
                **faction.model_dump(exclude={"key", "description"}),
            }
            for faction in definition.factions
        }

    def definition_context(
        self, definition: Definition, faction_ids: Mapping[str, str] | None = None
    ) -> dict[str, Any]:
        index = self._faction_index(definition, faction_ids or {})
        return {
            "seed": definition.seed,
            "faction_index": index,
            "factions": list(index.values()),
            "relationships": [
                {
                    "source_slug": index[item.source]["faction_slug"],
                    "target_slug": index[item.target]["faction_slug"],
                    "source_name": item.source,
                    "target_name": item.target,
                    "source_id": index[item.source]["faction_id"],
                    "target_id": index[item.target]["faction_id"],
                    "score": item.score,
                    "disposition": "cooperation" if item.score >= 0 else "hostility",
                }
                for item in definition.relationships
            ],
            "rates": definition.rates.model_dump(),
            "conditional_rules": [
                {
                    "rule_id": rule.id,
                    "priority": rule.priority,
                    "when": rule.when,
                    "rule_rates": rule.rates,
                }
                for rule in definition.conditional_rules
            ],
        }

    def universe_variables(
        self, definition: Definition, name: str, description: str = "Synthetic evaluation universe"
    ) -> dict[str, Any]:
        return {
            **self.definition_context(definition),
            "name": name,
            "description": description,
        }

    def create_universe(
        self,
        definition: Definition,
        label: str = "Evaluation",
        *,
        mutate: Callable[[dict[str, Any]], None] | None = None,
    ) -> Universe:
        """Create a universe, its entities and its events, following the adapter's setup.

        `mutate` edits the canonical request variables, which negative tests use to submit
        values that a validated definition cannot represent.
        """
        variables = self.universe_variables(definition, self.unique_name(label))
        if mutate is not None:
            mutate(variables)
        created: Record | None = None
        faction_ids: dict[str, str] = {}
        for step in self.api.adapter.setup:
            if step.operation == "create_universe":
                created = self.api.record("create_universe", **variables)
                variables["universe_id"] = created["id"]
                continue
            for item in variables[step.each] if step.each else [{}]:
                reply = self.api.expect(step.operation, **{**variables, **item})
                if step.operation == "create_faction":
                    record = self.api.read(step.operation, reply)
                    faction_ids[item["faction_name"]] = str(record["id"])
            if step.each == "factions":
                variables.update(self.definition_context(definition, faction_ids))
        if created is None:
            raise Blocked("the adapter setup never creates a universe", Attribution.EVALUATOR)

        universe_id = str(created["id"])
        universe = Universe(
            id=universe_id,
            name=variables["name"],
            root_id=self.root_timeline(universe_id, created),
            definition=definition,
            faction_ids=faction_ids,
        )
        if not faction_ids:
            universe.faction_ids = self._resolve_faction_ids(universe, created)
        for event in definition.events:
            universe.event_ids[event.id] = self.create_event(universe, universe.root_id, event)
        return universe

    def given_universe(self, definition: Definition, label: str) -> Universe:
        """Create a universe as a precondition: failures block the check instead of failing it."""
        with prerequisite("create the scenario universe"):
            return self.create_universe(definition, label)

    def accepts(
        self, definition: Definition, mutate: Callable[[dict[str, Any]], None] | None = None
    ) -> Universe | None:
        """Create a universe, or return None when the target deliberately rejects it."""
        try:
            return self.create_universe(definition, "Validation", mutate=mutate)
        except Outcome as error:
            if error.rejected:
                return None
            raise

    def root_timeline(self, universe_id: str, created: Record | None = None) -> str:
        if created is not None and created.get("root_timeline_id"):
            return str(created.get("root_timeline_id"))
        timelines = self.api.records("list_timelines", universe_id=universe_id)
        roots = [item for item in timelines if item.get("parent_id") in (None, "", 0)]
        if len(roots) != 1:
            raise ParticipantFailure(f"expected one root timeline, found {len(roots)}")
        return str(roots[0]["id"])

    def _resolve_faction_ids(self, universe: Universe, created: Record) -> dict[str, str]:
        """Server-side identifiers by faction name; falls back to the client-chosen slugs."""
        candidates = [created]
        if not created.get("factions"):
            candidates.append(self.api.record("get_universe", universe_id=universe.id))
        for record in candidates:
            found = {
                str(item.get("name")): str(item.get("id"))
                for item in self._entities("faction", record.get("factions"))
                if item.get("name") and item.get("id")
            }
            if found:
                return found
        return {}

    def event_variables(self, universe: Universe, event: Event) -> dict[str, Any]:
        context = self.definition_context(universe.definition, universe.faction_ids)
        index = context["faction_index"]
        trigger = event.trigger
        effects = []
        for effect in event.effects:
            target: dict[str, str | None] = dict.fromkeys(
                f"{role}_{kind}"
                for role in ("faction", "source", "target")
                for kind in ("id", "name")
            )
            if isinstance(effect, FactionEffect):
                name: str = effect.field
                target["faction_id"] = index[effect.faction]["faction_id"]
                target["faction_name"] = effect.faction
            else:
                name = "relationship"
                target["source_id"] = index[effect.source]["faction_id"]
                target["source_name"] = effect.source
                target["target_id"] = index[effect.target]["faction_id"]
                target["target_name"] = effect.target
            effects.append(
                {
                    **target,
                    "field": name,
                    "delta": effect.delta,
                    "amount": abs(effect.delta),
                    "direction": "increase" if effect.delta >= 0 else "decrease",
                }
            )
        scheduled = isinstance(trigger, ScheduledTrigger)
        return {
            **context,
            "event_slug": slug(event.id),
            "event_name": event.id,
            "event_description": event.description or f"Synthetic event {event.id}",
            "trigger_type": "scheduled" if scheduled else "conditional",
            "tick": trigger.tick if isinstance(trigger, ScheduledTrigger) else None,
            "when": trigger.when if isinstance(trigger, ConditionalTrigger) else None,
            "once": trigger.once if isinstance(trigger, ConditionalTrigger) else True,
            "effects": effects,
            "effect": effects[0],
        }

    def create_event(self, universe: Universe, timeline_id: str, event: Event) -> str:
        variables = self.event_variables(universe, event)
        record = self.api.record("create_event", timeline_id=timeline_id, **variables)
        return str(record["id"])

    def fork(self, timeline_id: str, tick: int, label: str = "Branch") -> Record:
        return self.api.record(
            "fork_timeline",
            timeline_id=timeline_id,
            tick=tick,
            name=self.unique_name(label),
            description="Synthetic branch",
        )

    # --- Simulation ------------------------------------------------------------------------

    def start(self, timeline_id: str, ticks: int) -> Record | None:
        """Submit a simulation; None means that it was executed synchronously."""
        reply = self.api.expect("simulate", timeline_id=timeline_id, ticks=ticks)
        if not isinstance(reply.data, dict):
            return None
        job = self.api.read("simulate", reply)
        return job if job.get("id") and job.get("status") is not None else None

    def job_status(self, job: Record) -> str:
        raw = job["status"]
        status = self.api.adapter.enum("job_status", raw)
        if status is None:
            raise shape_error(self.api.adapter, f"unknown job status {raw!r}")
        return str(status)

    def wait(self, job: Record, *, timeout: float | None = None) -> JobResult:
        """Poll a job until it reaches a terminal state."""
        started = time.monotonic()
        limit = timeout or self.job_timeout
        job_id, delay = str(job["id"]), 0.02
        while (status := self.job_status(job)) not in TERMINAL:
            if time.monotonic() - started > limit:
                raise ParticipantFailure(f"job {job_id} is still {status} after {limit:.0f} s")
            time.sleep(delay)
            delay = min(delay * 1.5, 0.5)
            job = self.api.record("get_job", job_id=job_id)
        return JobResult(job_id, status, time.monotonic() - started, job)

    def advance(self, timeline_id: str, ticks: int) -> JobResult:
        """Simulate and require successful completion."""
        started = time.monotonic()
        job = self.start(timeline_id, ticks)
        if job is None:
            return JobResult(None, "completed", time.monotonic() - started, None)
        result = self.wait(job)
        if result.status != "completed":
            detail = result.record.get("error") if result.record else None
            raise ParticipantFailure(f"simulation job ended as {result.status}: {detail}")
        return JobResult(result.job_id, "completed", time.monotonic() - started, result.record)

    def current_tick(self, timeline_id: str) -> int:
        record = self.api.record("get_timeline", timeline_id=timeline_id)
        return exact_integer(record["current_tick"], "current_tick")

    # --- Observation -----------------------------------------------------------------------

    def _entities(self, entity: str, data: Any) -> list[Record]:
        if isinstance(data, dict):
            data = [{"id": key, **value} for key, value in data.items() if isinstance(value, dict)]
        if not isinstance(data, list):
            return []
        return [Record(entity, item, self.api.adapter) for item in data if isinstance(item, dict)]

    def observe(self, universe: Universe, timeline_id: str, tick: int) -> Observation:
        record = self.api.record("get_snapshot", timeline_id=timeline_id, tick=tick)
        return self.interpret(universe, record)

    def interpret(self, universe: Universe, record: Record) -> Observation:
        names = {identifier: key for key, identifier in universe.faction_ids.items()}
        names |= {slug(faction.key): faction.key for faction in universe.definition.factions}
        known = {faction.key for faction in universe.definition.factions}

        def resolve(value: Any) -> str | None:
            return value if value in known else names.get(str(value))

        factions: dict[str, FactionState] = {}
        identifiers: dict[str, str | None] = {}
        for item in self._entities("faction", record["factions"]):
            key = resolve(item.get("name")) or resolve(item.get("id"))
            if key is None:
                continue
            factions[key] = {
                name: exact_integer(item[name], f"{key}.{name}") for name in STATE_FIELDS
            }
            identifiers[key] = str(item.get("id")) if item.get("id") is not None else None
        if set(factions) != known:
            message = f"snapshot factions {sorted(factions)} do not match {sorted(known)}"
            raise shape_error(self.api.adapter, message)
        relationships: dict[tuple[str, str], int] = {}
        for item in self._entities("relationship", record.get("relationships")):
            source, target = resolve(item.get("source")), resolve(item.get("target"))
            if source and target:
                relationships[source, target] = exact_integer(item["score"], "relationship score")
        digest = record.get("hash")
        return Observation(
            tick=exact_integer(record["tick"], "snapshot tick"),
            factions=factions,
            faction_ids=identifiers,
            relationships=relationships,
            hash=str(digest) if digest is not None else None,
        )

    # --- Verification ----------------------------------------------------------------------

    def run_fixture(self, fixture: SimulationFixture) -> dict[str, Any]:
        """Execute a fixture on the target and verify it against every accepted reading."""
        universe = self.given_universe(fixture.definition, fixture.id)
        self.advance(universe.root_id, fixture.last_tick)
        ticks = _ticks_to_verify(fixture)
        observed = {tick: self.observe(universe, universe.root_id, tick) for tick in ticks}
        return self.verify(fixture, universe, observed)

    def verify(
        self,
        fixture: SimulationFixture,
        universe: Universe,
        observed: Mapping[int, Observation],
        *,
        relationship_ticks: Iterable[int] | None = None,
    ) -> dict[str, Any]:
        definition = with_event_ids(fixture.definition, universe.event_ids)
        first_difference: str | None = None
        for variant in variants(fixture.ambiguities):
            timeline = OracleTimeline(definition, variant.interpretation)
            timeline.advance(max(observed))
            difference = _difference(timeline, observed, relationship_ticks)
            if difference is None:
                details = {"fixture": fixture.id, "interpretation": variant.choices}
                if variant.disposition == "review":
                    raise NeedsReview(
                        f"{fixture.id}: the result only matches the arguable reading "
                        f"{variant.choices}; see fixtures/ambiguities.v1.json"
                    )
                return details
            first_difference = first_difference or difference
        self._raise_if_configuration_was_ignored(fixture, observed)
        raise AssertionError(f"{fixture.id}: {first_difference}")

    def _raise_if_configuration_was_ignored(
        self, fixture: SimulationFixture, observed: Mapping[int, Observation]
    ) -> None:
        """Silently ignored unknown fields point to the default adapter, not to the engine."""
        definition = fixture.definition
        plain = Definition(
            seed=definition.seed,
            factions=definition.factions,
            relationships=definition.relationships,
        )
        if self.trusted or plain == definition:
            return
        timeline = OracleTimeline(plain)
        timeline.advance(max(observed))
        if _difference(timeline, observed, None) is None:
            raise ContractMismatch(
                f"{fixture.id}: rules or events had no effect; the default adapter probably uses "
                "field names that the target ignores"
            )


def _ticks_to_verify(fixture: SimulationFixture) -> list[int]:
    if fixture.last_tick <= 20:
        return list(range(1, fixture.last_tick + 1))
    return sorted(fixture.expected.states)


def _difference(
    timeline: OracleTimeline,
    observed: Mapping[int, Observation],
    relationship_ticks: Iterable[int] | None,
) -> str | None:
    selected = set(observed if relationship_ticks is None else relationship_ticks)
    for tick, observation in sorted(observed.items()):
        if observation.tick != tick:
            return f"snapshot {tick} reports tick {observation.tick}"
        expected = timeline.snapshot(tick)
        for key, values in expected.factions.items():
            for name, value in values.items():
                actual = observation.factions[key][name]
                if actual != value:
                    return f"tick {tick}, {key}.{name}: expected {value}, observed {actual}"
        if tick in selected and expected.relationships:
            wanted = dict(expected.relationships)
            if observation.relationships != wanted:
                return f"tick {tick} relationships: {observation.relationships} != {wanted}"
    return None


def open_lab(api: Api, account: Account, *, job_timeout: float) -> Lab:
    """Register and log in a synthetic account."""
    api.recorder.redactor.register(account.password)
    credentials = {
        "email": account.email,
        "username": account.username,
        "password": account.password,
    }
    api.expect("register", **credentials)
    api.adopt_token(api.expect("login", **credentials))
    return Lab(api, account, job_timeout=job_timeout)


def assert_same_factions(
    actual: Mapping[str, Mapping[str, int]],
    expected: Mapping[str, Mapping[str, int]],
    subject: str,
) -> None:
    """Compare faction states and name the first difference."""
    assert actual.keys() == expected.keys(), f"{subject}: factions differ"
    for key, values in expected.items():
        for name, value in values.items():
            observed = actual[key][name]
            assert observed == value, f"{subject}: {key}.{name} is {observed} instead of {value}"


def differing_paths(first: Any, second: Any, path: tuple[Any, ...] = ()) -> list[tuple[Any, ...]]:
    """Locations at which two JSON documents of the same shape differ."""
    if isinstance(first, dict) and isinstance(second, dict):
        return [
            found
            for key in first.keys() & second.keys()
            for found in differing_paths(first[key], second[key], (*path, key))
        ]
    if isinstance(first, list) and isinstance(second, list) and len(first) == len(second):
        return [
            found
            for index, pair in enumerate(zip(first, second, strict=True))
            for found in differing_paths(*pair, (*path, index))
        ]
    return [] if first == second else [path]


def replace_at(document: Any, path: tuple[Any, ...], value: Any) -> Any:
    """Copy of a JSON document with one location replaced."""
    if not path:
        return value
    changed = dict(document) if isinstance(document, dict) else list(document)
    changed[path[0]] = replace_at(document[path[0]], path[1:], value)
    return changed


def with_negative_population(document: Any, *, only_last: bool = False) -> Any | None:
    """Copy of a document with invalid populations, or None if it contains no population.

    Every occurrence is damaged by default because a target may ignore redundant copies.
    """
    damaged = copy.deepcopy(document)
    owners: list[dict[str, Any]] = []

    def visit(node: Any) -> None:
        if isinstance(node, dict):
            if type(node.get("population")) is int:
                owners.append(node)
            for value in node.values():
                visit(value)
        elif isinstance(node, list):
            for value in node:
                visit(value)

    visit(damaged)
    for owner in owners[-1:] if only_last else owners:
        owner["population"] = -1
    return damaged if owners else None
