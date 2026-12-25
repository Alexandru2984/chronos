import json

import pytest

from chronos_evaluator.results import Status
from chronos_evaluator.test_evidence import (
    REPORTS,
    ReportError,
    Tally,
    parse_go,
    parse_playwright,
    parse_vitest,
    run_test_evidence,
)


def go(*events):
    return "\n".join(json.dumps(dict(zip(("Action", "Package", "Test"), e, strict=False)))
                     for e in events)  # fmt: skip


def test_go_reports():
    text = go(("pass", "a", "T1"), ("fail", "a", "T2"), ("skip", "a", "T3"), ("fail", "a"))
    assert parse_go(text) == Tally(1, 1, 1)
    assert parse_go("plain build output\n" + go(("fail", "broken"))) == Tally(0, 1, 0)
    with pytest.raises(ReportError):
        parse_go("ok  \texample\t0.1s")


def test_javascript_reports():
    vitest = {"numPassedTests": 5, "numFailedTests": 1, "numPendingTests": 2}
    assert parse_vitest(json.dumps(vitest)) == Tally(5, 1, 2)
    playwright = {"stats": {"expected": 4, "unexpected": 1, "flaky": 1, "skipped": 0}}
    assert parse_playwright(json.dumps(playwright)) == Tally(4, 2, 0)
    for parse in (parse_vitest, parse_playwright):
        for text in ("", "[]", "{}"):
            with pytest.raises(ReportError):
                parse(text)


def test_reports_are_copied_scored_and_missing_reports_stay_unresolved(tmp_path):
    source, run = tmp_path / "source", tmp_path / "run"
    source.mkdir()
    (source / "go-test.jsonl").write_text(go(("pass", "a", "T1")), encoding="utf-8")
    (source / "vitest.json").write_text("not json", encoding="utf-8")
    results = {r.check_id: r for r in run_test_evidence(source, run, REPORTS).results}
    assert results["TEST-01.backend-suite"].status == Status.PASSED
    evidence = results["TEST-01.backend-suite"].evidence[0]
    assert (run / evidence.path).is_file()
    assert results["TEST-03.frontend-suite"].status not in (Status.PASSED, Status.FAILED)
    assert results["TEST-04.e2e-suite"].status == Status.NOT_TESTED


def test_rounding_never_hides_a_failure(tmp_path):
    passed = [("pass", "a", f"T{index}") for index in range(30_000)]
    (tmp_path / "go-test.jsonl").write_text(go(*passed, ("fail", "a", "X")), encoding="utf-8")
    result = run_test_evidence(tmp_path, tmp_path / "run", ["TEST-01.backend-suite"]).results[0]
    assert (result.status, result.fraction) == (Status.PARTIALLY_PASSED, 0.9999)
