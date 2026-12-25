"""Declarative, versioned mapping between canonical operations and a target's JSON shapes.

An adapter can rename, nest and rescale documented fields. It cannot compute or supply observed
values, relocate mandated endpoints, or run code, so it cannot hide missing behaviour.
"""

from __future__ import annotations

import hashlib
import json
import re
from collections.abc import Iterator, Mapping
from pathlib import Path
from typing import Annotated, Any, Literal, Self

from pydantic import Field, JsonValue, model_validator

from chronos_evaluator.oracle.model import AllOf, Comparison, OracleModel, Predicate
from chronos_evaluator.paths import ADAPTERS

# Section 16 fixes these endpoints. Adapters may describe their payloads but not move them.
MANDATED_ENDPOINTS: dict[str, tuple[str, str]] = {
    "health": ("GET", "/healthz"),
    "ready": ("GET", "/readyz"),
    "register": ("POST", "/api/v1/auth/register"),
    "login": ("POST", "/api/v1/auth/login"),
    "logout": ("POST", "/api/v1/auth/logout"),
    "me": ("GET", "/api/v1/auth/me"),
    "list_universes": ("GET", "/api/v1/universes"),
    "create_universe": ("POST", "/api/v1/universes"),
    "get_universe": ("GET", "/api/v1/universes/{universe_id}"),
    "update_universe": ("PATCH", "/api/v1/universes/{universe_id}"),
    "delete_universe": ("DELETE", "/api/v1/universes/{universe_id}"),
    "list_timelines": ("GET", "/api/v1/universes/{universe_id}/timelines"),
    "create_timeline": ("POST", "/api/v1/universes/{universe_id}/timelines"),
    "get_timeline": ("GET", "/api/v1/timelines/{timeline_id}"),
    "update_timeline": ("PATCH", "/api/v1/timelines/{timeline_id}"),
    "delete_timeline": ("DELETE", "/api/v1/timelines/{timeline_id}"),
    "fork_timeline": ("POST", "/api/v1/timelines/{timeline_id}/fork"),
    "simulate": ("POST", "/api/v1/timelines/{timeline_id}/simulate"),
    "list_snapshots": ("GET", "/api/v1/timelines/{timeline_id}/snapshots"),
    "get_snapshot": ("GET", "/api/v1/timelines/{timeline_id}/snapshots/{tick}"),
    "list_events": ("GET", "/api/v1/timelines/{timeline_id}/events"),
    "create_event": ("POST", "/api/v1/timelines/{timeline_id}/events"),
    "get_job": ("GET", "/api/v1/jobs/{job_id}"),
    "cancel_job": ("POST", "/api/v1/jobs/{job_id}/cancel"),
    "stream_job": ("GET", "/api/v1/jobs/{job_id}/stream"),
    "compare": ("POST", "/api/v1/compare"),
    "export_universe": ("GET", "/api/v1/universes/{universe_id}/export"),
    "import_universe": ("POST", "/api/v1/universes/import"),
}

# Required capabilities for which the specification names no endpoint.
OPTIONAL_OPERATIONS = frozenset(
    {
        "create_faction",
        "create_relationship",
        "configure_rules",
        "archive_universe",
        "restore_universe",
        "duplicate_universe",
        "share_universe",
        "read_shared_universe",
        "replay_timeline",
    }
)

_MISSING = object()
_OMIT = object()


class AdapterError(ValueError):
    """An invalid adapter or template; always an evaluator-side problem."""


class Returns(OracleModel):
    entity: str
    roots: Annotated[list[str], Field(min_length=1)]
    many: bool = False


class Operation(OracleModel):
    method: Literal["GET", "POST", "PUT", "PATCH", "DELETE"]
    path: Annotated[str, Field(pattern=r"^/")]
    body: JsonValue = None
    returns: Returns | None = None
    documentation: Annotated[
        str, Field(min_length=3, description="Where the target documents this operation")
    ]


class SetupStep(OracleModel):
    operation: str
    each: Literal["factions", "relationships"] | None = None


class CsrfPolicy(OracleModel):
    """Double-submit token expected by the target on state-changing requests."""

    cookie: str
    header: str


class Authentication(OracleModel):
    mode: Literal["cookie", "bearer"] = "cookie"
    token_paths: list[str] = Field(default_factory=list)
    csrf: CsrfPolicy | None = None


class PredicateTemplates(OracleModel):
    comparison: JsonValue
    all: JsonValue
    any: JsonValue


class Adapter(OracleModel):
    adapter_schema_version: Literal["1.0.0"]
    id: Annotated[str, Field(pattern=r"^[a-z0-9][a-z0-9._-]*$")]
    version: Annotated[str, Field(pattern=r"^\d+\.\d+\.\d+$")]
    status: Annotated[
        Literal["default", "verified", "synthetic"],
        Field(
            description="'verified' states that a reviewer checked the mapping against the "
            "target's own documentation, so remaining mismatches are participant failures"
        ),
    ]
    justification: Annotated[str, Field(min_length=20)]
    authentication: Authentication
    setup: Annotated[list[SetupStep], Field(min_length=1)]
    operations: dict[str, Operation]
    entities: dict[str, dict[str, Annotated[list[str], Field(min_length=1)]]]
    enums: dict[str, dict[str, JsonValue]]
    predicate: PredicateTemplates

    @model_validator(mode="after")
    def _integrity(self) -> Self:
        for name, (method, path) in MANDATED_ENDPOINTS.items():
            operation = self.operations.get(name)
            if operation is None:
                raise ValueError(f"mandated operation {name} is missing")
            if (operation.method, operation.path) != (method, path):
                raise ValueError(f"mandated operation {name} must stay at {method} {path}")
        if unknown := set(self.operations) - set(MANDATED_ENDPOINTS) - OPTIONAL_OPERATIONS:
            raise ValueError(f"unknown operations: {sorted(unknown)}")
        for name, operation in self.operations.items():
            if operation.returns and operation.returns.entity not in self.entities:
                raise ValueError(f"{name} returns the unknown entity {operation.returns.entity}")
        for step in self.setup:
            if step.operation not in self.operations:
                raise ValueError(f"setup uses the unmapped operation {step.operation}")
        return self

    @property
    def trusted(self) -> bool:
        """Whether shape mismatches can be attributed to the participant."""
        return self.status != "default"

    # --- Requests --------------------------------------------------------------------------

    def render(self, template: JsonValue, context: Mapping[str, Any]) -> Any:
        value = self._render(template, context)
        return None if value is _OMIT else value

    def _render(self, template: Any, context: Mapping[str, Any]) -> Any:
        if isinstance(template, str):
            return _lookup(context, template[1:]) if template.startswith("$") else template
        if isinstance(template, list):
            rendered = (self._render(item, context) for item in template)
            return [item for item in rendered if item is not _OMIT]
        if not isinstance(template, dict):
            return template
        if any(key.startswith("$") for key in template):
            return self._directive(template, context)
        items = ((key, self._render(value, context)) for key, value in template.items())
        return {key: value for key, value in items if value is not _OMIT}

    def _directive(self, template: dict[str, Any], context: Mapping[str, Any]) -> Any:
        match template:
            case {"$each": source, "as": item, **rest} if not rest:
                values = self._render(source, context)
                return [self._render(item, {**context, **value}) for value in values]
            case {"$optional": value, **rest} if not rest:
                rendered = self._render(value, context)
                return _OMIT if rendered is None else rendered
            case {"$scale": [value, int(factor)], **rest} if not rest:
                return self._render(value, context) * factor
            case {"$map": [value, str(name)], **rest} if not rest:
                rendered = str(self._render(value, context))
                table = self.enums.get(name, {})
                if rendered not in table:
                    raise AdapterError(f"enum {name} does not map {rendered!r}")
                return table[rendered]
            case {"$predicate": value, **rest} if not rest:
                predicate = self._render(value, context)
                return _OMIT if predicate is None else self._predicate(predicate, context)
        raise AdapterError(f"unknown template directive: {sorted(template)}")

    def _predicate(self, predicate: Predicate, context: Mapping[str, Any]) -> Any:
        if isinstance(predicate, Comparison):
            faction = context["faction_index"][predicate.faction]
            fields = {"field": predicate.field, "operator": predicate.operator}
            return self._render(
                self.predicate.comparison,
                {**context, **faction, **fields, "value": predicate.value},
            )
        is_all = isinstance(predicate, AllOf)
        children = predicate.all if isinstance(predicate, AllOf) else predicate.any
        rendered = [self._predicate(child, context) for child in children]
        template = self.predicate.all if is_all else self.predicate.any
        return self._render(template, {**context, "children": rendered})

    # --- Responses -------------------------------------------------------------------------

    def enum(self, name: str, value: Any) -> Any:
        """Canonical value of a response enumeration, or None when it is not mapped."""
        return self.enums.get(name, {}).get(str(value).lower())

    def variations(self, base: Adapter) -> list[str]:
        return [
            f"{name}: {operation.documentation}"
            for name, operation in sorted(self.operations.items())
            if base.operations.get(name) != operation
        ]


def _lookup(context: Mapping[str, Any], path: str) -> Any:
    value: Any = context
    for part in path.split("."):
        if not isinstance(value, Mapping) or part not in value:
            raise AdapterError(f"unknown template variable ${path}")
        value = value[part]
    return value


def pick(data: Any, paths: list[str]) -> Any:
    """First existing dotted path, or the `MISSING` sentinel."""
    for path in paths:
        value = data
        for part in filter(None, path.split(".")):
            value = value.get(part, _MISSING) if isinstance(value, dict) else _MISSING
            if value is _MISSING:
                break
        if value is not _MISSING:
            return value
    return _MISSING


def is_missing(value: Any) -> bool:
    return value is _MISSING


def leaves(data: Any, path: str = "") -> Iterator[tuple[str, Any]]:
    """Every scalar of a JSON document with its lower-case dotted path."""
    if isinstance(data, dict):
        for key, value in data.items():
            yield from leaves(value, f"{path}.{key}".lower().lstrip("."))
    elif isinstance(data, list):
        for index, value in enumerate(data):
            yield from leaves(value, f"{path}.{index}".lstrip("."))
    else:
        yield path, data


def _merge(base: Any, override: Any, path: str = "") -> Any:
    # Operations, bodies and candidate lists are replaced as a unit; only containers merge.
    containers = re.compile(r"^(|operations|entities|enums|entities\.\w+|enums\.\w+)$")
    if isinstance(base, dict) and isinstance(override, dict) and containers.match(path):
        merged = dict(base)
        for key, value in override.items():
            child = f"{path}.{key}".lstrip(".")
            merged[key] = _merge(base[key], value, child) if key in base else value
        return merged
    return override


def _load_document(path: Path, seen: frozenset[Path] = frozenset()) -> dict[str, Any]:
    path = path.resolve()
    if path in seen:
        raise AdapterError(f"cyclic adapter inheritance at {path.name}")
    document = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(document, dict):
        raise AdapterError(f"{path.name} is not a JSON object")
    parent = document.pop("extends", None)
    if parent is None:
        return document
    parent_path = (path.parent / parent).resolve()
    if ADAPTERS.resolve() not in parent_path.parents:
        raise AdapterError("adapters may only extend files inside the adapters directory")
    merged = _merge(_load_document(parent_path, seen | {path}), document)
    assert isinstance(merged, dict)
    return merged


DEFAULT_ADAPTER = ADAPTERS / "default.v1.json"


def load_adapter(path: Path = DEFAULT_ADAPTER) -> Adapter:
    return Adapter.model_validate(_load_document(path))


def adapter_digest(adapter: Adapter) -> str:
    """Digest of the fully resolved adapter, including inherited definitions."""
    document = json.dumps(adapter.model_dump(mode="json"), sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(document.encode()).hexdigest()
