"""Complete evaluations of the synthetic target and of unavailable targets."""

import pytest
from targets import evaluate, statuses

from chronos_evaluator import evaluation
from chronos_evaluator.evaluation import EvaluationError, load_report, verify_report
from chronos_evaluator.results import Attribution, Status, SuiteState
from chronos_evaluator.rubric import Suite
from chronos_evaluator.synthetic.server import serve

PASSED, FAILED = Status.PASSED, Status.FAILED


def test_a_correct_target_passes_and_its_report_is_self_contained(tmp_path, rubric):
    selected = {
        "SIM-01.tick-2",
        "FUNC-02.create-retrieve",
        "SEC-07.state-survives-restart",
        "PERF-03.snapshot-latency",
        "PERF-04.memory-peak",
        "TEST-01.backend-suite",
    }
    report = evaluate(tmp_path / "run", selected)
    found = {check: statuses(report)[check] for check in selected}
    assert found == {
        **dict.fromkeys(selected, PASSED),
        # Metrics and reports that were not available are never guessed or failed.
        "PERF-04.memory-peak": Status.NOT_TESTED,
        "TEST-01.backend-suite": Status.NOT_TESTED,
    }
    assert not report.score.definitive
    assert report.score.points_lost == 0
    total = report.score.points_awarded + report.score.points_unresolved
    assert total == pytest.approx(100)
    assert "timing.implementation_seconds" in report.missing_data
    # Reading, verifying and rescoring need the document alone.
    stored = load_report(tmp_path / "run")
    assert stored == report
    verify_report(stored, rubric)


def test_scores_are_reproducible(tmp_path):
    selected = {"SIM-01.tick-2", "FUNC-02.create-retrieve", "SEC-01.anonymous-rejected"}
    first, second = (evaluate(tmp_path / name, selected) for name in ("a", "b"))
    assert (first.criteria, first.categories, first.coverage, first.score) == (
        second.criteria,
        second.categories,
        second.coverage,
        second.score,
    )


def test_an_unreachable_target_is_an_infrastructure_error(tmp_path, rubric):
    with serve() as server:
        port = server.port
    selected = [c.id for c in rubric.checks() if c.suite is Suite.FUNCTIONAL]
    report = evaluate(tmp_path / "run", selected, port=port)
    results = [item for item in report.checks if item.check_id in selected]
    assert {item.status for item in results} == {Status.INFRASTRUCTURE_ERROR}
    assert {item.attribution for item in results} == {Attribution.ENVIRONMENT}
    assert report.score.points_lost == 0


def test_a_suite_timeout_keeps_partial_results_and_fails_nothing(tmp_path, rubric):
    selected = [c.id for c in rubric.checks() if c.suite is Suite.FUNCTIONAL]
    report = evaluate(tmp_path / "run", selected, suite_timeout=1.5)
    assert report.suites[0].state == SuiteState.PARTIAL
    found = set(statuses(report).values())
    assert Status.NOT_TESTED in found
    assert FAILED not in found


def test_an_evaluator_crash_is_not_blamed_on_the_target(tmp_path, monkeypatch):
    def crash(*_, **__):
        raise RuntimeError("defect")

    monkeypatch.setattr(evaluation, "run_performance", crash)
    selected = {"PERF-01.read-latency", "FUNC-02.create-retrieve"}
    report = evaluate(tmp_path / "run", selected)
    by_id = {item.check_id: item for item in report.checks}
    assert by_id["PERF-01.read-latency"].status == Status.INFRASTRUCTURE_ERROR
    assert by_id["PERF-01.read-latency"].attribution == Attribution.EVALUATOR
    assert by_id["FUNC-02.create-retrieve"].status == PASSED


def test_an_unverified_adapter_never_fails_a_target(tmp_path):
    selected = {"SIM-01.tick-2", "FUNC-02.create-retrieve", "FUNC-08.compare"}
    report = evaluate(tmp_path / "run", selected, adapter_path=evaluation.DEFAULT_ADAPTER)
    assert FAILED not in {statuses(report)[check] for check in selected}


def test_results_are_never_overwritten(tmp_path):
    (tmp_path / "evaluation.json").write_text("{}", encoding="utf-8")
    with pytest.raises(EvaluationError):
        evaluate(tmp_path, {"FUNC-02.create-retrieve"})
