import json

import pytest

from chronos_evaluator import cli, freeze
from chronos_evaluator.cli import (
    EXIT_INVALID,
    EXIT_OK,
    EXIT_TARGET_REJECTED,
    EXIT_USAGE,
    main,
)
from chronos_evaluator.paths import EXAMPLES, FREEZE_MANIFEST, RUBRIC, WORKLOAD

DEFINITIVE = str(EXAMPLES / "evaluation-definitive.json")
PROVISIONAL = str(EXAMPLES / "evaluation-provisional.json")


def test_help_and_version(capsys):
    for option in ("--help", "--version"):
        with pytest.raises(SystemExit) as stopped:
            main([option])
        assert stopped.value.code == 0
    assert "exit codes" in capsys.readouterr().out


def test_validation_commands(capsys):
    assert main(["validate-rubric"]) == EXIT_OK
    assert "100 points" in capsys.readouterr().out
    assert main(["validate-fixtures"]) == EXIT_OK
    assert main(["validate-result", DEFINITIVE]) == EXIT_OK
    assert main(["generate", "--check"]) == EXIT_OK


def test_an_invalid_rubric_is_rejected(tmp_path, capsys):
    rubric = json.loads(RUBRIC.read_text(encoding="utf-8"))
    rubric["categories"][0]["points"] += 1
    path = tmp_path / "rubric.json"
    path.write_text(json.dumps(rubric), encoding="utf-8")
    assert main(["validate-rubric", "--rubric", str(path)]) == EXIT_INVALID
    assert capsys.readouterr().err


def test_an_invalid_report_is_rejected(tmp_path):
    report = json.loads((EXAMPLES / "evaluation-definitive.json").read_text(encoding="utf-8"))
    del report["score"]
    path = tmp_path / "evaluation.json"
    path.write_text(json.dumps(report), encoding="utf-8")
    assert main(["validate-result", str(path)]) == EXIT_INVALID
    assert main(["report", str(path)]) == EXIT_INVALID
    path.write_text("{", encoding="utf-8")
    assert main(["validate-result", str(path)]) == EXIT_INVALID


def test_checks_can_be_selected(capsys):
    assert main(["list-tests", "--category", "SIM", "--suite", "functional", "--json"]) == 0
    checks = json.loads(capsys.readouterr().out)
    assert checks
    assert all(item["id"].startswith("SIM-") for item in checks)
    assert main(["list-tests", "--check", "SIM-99.unknown"]) == EXIT_USAGE


@pytest.mark.parametrize(
    ("arguments", "code"),
    [
        (["--target", "https://chronos.micutu.com", "--run-id", "a"], EXIT_TARGET_REJECTED),
        (["--target", "http://127.0.0.1:21001", "--run-id", "a"], EXIT_TARGET_REJECTED),
        (["--target", "http://127.0.0.1:443", "--run-id", "a"], EXIT_TARGET_REJECTED),
        (["--source", "/nonexistent", "--run-id", "a", "--model-id", "m"], EXIT_USAGE),
        (["--source", ".", "--run-id", "a"], EXIT_USAGE),
        (["--source", ".", "--fault", "volatile"], EXIT_USAGE),
    ],
)
def test_unsafe_or_incomplete_requests_are_refused(arguments, code, monkeypatch):
    def never(*_):
        raise AssertionError("the evaluation must not start")

    monkeypatch.setattr(cli, "Evaluator", never)
    assert main(["evaluate", *arguments]) == code


def test_participants_require_frozen_assets(tmp_path, monkeypatch, source):
    arguments = ["evaluate", "--source", str(source), "--run-id", "a", "--model-id", "m"]
    arguments += ["--output", str(tmp_path / "run"), "--suite", "static"]
    monkeypatch.setattr(cli, "frozen_digest", lambda: None)
    monkeypatch.setattr("chronos_evaluator.evaluation.frozen_digest", lambda: None)
    assert main(arguments) == EXIT_USAGE
    assert main([*arguments, "--allow-unfrozen"]) == EXIT_OK
    report = json.loads((tmp_path / "run" / "evaluation.json").read_text(encoding="utf-8"))
    assert not report["score"]["definitive"]
    assert any("frozen" in reason for reason in report["score"]["blocking_reasons"])
    passed = [c for c in report["checks"] if c["status"] == "passed"]
    assert len(passed) == 26


def test_metadata_must_match_the_requested_run(tmp_path, source):
    path = tmp_path / "run.json"
    arguments = ["evaluate", "--source", str(source), "--run-metadata", str(path)]
    path.write_text(json.dumps({"run_id": "a", "model_id": "m"}), encoding="utf-8")
    assert main([*arguments, "--run-id", "b"]) == EXIT_USAGE
    text = json.dumps({"run_id": "a", "model_id": "m", "synthetic": True})
    path.write_text(text, encoding="utf-8")
    assert main(arguments) == EXIT_USAGE


def test_reports_are_rendered_and_aggregated(tmp_path, capsys):
    assert main(["report", DEFINITIVE]) == EXIT_OK
    assert "Definitive score" in capsys.readouterr().out
    output = tmp_path / "benchmark"
    assert main(["aggregate", DEFINITIVE, PROVISIONAL, "--output", str(output)]) == EXIT_OK
    benchmark = str(output / "benchmark.json")
    assert main(["validate-result", benchmark, "--schema", "benchmark-report"]) == EXIT_OK
    assert main(["report", benchmark]) == EXIT_OK
    assert "No ranks are published" in capsys.readouterr().out


def test_the_review_workflow(tmp_path):
    template = tmp_path / "review.json"
    assert main(["review-template", PROVISIONAL, "--output", str(template)]) == EXIT_OK
    reviewed = tmp_path / "reviewed.json"
    arguments = ["review", PROVISIONAL, "--review", str(template), "--output", str(reviewed)]
    # An unfilled template is not a review.
    assert main(arguments) == EXIT_INVALID
    document = json.loads(template.read_text(encoding="utf-8"))
    document |= {"reviewer": "reviewer-1", "reviewed_at": "2026-01-01T00:00:00Z"}
    for entry in document["entries"]:
        entry |= {
            "status": "partially_passed",
            "fraction": 0.5,
            "justification": "Synthetic justification of the reviewer.",
            "evidence": [{"kind": "reviewer_note", "description": "note"}],
        }
    template.write_text(json.dumps(document), encoding="utf-8")
    assert main(arguments) == EXIT_OK
    assert main(["validate-result", str(reviewed)]) == EXIT_OK
    assert main(arguments) == EXIT_USAGE  # reviewed reports are never overwritten


def test_the_manifest_detects_changes(tmp_path):
    path = tmp_path / "freeze.json"
    assert freeze.compare_manifest(path) == ["the freeze manifest does not exist"]
    digest = freeze.write_manifest(path)
    assert freeze.compare_manifest(path) == []
    assert freeze.write_manifest(path) == digest
    document = json.loads(path.read_text(encoding="utf-8"))
    name = WORKLOAD.relative_to(cli.ROOT).as_posix()
    document["files"][name] = "0" * 64
    document["files"]["fixtures/removed.json"] = "0" * 64
    path.write_text(json.dumps(document), encoding="utf-8")
    assert freeze.compare_manifest(path) == ["fixtures/removed.json", name]


def test_the_manifest_covers_scoring_relevant_assets():
    files = freeze.frozen_files()
    for name in (
        "specification/PROMPT.md",
        "scoring/rubric.v1.json",
        "performance/workload.v1.json",
        "functional/test_simulation.py",
        "e2e/tests/workflows.spec.ts",
        "src/chronos_evaluator/scoring.py",
        "src/chronos_evaluator/oracle/engine.py",
    ):
        assert name in files
    assert FREEZE_MANIFEST.relative_to(cli.ROOT).as_posix() not in files
    assert not any("synthetic/" in name for name in files)
