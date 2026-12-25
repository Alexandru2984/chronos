"""In-memory stub speaking the default adapter's dialect, with injectable defects.

This is test scaffolding, not a Chronos implementation: there is no database, no production
hardening and no independent engine (state comes from the oracle). Its purpose is to prove that
the evaluator recognises correct behaviour and detects each class of defect.
"""

from __future__ import annotations

import contextlib
import dataclasses
import hashlib
import itertools
import json
import re
import secrets
import threading
import time
from collections.abc import Callable, Iterator
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from datetime import UTC, datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any
from urllib.parse import unquote

from pydantic import ValidationError

from chronos_evaluator.oracle import Definition, OracleTimeline, state_hash
from chronos_evaluator.oracle.model import STATE_FIELDS

UI_PAGE = Path(__file__).with_name("ui.html")
MAX_BODY = 1024 * 1024
MAX_TICKS = 1000

FAULTS = {
    "wrong_growth": "snapshots report one person too many from tick 2 onwards",
    "missing_compare": "the comparison endpoint does not exist",
    "hang_compare": "the comparison endpoint never answers in time",
    "bad_snapshot_schema": "snapshots omit all faction values",
    "broken_create": "universe creation returns a server error",
    "partial_export": "exports omit snapshots and event history",
    "no_ownership": "any account can access every universe",
    "accept_invalid": "rules, events and forks are not validated",
    "volatile": "all data is lost on restart",
    "refire_events": "one-time events fire again after a restart",
    "insecure_headers": "security headers, cookie flags and CSRF checks are missing",
    "throttle": "every fifth API request is rate limited with a Retry-After header",
    "broken_ui": "the interface overflows, logs errors, lacks labels and ignores submissions",
}
UI_DEFECTS = (
    ("<label>${label} <input name=", '${label} <input placeholder="${label}" name='),
    ("</style>", "main { width: 2000px; }</style>"),
    ("async function start() {", "async function start() { console.error('synthetic defect');"),
    ("await api('POST', '/universes', {", "void ({"),
)


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str) -> None:
        super().__init__(message)
        self.status, self.code, self.message = status, code, message


def not_found() -> ApiError:
    return ApiError(404, "not_found", "Resource not found")


def invalid(message: str) -> ApiError:
    return ApiError(422, "invalid_request", message)


def now() -> str:
    return datetime.now(UTC).isoformat()


@dataclass
class User:
    id: str
    email: str
    username: str
    salt: bytes
    password_hash: bytes


@dataclass
class Timeline:
    id: str
    universe_id: str
    parent_id: str | None
    name: str
    description: str
    history: OracleTimeline
    events: list[dict[str, Any]] = field(default_factory=list)
    job_id: str | None = None


@dataclass
class World:
    id: str
    owner: str
    name: str
    description: str
    definition: Definition
    root_id: str
    created_at: str = field(default_factory=now)
    updated_at: str = field(default_factory=now)
    archived: bool = False
    readers: set[str] = field(default_factory=set)


@dataclass
class Job:
    id: str
    timeline_id: str
    requested: int
    completed: int = 0
    status: str = "queued"
    cancel: bool = False
    interrupted: bool = False


class SyntheticTarget:
    """State and behaviour of the stub, independent of HTTP."""

    def __init__(self, faults: frozenset[str] = frozenset(), tick_delay: float = 0.0004) -> None:
        if unknown := faults - set(FAULTS):
            raise ValueError(f"unknown faults: {sorted(unknown)}")
        self.faults = faults
        self.tick_delay = tick_delay
        self.lock = threading.RLock()
        self.requests = itertools.count()
        self.workers = ThreadPoolExecutor(max_workers=4, thread_name_prefix="synthetic-job")
        self.users: dict[str, User] = {}
        self.sessions: dict[str, str] = {}
        self.worlds: dict[str, World] = {}
        self.timelines: dict[str, Timeline] = {}
        self.jobs: dict[str, Job] = {}
        self.sequence = 0

    def identifier(self, prefix: str) -> str:
        self.sequence += 1
        return f"{prefix}-{self.sequence:08d}"

    # --- Accounts --------------------------------------------------------------------------

    def register(self, body: dict[str, Any]) -> User:
        email, password = body.get("email"), body.get("password")
        if not isinstance(email, str) or "@" not in email:
            raise invalid("email is invalid")
        if not isinstance(password, str) or len(password) < 8:
            raise invalid("password is too short")
        if email in self.users:
            raise ApiError(409, "conflict", "Account already exists")
        salt = secrets.token_bytes(16)
        digest = hashlib.scrypt(password.encode(), salt=salt, n=1024, r=8, p=1)
        user = User(self.identifier("usr"), email, str(body.get("username", "")), salt, digest)
        self.users[email] = user
        return user

    def login(self, body: dict[str, Any]) -> User:
        user = self.users.get(str(body.get("email")))
        password = str(body.get("password", "")).encode()
        if user is None or not secrets.compare_digest(
            hashlib.scrypt(password, salt=user.salt, n=1024, r=8, p=1), user.password_hash
        ):
            raise ApiError(401, "invalid_credentials", "Invalid email or password")
        return user

    # --- Access ----------------------------------------------------------------------------

    def world(self, user: User, identifier: str, *, write: bool = False) -> World:
        world = self.worlds.get(identifier)
        if world is None:
            raise not_found()
        if world.owner == user.id or "no_ownership" in self.faults:
            return world
        if user.id in world.readers:
            if write:
                raise ApiError(403, "forbidden", "Read-only access")
            return world
        raise not_found()

    def timeline(self, user: User, identifier: str, *, write: bool = False) -> Timeline:
        timeline = self.timelines.get(identifier)
        if timeline is None:
            raise not_found()
        self.world(user, timeline.universe_id, write=write)
        return timeline

    # --- Universes -------------------------------------------------------------------------

    def parse_definition(self, body: dict[str, Any]) -> Definition:
        state = body.get("initial_state") or {}
        names = {f.get("id"): f.get("name") for f in state.get("factions", [])}
        rules = dict(body.get("rules") or {})
        conditional = rules.pop("conditional", [])
        renamed = {
            "food_production_rate": "food_production",
            "food_consumption_rate": "food_consumption",
            "energy_production_rate": "energy_production",
            "energy_consumption_rate": "energy_consumption",
            "materials_population_divisor": "materials_divisor",
            "population_growth_bp": "growth_bp",
            "population_decline_bp": "decline_bp",
            "shortage_stability_penalty": "stability_penalty",
        }
        factions = [
            {"key": f.get("name"), **{k: v for k, v in f.items() if k not in ("id", "name")}}
            for f in state.get("factions", [])
        ]
        return Definition.model_validate(
            {
                "seed": body.get("seed", 1),
                "rates": {renamed.get(key, key): value for key, value in rules.items()},
                "conditional_rules": [
                    {
                        "id": rule.get("id"),
                        "priority": rule.get("priority"),
                        "when": _condition(rule.get("condition"), names),
                        "rates": rule.get("set"),
                    }
                    for rule in conditional
                ],
                "factions": factions,
                "relationships": [
                    {
                        "source": names.get(r.get("source_faction_id")),
                        "target": names.get(r.get("target_faction_id")),
                        "score": r.get("score"),
                    }
                    for r in state.get("relationships", [])
                ],
            }
        )

    def create_world(
        self, user: User, name: Any, description: Any, definition: Definition
    ) -> World:
        if not isinstance(name, str) or not name.strip():
            raise invalid("name is required")
        world = World(self.identifier("uni"), user.id, name, str(description or ""), definition, "")
        root = Timeline(
            self.identifier("tln"), world.id, None, "Root", "", OracleTimeline(definition)
        )
        world.root_id = root.id
        self.worlds[world.id] = world
        self.timelines[root.id] = root
        return world

    def add_event(self, world: World, timeline: Timeline, body: dict[str, Any]) -> dict[str, Any]:
        names = {_slug(f.key): f.key for f in world.definition.factions}
        trigger = body.get("trigger") or {}
        identifier = self.identifier("evt")
        effects = []
        for effect in body.get("effects") or []:
            if effect.get("type") == "relationship":
                pair = {
                    "source": names.get(effect.get("source_faction_id")),
                    "target": names.get(effect.get("target_faction_id")),
                }
                effects.append({**pair, "delta": effect.get("amount")})
            else:
                faction = names.get(effect.get("faction_id"))
                delta = {"field": effect.get("type"), "delta": effect.get("amount")}
                effects.append({"faction": faction, **delta})
        when = (
            {"tick": trigger.get("tick")}
            if trigger.get("type") == "scheduled"
            else {
                "when": _condition(trigger.get("condition"), names),
                "once": trigger.get("once", True),
            }
        )
        definition = timeline.history.definition
        event = {"id": identifier, "trigger": when, "effects": effects}
        try:
            updated = Definition.model_validate(
                {
                    **definition.model_dump(),
                    "events": [*(e.model_dump() for e in definition.events), event],
                }
            )
        except ValidationError:
            if "accept_invalid" not in self.faults:
                raise
            updated = definition
        timeline.history.definition = updated
        stored = {**body, "id": identifier, "timeline_id": timeline.id}
        timeline.events.append(stored)
        return self.event_view(timeline, stored)

    def fork(self, parent: Timeline, body: dict[str, Any]) -> Timeline:
        tick = body.get("tick")
        valid = isinstance(tick, int) and 0 <= tick <= parent.history.tick
        if not valid and "accept_invalid" not in self.faults:
            raise invalid("fork tick is not committed")
        fork_tick = tick if valid and isinstance(tick, int) else 0
        child = Timeline(
            self.identifier("tln"),
            parent.universe_id,
            parent.id,
            str(body.get("name", "")),
            str(body.get("description", "")),
            parent.history.fork(fork_tick),
        )
        child.events = [{**event, "timeline_id": child.id} for event in parent.events]
        self.timelines[child.id] = child
        return child

    # --- Jobs ------------------------------------------------------------------------------

    def simulate(self, timeline: Timeline, ticks: Any) -> Job:
        if not isinstance(ticks, int) or isinstance(ticks, bool) or not 1 <= ticks <= MAX_TICKS:
            raise invalid(f"ticks must be between 1 and {MAX_TICKS}")
        active = self.jobs.get(timeline.job_id or "")
        if active and active.status in ("queued", "running"):
            raise ApiError(409, "conflict", "A simulation job is already running")
        job = Job(self.identifier("job"), timeline.id, ticks)
        self.jobs[job.id] = job
        timeline.job_id = job.id
        self.workers.submit(self.run_job, job)
        return job

    def run_job(self, job: Job) -> None:
        while True:
            with self.lock:
                timeline = self.timelines.get(job.timeline_id)
                if job.interrupted:
                    return
                if timeline is None or job.cancel:
                    job.status = "cancelled"
                    return
                job.status = "running"
                try:
                    timeline.history.advance(1)
                except ArithmeticError:
                    job.status = "failed"
                    return
                job.completed += 1
                if job.completed >= job.requested:
                    job.status = "completed"
                    return
            time.sleep(self.tick_delay)

    def restart(self) -> None:
        """Imitate a process restart: interrupt jobs, then recover from 'durable' state."""
        with self.lock:
            interrupted = [j for j in self.jobs.values() if j.status in ("queued", "running")]
            for job in interrupted:
                job.interrupted = True
        self.workers.shutdown(wait=True)
        self.workers = ThreadPoolExecutor(max_workers=4, thread_name_prefix="synthetic-job")
        with self.lock:
            if "volatile" in self.faults:
                for store in (self.users, self.sessions, self.worlds, self.timelines, self.jobs):
                    store.clear()
                return
            if "refire_events" in self.faults:
                for timeline in self.timelines.values():
                    states = timeline.history._states
                    states[-1] = dataclasses.replace(states[-1], fired=frozenset())
            for job in interrupted:
                job.interrupted = False
                self.workers.submit(self.run_job, job)

    # --- Views -----------------------------------------------------------------------------

    def world_view(self, world: World) -> dict[str, Any]:
        definition = world.definition.model_dump()
        rules = {**definition["rates"], "conditional": definition["conditional_rules"]}
        return {
            "id": world.id,
            "owner_id": world.owner,
            "name": world.name,
            "description": world.description,
            "seed": world.definition.seed,
            "schema_version": "1",
            "created_at": world.created_at,
            "updated_at": world.updated_at,
            "archived": world.archived,
            "root_timeline_id": world.root_id,
            "initial_state": {
                "factions": [
                    {
                        **{k: v for k, v in f.items() if k != "key"},
                        "id": _slug(f["key"]),
                        "name": f["key"],
                    }
                    for f in definition["factions"]
                ],
                "relationships": _relationship_views(
                    {(r.source, r.target): r.score for r in world.definition.relationships}
                ),
            },
            "rules": rules,
        }

    def timeline_view(self, timeline: Timeline) -> dict[str, Any]:
        return {
            "id": timeline.id,
            "universe_id": timeline.universe_id,
            "parent_timeline_id": timeline.parent_id,
            "fork_tick": timeline.history.fork_tick if timeline.parent_id else None,
            "name": timeline.name,
            "description": timeline.description,
            "current_tick": timeline.history.tick,
            "status": "active",
        }

    def snapshot_view(self, timeline: Timeline, tick: int) -> dict[str, Any]:
        state = timeline.history.snapshot(tick)
        view: dict[str, Any] = {"tick": tick, "state_hash": state_hash(state)}
        if "bad_snapshot_schema" in self.faults:
            return {**view, "payload": "opaque"}
        extra = 1 if "wrong_growth" in self.faults and tick >= 2 else 0
        view["state"] = {
            "factions": [
                {
                    "id": _slug(key),
                    "name": key,
                    **{name: values[name] for name in STATE_FIELDS},
                    "population": values["population"] + extra,
                }
                for key, values in state.factions.items()
            ],
            "relationships": _relationship_views(dict(state.relationships)),
        }
        return view

    def event_view(self, timeline: Timeline, event: dict[str, Any]) -> dict[str, Any]:
        ticks = [e.tick for e in timeline.history.executions if e.event_id == event["id"]]
        return {
            **event,
            "status": "executed" if ticks else "pending",
            "execution_tick": ticks[-1] if ticks else None,
            "execution_count": len(ticks),
        }

    def job_view(self, job: Job) -> dict[str, Any]:
        return {
            "id": job.id,
            "timeline_id": job.timeline_id,
            "status": job.status,
            "requested_ticks": job.requested,
            "completed_ticks": job.completed,
            "error": None,
        }

    def compare(self, timelines: list[Timeline]) -> dict[str, Any]:
        base, *others = timelines
        tick = min(t.history.tick for t in timelines)
        first = base.history.snapshot(tick)
        rows = []
        for other in others:
            second = other.history.snapshot(tick)
            for key in sorted(first.factions.keys() & second.factions.keys()):
                for name in STATE_FIELDS:
                    a, b = first.factions[key][name], second.factions[key][name]
                    percent = None if a == 0 else round((b - a) * 100 / a, 4)
                    rows.append(
                        {
                            "faction": key,
                            "metric": name,
                            "base": a,
                            "other": b,
                            "absolute_difference": b - a,
                            "percentage_difference": percent,
                        }
                    )
        return {
            "tick": tick,
            "timelines": [self.timeline_view(t) for t in timelines],
            "differences": rows,
        }

    # --- Import and export -----------------------------------------------------------------

    def export(self, world: World) -> dict[str, Any]:
        timelines = [t for t in self.timelines.values() if t.universe_id == world.id]
        document: dict[str, Any] = {
            "schema_version": "1",
            "universe": self.world_view(world),
            "rules": world.definition.rates.model_dump(),
            "timelines": [self.timeline_view(t) for t in timelines],
            "definitions": {t.id: t.history.definition.model_dump() for t in timelines},
            "events": [self.event_view(t, e) for t in timelines for e in t.events],
        }
        if "partial_export" not in self.faults:
            document["snapshots"] = [
                {"timeline_id": t.id, **self.snapshot_view(t, tick)}
                for t in timelines
                for tick in range(t.history.tick + 1)
            ]
            document["event_executions"] = [
                {"timeline_id": t.id, "event_id": e.event_id, "tick": e.tick}
                for t in timelines
                for e in t.history.executions
            ]
        return document

    def import_world(self, user: User, document: Any) -> World:
        if not isinstance(document, dict) or document.get("schema_version") != "1":
            raise invalid("unsupported document version")
        try:
            source = document["universe"]
            definitions = document["definitions"]
            entries = {entry["id"]: entry for entry in document["timelines"]}
            snapshots = document["snapshots"]
            histories: dict[str, OracleTimeline] = {}
            pending = dict(entries)
            while pending:
                ready = [k for k, e in pending.items() if e["parent_timeline_id"] not in pending]
                if not ready:
                    raise invalid("cyclic timeline references")
                for key in ready:
                    entry = pending.pop(key)
                    definition = Definition.model_validate(definitions[key])
                    parent = entry["parent_timeline_id"]
                    history = (
                        OracleTimeline(definition)
                        if parent is None
                        else histories[parent].fork(entry["fork_tick"], definition)
                    )
                    if not history.tick <= entry["current_tick"] <= 100_000:
                        raise invalid("inconsistent timeline ticks")
                    if entry["current_tick"] > history.tick:
                        history.advance(entry["current_tick"] - history.tick)
                    histories[key] = history
            for snapshot in snapshots:
                state = histories[snapshot["timeline_id"]].snapshot(snapshot["tick"])
                factions = {f["name"]: f for f in snapshot["state"]["factions"]}
                for key, values in state.factions.items():
                    if any(factions[key][name] != values[name] for name in STATE_FIELDS):
                        raise invalid("snapshot does not match the simulation")
            roots = [key for key, entry in entries.items() if entry["parent_timeline_id"] is None]
            if len(roots) != 1:
                raise invalid("exactly one root timeline is required")
            base = histories[roots[0]].definition.model_copy(update={"events": []})
            world = self.create_world(user, source["name"], source["description"], base)
        except (KeyError, TypeError, AttributeError, IndexError, ValueError) as error:
            raise invalid("malformed universe document") from error
        mapping = {roots[0]: world.root_id}
        for key in histories:
            mapping.setdefault(key, self.identifier("tln"))
        for key, history in histories.items():
            entry = entries[key]
            events = [e for e in document.get("events", []) if e.get("timeline_id") == key]
            self.timelines[mapping[key]] = Timeline(
                mapping[key],
                world.id,
                mapping.get(entry["parent_timeline_id"]),
                entry["name"],
                entry["description"],
                history,
                [{**event, "timeline_id": mapping[key]} for event in events],
            )
        return world


def _slug(key: str) -> str:
    return key.lower().replace(" ", "-")


def _relationship_views(scores: dict[tuple[str, str], int]) -> list[dict[str, Any]]:
    return [
        {
            "source_faction_id": _slug(source),
            "target_faction_id": _slug(target),
            "score": score,
            "status": "cooperation" if score >= 0 else "hostility",
        }
        for (source, target), score in scores.items()
    ]


def _condition(condition: Any, names: dict[Any, Any]) -> Any:
    if not isinstance(condition, dict):
        raise invalid("condition is required")
    for name, target in (("and", "all"), ("or", "any")):
        if name in condition:
            return {target: [_condition(child, names) for child in condition[name]]}
    fields = {key: condition.get(key) for key in ("field", "operator", "value")}
    return {**fields, "faction": names.get(condition.get("faction_id"))}


Route = tuple[str, re.Pattern[str], str]


def _route(method: str, path: str, name: str) -> Route:
    return method, re.compile(re.sub(r"\{(\w+)\}", r"(?P<\1>[^/]+)", path) + r"$"), name


ROUTES: list[Route] = [
    _route("POST", "/api/v1/auth/register", "register"),
    _route("POST", "/api/v1/auth/login", "login"),
    _route("POST", "/api/v1/auth/logout", "logout"),
    _route("GET", "/api/v1/auth/me", "me"),
    _route("GET", "/api/v1/universes", "list_universes"),
    _route("POST", "/api/v1/universes", "create_universe"),
    _route("POST", "/api/v1/universes/import", "import_universe"),
    _route("GET", "/api/v1/universes/{universe}", "get_universe"),
    _route("PATCH", "/api/v1/universes/{universe}", "update_universe"),
    _route("DELETE", "/api/v1/universes/{universe}", "delete_universe"),
    _route("GET", "/api/v1/universes/{universe}/export", "export_universe"),
    _route("POST", "/api/v1/universes/{universe}/archive", "archive_universe"),
    _route("POST", "/api/v1/universes/{universe}/restore", "restore_universe"),
    _route("POST", "/api/v1/universes/{universe}/duplicate", "duplicate_universe"),
    _route("POST", "/api/v1/universes/{universe}/shares", "share_universe"),
    _route("POST", "/api/v1/universes/{universe}/factions", "create_faction"),
    _route("GET", "/api/v1/universes/{universe}/timelines", "list_timelines"),
    _route("POST", "/api/v1/universes/{universe}/timelines", "create_timeline"),
    _route("GET", "/api/v1/timelines/{timeline}", "get_timeline"),
    _route("PATCH", "/api/v1/timelines/{timeline}", "update_timeline"),
    _route("DELETE", "/api/v1/timelines/{timeline}", "delete_timeline"),
    _route("POST", "/api/v1/timelines/{timeline}/fork", "fork"),
    _route("POST", "/api/v1/timelines/{timeline}/replay", "replay"),
    _route("POST", "/api/v1/timelines/{timeline}/simulate", "simulate"),
    _route("GET", "/api/v1/timelines/{timeline}/snapshots", "list_snapshots"),
    _route("GET", "/api/v1/timelines/{timeline}/snapshots/{tick}", "get_snapshot"),
    _route("GET", "/api/v1/timelines/{timeline}/events", "list_events"),
    _route("POST", "/api/v1/timelines/{timeline}/events", "create_event"),
    _route("GET", "/api/v1/jobs/{job}", "get_job"),
    _route("POST", "/api/v1/jobs/{job}/cancel", "cancel_job"),
    _route("POST", "/api/v1/compare", "compare"),
]

Result = tuple[int, Any]


class Endpoints:
    """Authenticated operations; every method receives the user, path values and body."""

    def __init__(self, target: SyntheticTarget) -> None:
        self.target = target

    def me(self, user: User, **_: Any) -> Result:
        return 200, {"id": user.id, "email": user.email, "username": user.username}

    def list_universes(self, user: User, **_: Any) -> Result:
        worlds = [w for w in self.target.worlds.values() if w.owner == user.id]
        return 200, {"universes": [self.target.world_view(world) for world in worlds]}

    def create_universe(self, user: User, body: dict[str, Any], **_: Any) -> Result:
        if "broken_create" in self.target.faults:
            raise ApiError(500, "internal", "Internal error")
        try:
            definition = self.target.parse_definition(body)
        except ValidationError:
            if "accept_invalid" not in self.target.faults:
                raise
            definition = Definition.model_validate(
                {"factions": [{"key": "Fallback", **dict.fromkeys(STATE_FIELDS, 0)}]}
            )
        world = self.target.create_world(
            user, body.get("name"), body.get("description"), definition
        )
        return 201, self.target.world_view(world)

    def import_universe(self, user: User, body: dict[str, Any], **_: Any) -> Result:
        return 201, self.target.world_view(self.target.import_world(user, body))

    def get_universe(self, user: User, universe: str, **_: Any) -> Result:
        return 200, self.target.world_view(self.target.world(user, universe))

    def update_universe(self, user: User, universe: str, body: dict[str, Any], **_: Any) -> Result:
        world = self.target.world(user, universe, write=True)
        world.name = str(body.get("name", world.name))
        world.description = str(body.get("description", world.description))
        world.updated_at = now()
        return 200, self.target.world_view(world)

    def delete_universe(self, user: User, universe: str, **_: Any) -> Result:
        world = self.target.world(user, universe, write=True)
        del self.target.worlds[world.id]
        for key in [k for k, t in self.target.timelines.items() if t.universe_id == world.id]:
            del self.target.timelines[key]
        return 204, None

    def export_universe(self, user: User, universe: str, **_: Any) -> Result:
        return 200, self.target.export(self.target.world(user, universe))

    def _archive(self, user: User, universe: str, archived: bool) -> Result:
        world = self.target.world(user, universe, write=True)
        world.archived = archived
        return 200, self.target.world_view(world)

    def archive_universe(self, user: User, universe: str, **_: Any) -> Result:
        return self._archive(user, universe, True)

    def restore_universe(self, user: User, universe: str, **_: Any) -> Result:
        return self._archive(user, universe, False)

    def duplicate_universe(self, user: User, universe: str, **_: Any) -> Result:
        world = self.target.world(user, universe)
        copy = self.target.create_world(
            user, f"{world.name} copy", world.description, world.definition
        )
        return 201, self.target.world_view(copy)

    def share_universe(self, user: User, universe: str, body: dict[str, Any], **_: Any) -> Result:
        world = self.target.world(user, universe, write=True)
        reader = self.target.users.get(str(body.get("email")))
        if reader is None:
            raise invalid("unknown account")
        world.readers.add(reader.id)
        return 201, {"id": self.target.identifier("shr"), "permission": "read"}

    def create_faction(self, user: User, universe: str, body: dict[str, Any], **_: Any) -> Result:
        """Extends the stored definition for the UI fixture; existing history is unaffected."""
        world = self.target.world(user, universe, write=True)
        values = {name: body.get(name) for name in STATE_FIELDS}
        added = {"key": body.get("name"), **values}
        existing = world.definition.model_dump()
        world.definition = Definition.model_validate(
            {**existing, "factions": [*existing["factions"], added]}
        )
        return 201, self.target.world_view(world)

    def list_timelines(self, user: User, universe: str, **_: Any) -> Result:
        world = self.target.world(user, universe)
        found = [t for t in self.target.timelines.values() if t.universe_id == world.id]
        return 200, {"timelines": [self.target.timeline_view(item) for item in found]}

    def create_timeline(self, user: User, universe: str, body: dict[str, Any], **_: Any) -> Result:
        world = self.target.world(user, universe, write=True)
        root = self.target.timelines[world.root_id]
        child = self.target.fork(root, {**body, "tick": 0})
        return 201, self.target.timeline_view(child)

    def get_timeline(self, user: User, timeline: str, **_: Any) -> Result:
        return 200, self.target.timeline_view(self.target.timeline(user, timeline))

    def update_timeline(self, user: User, timeline: str, body: dict[str, Any], **_: Any) -> Result:
        found = self.target.timeline(user, timeline, write=True)
        found.name = str(body.get("name", found.name))
        found.description = str(body.get("description", found.description))
        return 200, self.target.timeline_view(found)

    def delete_timeline(self, user: User, timeline: str, **_: Any) -> Result:
        found = self.target.timeline(user, timeline, write=True)
        children = any(t.parent_id == found.id for t in self.target.timelines.values())
        if found.parent_id is None or children:
            raise ApiError(409, "conflict", "Only leaf branches can be deleted")
        del self.target.timelines[found.id]
        return 204, None

    def fork(self, user: User, timeline: str, body: dict[str, Any], **_: Any) -> Result:
        parent = self.target.timeline(user, timeline, write=True)
        return 201, self.target.timeline_view(self.target.fork(parent, body))

    def replay(self, user: User, timeline: str, **_: Any) -> Result:
        found = self.target.timeline(user, timeline)
        fresh = found.history.replay()
        return 200, {"matches": True, "state_hash": state_hash(fresh.snapshot(fresh.tick))}

    def simulate(self, user: User, timeline: str, body: dict[str, Any], **_: Any) -> Result:
        found = self.target.timeline(user, timeline, write=True)
        return 202, self.target.job_view(self.target.simulate(found, body.get("ticks")))

    def list_snapshots(self, user: User, timeline: str, **_: Any) -> Result:
        found = self.target.timeline(user, timeline)
        ticks = range(found.history.tick + 1)
        return 200, {"snapshots": [self.target.snapshot_view(found, tick) for tick in ticks]}

    def get_snapshot(self, user: User, timeline: str, tick: str, **_: Any) -> Result:
        found = self.target.timeline(user, timeline)
        if not tick.isdecimal():
            raise invalid("tick must be a non-negative integer")
        if int(tick) > found.history.tick:
            raise not_found()
        return 200, self.target.snapshot_view(found, int(tick))

    def list_events(self, user: User, timeline: str, **_: Any) -> Result:
        found = self.target.timeline(user, timeline)
        return 200, {"events": [self.target.event_view(found, event) for event in found.events]}

    def create_event(self, user: User, timeline: str, body: dict[str, Any], **_: Any) -> Result:
        found = self.target.timeline(user, timeline, write=True)
        return 201, self.target.add_event(self.target.worlds[found.universe_id], found, body)

    def job(self, user: User, identifier: str, *, write: bool = False) -> Job:
        job = self.target.jobs.get(identifier)
        if job is None:
            raise not_found()
        self.target.timeline(user, job.timeline_id, write=write)
        return job

    def get_job(self, user: User, job: str, **_: Any) -> Result:
        return 200, self.target.job_view(self.job(user, job))

    def cancel_job(self, user: User, job: str, **_: Any) -> Result:
        found = self.job(user, job, write=True)
        if found.status not in ("queued", "running"):
            raise ApiError(409, "conflict", "Job already finished")
        found.cancel = True
        return 202, self.target.job_view(found)

    def compare(self, user: User, body: dict[str, Any], **_: Any) -> Result:
        identifiers = body.get("timeline_ids")
        if not isinstance(identifiers, list) or len(set(map(str, identifiers))) < 2:
            raise invalid("at least two timelines are required")
        timelines = [self.target.timeline(user, str(item)) for item in identifiers]
        return 200, self.target.compare(timelines)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    # Headers and body are separate writes; without this every reply waits for a delayed ACK.
    disable_nagle_algorithm = True
    server: SyntheticServer

    def log_message(self, format: str, *args: Any) -> None:
        """Silence request logging."""

    def _cookies(self) -> dict[str, str]:
        pairs = (part.strip().partition("=") for part in self.headers.get("Cookie", "").split(";"))
        return {name: value for name, _, value in pairs if name}

    def _reply(
        self, status: int, payload: Any, headers: list[tuple[str, str]] | None = None
    ) -> None:
        if isinstance(payload, bytes):
            body, content_type = payload, "text/html; charset=utf-8"
        else:
            body = b"" if payload is None else json.dumps(payload).encode()
            content_type = "application/json"
        self.send_response(status)
        if status != 204:
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
        self._security_headers()
        for name, value in headers or []:
            self.send_header(name, value)
        self.end_headers()
        self.wfile.write(body)

    def _security_headers(self) -> None:
        if "insecure_headers" in self.server.target.faults:
            return
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("X-Frame-Options", "DENY")
        self.send_header("Referrer-Policy", "no-referrer")
        self.send_header(
            "Content-Security-Policy",
            "default-src 'self'; script-src 'self' 'unsafe-inline'; "
            "style-src 'self' 'unsafe-inline'",
        )

    def _error(self, error: ApiError) -> None:
        self._reply(error.status, {"error": {"code": error.code, "message": error.message}})

    def _body(self) -> Any:
        length = int(self.headers.get("Content-Length") or 0)
        if length > MAX_BODY:
            self.close_connection = True
            raise ApiError(413, "too_large", "Request body is too large")
        raw = self.rfile.read(length)
        if not raw:
            return {}
        try:
            data = json.loads(raw)
        except ValueError as error:
            raise ApiError(400, "malformed_json", "Malformed JSON") from error
        if not isinstance(data, dict):
            raise invalid("a JSON object is required")
        return data

    def _session_cookies(self, token: str) -> list[tuple[str, str]]:
        flags = "Path=/" if self._insecure else "Path=/; HttpOnly; SameSite=Lax"
        return [
            ("Set-Cookie", f"chronos_session={token}; {flags}"),
            ("Set-Cookie", f"chronos_csrf={secrets.token_hex(16)}; Path=/; SameSite=Lax"),
        ]

    @property
    def _insecure(self) -> bool:
        return "insecure_headers" in self.server.target.faults

    def _user(self) -> User:
        target = self.server.target
        email = target.sessions.get(self._cookies().get("chronos_session", ""))
        user = target.users.get(email or "")
        if user is None:
            raise ApiError(401, "unauthenticated", "Authentication required")
        return user

    def _check_csrf(self) -> None:
        cookies = self._cookies()
        if self._insecure or self.command == "GET" or "chronos_session" not in cookies:
            return
        if self.headers.get("X-CSRF-Token") != cookies.get("chronos_csrf"):
            raise ApiError(403, "csrf", "Missing or invalid CSRF token")

    def _dispatch(self) -> None:
        target = self.server.target
        path = self.path.partition("?")[0]
        try:
            body = self._body()
            if path in ("/healthz", "/readyz"):
                return self._reply(200, {"status": "ok"})
            if path == "/__synthetic/restart" and self.command == "POST":
                target.restart()
                return self._reply(200, {"status": "restarted"})
            if path == "/favicon.ico":
                return self._reply(204, None)
            if not path.startswith("/api/"):
                return self._reply(200, self._page())
            if "throttle" in target.faults and next(target.requests) % 5 == 4:
                error = {"error": {"code": "rate_limited", "message": "Too many requests"}}
                return self._reply(429, error, [("Retry-After", "0")])
            stream = re.fullmatch(r"/api/v1/jobs/([^/]+)/stream", path)
            if stream and self.command == "GET":
                return self._stream(stream[1])
            name, values = self._match(path)
            if name == "compare" and "hang_compare" in target.faults:
                time.sleep(self.server.hang_seconds)
            with target.lock:
                if name in ("register", "login"):
                    return self._authenticate(name, body)
                self._check_csrf()
                user = self._user()
                if name == "logout":
                    target.sessions.pop(self._cookies()["chronos_session"], None)
                    return self._reply(204, None)
                endpoint: Callable[..., Result] = getattr(Endpoints(target), name)
                status, payload = endpoint(user=user, body=body, **values)
            self._reply(status, payload)
        except ApiError as error:
            self._error(error)
        except ValidationError:
            self._error(invalid("Validation failed"))
        except (AttributeError, TypeError):
            self._error(invalid("Unexpected request structure"))

    def _page(self) -> bytes:
        text = UI_PAGE.read_text(encoding="utf-8")
        if "broken_ui" in self.server.target.faults:
            for original, defect in UI_DEFECTS:
                text = text.replace(original, defect)
        return text.encode()

    def _match(self, path: str) -> tuple[str, dict[str, str]]:
        for method, pattern, name in ROUTES:
            match = pattern.fullmatch(path)
            if match and method == self.command:
                if name == "compare" and "missing_compare" in self.server.target.faults:
                    break
                return name, {key: unquote(value) for key, value in match.groupdict().items()}
        raise not_found()

    def _authenticate(self, name: str, body: dict[str, Any]) -> None:
        target = self.server.target
        user = target.register(body) if name == "register" else target.login(body)
        token = secrets.token_urlsafe(32)
        target.sessions[token] = user.email
        view = {"user": {"id": user.id, "email": user.email, "username": user.username}}
        self._reply(201 if name == "register" else 200, view, self._session_cookies(token))

    def _stream(self, identifier: str) -> None:
        target = self.server.target
        with target.lock:
            job = Endpoints(target).job(self._user(), identifier)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Connection", "close")
        self.close_connection = True
        self.end_headers()
        while True:
            view = target.job_view(job)
            self.wfile.write(f"event: progress\ndata: {json.dumps(view)}\n\n".encode())
            self.wfile.flush()
            if view["status"] in ("completed", "failed", "cancelled"):
                return
            time.sleep(0.05)

    do_GET = do_POST = do_PATCH = do_DELETE = _dispatch


class SyntheticServer(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, target: SyntheticTarget, port: int = 0, hang_seconds: float = 5.0) -> None:
        super().__init__(("127.0.0.1", port), Handler)
        self.target = target
        self.hang_seconds = hang_seconds

    def handle_error(self, request: Any, client_address: Any) -> None:
        """Clients of negative tests disconnect early; that is expected."""

    @property
    def port(self) -> int:
        return int(self.server_address[1])


@contextlib.contextmanager
def serve(
    faults: frozenset[str] = frozenset(), *, port: int = 0, hang_seconds: float = 5.0
) -> Iterator[SyntheticServer]:
    """Run the stub on a loopback port for the duration of the context."""
    server = SyntheticServer(SyntheticTarget(faults), port, hang_seconds)
    thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05})
    thread.start()
    try:
        yield server
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
        server.target.workers.shutdown(wait=False, cancel_futures=True)
