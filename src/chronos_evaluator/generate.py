"""Generated, committed artefacts: JSON schemas, reference tables and example documents."""

from __future__ import annotations

import json
from collections.abc import Mapping
from pathlib import Path
from typing import Any

from pydantic import BaseModel

from chronos_evaluator.adapter import Adapter
from chronos_evaluator.examples import example_documents
from chronos_evaluator.fixtures import AmbiguityRegister, SimulationFixture, load_register
from chronos_evaluator.paths import DOCS, EXAMPLES, ROOT, SCHEMAS
from chronos_evaluator.reporting import render_criteria, table
from chronos_evaluator.results import SCHEMA_DOCUMENTS
from chronos_evaluator.rubric import Rubric

# Documents written by people: optional fields may be omitted.
INPUT_DOCUMENTS = {"run-metadata", "manual-review"}
INTERNAL_SCHEMAS: dict[str, type[BaseModel]] = {
    "rubric": Rubric,
    "simulation-fixture": SimulationFixture,
    "ambiguity-register": AmbiguityRegister,
    "adapter": Adapter,
}


def schema(name: str) -> dict[str, Any]:
    """Published JSON Schema (draft 2020-12) of a document type."""
    model = {**SCHEMA_DOCUMENTS, **INTERNAL_SCHEMAS}[name]
    is_input = name in INPUT_DOCUMENTS or name in INTERNAL_SCHEMAS
    generated = model.model_json_schema(mode="validation" if is_input else "serialization")
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": f"urn:chronos-evaluator:schema:v1:{name}",
        **generated,
    }


def _json(document: Any) -> str:
    return json.dumps(document, indent=2, ensure_ascii=False) + "\n"


def _ambiguities() -> str:
    register = load_register()
    rows = []
    for item in register.ambiguities:
        options = "; ".join(f"{o.value} ({o.disposition}): {o.rationale}" for o in item.options)
        references = ", ".join(item.spec_refs)
        rows.append((item.id, references, item.question, options or "-", item.treatment))
    header = ("ID", "Sections", "Question", "Interpretations", "Treatment")
    return (
        "# Specification ambiguities\n\n"
        "Generated from `fixtures/ambiguities.v1.json`. Do not edit; run `chronos-eval generate`."
        "\n\nA result that matches the primary or an accepted interpretation passes. A result that "
        "only matches a `review` interpretation requires manual review. Behaviour the "
        f"specification leaves open is never failed.\n\n{table(header, rows)}\n"
    )


def generated_files(rubric: Rubric) -> Mapping[Path, str]:
    files = {
        SCHEMAS / f"{name}.schema.json": _json(schema(name))
        for name in (*SCHEMA_DOCUMENTS, *INTERNAL_SCHEMAS)
    }
    for name, (_, document) in example_documents(rubric).items():
        files[EXAMPLES / name] = _json(document.model_dump(mode="json"))
    files[DOCS / "rubric-criteria.md"] = render_criteria(rubric)
    files[DOCS / "ambiguities.md"] = _ambiguities()
    return files


def write_generated(rubric: Rubric) -> list[str]:
    files = generated_files(rubric)
    for path, content in files.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    return [path.relative_to(ROOT).as_posix() for path in files]


def outdated_files(rubric: Rubric) -> list[str]:
    """Generated files that are missing, stale or no longer produced."""
    files = generated_files(rubric)
    stale = [
        path
        for path, content in files.items()
        if not path.exists() or path.read_text(encoding="utf-8") != content
    ]
    orphans = [
        path
        for folder in (SCHEMAS, EXAMPLES)
        for path in folder.glob("*.json")
        if path not in files
    ]
    return sorted(path.relative_to(ROOT).as_posix() for path in [*stale, *orphans])
