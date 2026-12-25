import copy
import json

import jsonschema
import pytest
from pydantic import ValidationError

from chronos_evaluator.adapter import load_adapter
from chronos_evaluator.examples import example_documents
from chronos_evaluator.generate import INTERNAL_SCHEMAS, outdated_files, schema
from chronos_evaluator.paths import ADAPTERS, AMBIGUITIES, EXAMPLES, RUBRIC, SIMULATION_FIXTURES
from chronos_evaluator.results import SCHEMA_DOCUMENTS, CheckResult, Measurement, RunMetadata


def validator(name):
    return jsonschema.Draft202012Validator(schema(name))


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def test_committed_schemas_examples_and_tables_are_current(rubric):
    assert outdated_files(rubric) == []


@pytest.mark.parametrize("name", [*SCHEMA_DOCUMENTS, *INTERNAL_SCHEMAS])
def test_schemas_are_valid(name):
    jsonschema.Draft202012Validator.check_schema(schema(name))


def test_examples_follow_the_published_schemas(rubric):
    documents = example_documents(rubric)
    for file, (name, model) in documents.items():
        stored = load(EXAMPLES / file)
        assert list(validator(name).iter_errors(stored)) == [], file
        assert type(model).model_validate(stored) == model
    embedded = {"check-result", "criterion-result", "screenshot-metadata"}
    assert {name for name, _ in documents.values()} | embedded == set(SCHEMA_DOCUMENTS)


def test_every_example_run_is_marked_as_synthetic():
    for path in EXAMPLES.glob("*.json"):
        document = load(path)
        run = document.get("run", document)
        if "synthetic" in run:
            assert run["synthetic"] is True, path.name


def test_versioned_assets_follow_their_schemas():
    assert list(validator("rubric").iter_errors(load(RUBRIC))) == []
    assert list(validator("ambiguity-register").iter_errors(load(AMBIGUITIES))) == []
    for path in SIMULATION_FIXTURES.glob("*.json"):
        assert list(validator("simulation-fixture").iter_errors(load(path))) == [], path.name
    adapter = load_adapter(ADAPTERS / "default.v1.json").model_dump(mode="json", by_alias=True)
    assert list(validator("adapter").iter_errors(adapter)) == []


@pytest.mark.parametrize(
    "damage",
    [
        lambda d: d.pop("score"),
        lambda d: d.pop("rubric_version"),
        lambda d: d.update(schema_version="9.0.0"),
        lambda d: d.update(unexpected=1),
        lambda d: d["checks"][0].update(status="excellent"),
        lambda d: d["checks"][0].update(fraction=1.5),
        lambda d: d["run"].update(run_id="../escape"),
        lambda d: d["run"].update(prompt_sha256="short"),
        lambda d: d["suites"][0].update(state="great"),
    ],
)
def test_invalid_reports_are_rejected(damage):
    document = load(EXAMPLES / "evaluation-definitive.json")
    damaged = copy.deepcopy(document)
    damage(damaged)
    assert list(validator("evaluation-report").iter_errors(damaged))
    with pytest.raises(ValidationError):
        SCHEMA_DOCUMENTS["evaluation-report"].model_validate(damaged)


def test_contradictory_values_are_rejected():
    base = {"check_id": "SIM-01.tick-1", "suite": "functional", "message": "x"}
    for fields in (
        {"status": "passed", "fraction": 0.5},
        {"status": "failed", "fraction": 1},
        {"status": "partially_passed", "fraction": 1},
        {"status": "not_tested", "fraction": 0},
    ):
        with pytest.raises(ValidationError):
            CheckResult.model_validate({**base, **fields})
    with pytest.raises(ValidationError):
        Measurement(metric="m", unit="ms", value=None, repetitions=[])
    for path in ("/etc/passwd", "../secret", "a/../../b"):
        evidence = [{"kind": "log", "path": path, "description": "x"}]
        with pytest.raises(ValidationError):
            CheckResult.model_validate({**base, "status": "not_tested", "evidence": evidence})


def test_waiting_time_must_fit_into_the_wall_clock_time():
    timing = {
        "wall_clock_seconds": 100,
        "implementation_seconds": 80,
        "provider_waiting_seconds": 50,
    }
    with pytest.raises(ValidationError):
        RunMetadata.model_validate({"run_id": "a", "model_id": "b", "timing": timing})
