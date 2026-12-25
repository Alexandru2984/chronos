"""Browser checks must fail for a defective interface and only for a known one."""

import json

import pytest
from targets import evaluate, statuses

from chronos_evaluator import browser
from chronos_evaluator.browser import DEFAULT_UI_MAP
from chronos_evaluator.results import Status

pytestmark = pytest.mark.browser
PASSED, FAILED = Status.PASSED, Status.FAILED


@pytest.fixture
def short_waits(monkeypatch):
    """Absent controls are expected here, and the synthetic target answers immediately."""
    monkeypatch.setattr(browser, "ACTION_TIMEOUT_MS", 2000)


def test_a_defective_interface_fails_the_browser_checks(tmp_path, short_waits):
    expected = {
        "UI-01.create-universe": FAILED,
        "UI-02.timeline-graph": PASSED,
        "UI-04.clean-console": FAILED,
        "UI-05.no-overflow": FAILED,
        "UI-06.labelled-controls": Status.PARTIALLY_PASSED,
    }
    report = evaluate(tmp_path / "run", expected, faults=["broken_ui"])
    results = {item.check_id: item for item in report.checks}
    assert {check: results[check].status for check in expected} == expected
    assert "not persisted" in results["UI-01.create-universe"].message
    failures = [e.path for e in results["UI-01.create-universe"].evidence if e.path]
    assert (tmp_path / "run" / "screenshots/failures/UI-01.create-universe.png").is_file()
    assert "screenshots/failures/UI-01.create-universe.png" in failures


def test_an_unknown_interface_is_not_tested_rather_than_failed(tmp_path, short_waits):
    """The first check looks for a control that the page does not have."""
    ui_map = json.loads(DEFAULT_UI_MAP.read_text(encoding="utf-8"))
    ui_map["elements"]["addFaction"] = [{"text": "a control that does not exist"}]
    check = "UI-01.manage-factions"
    for status, expected in (("default", Status.NOT_TESTED), ("verified", FAILED)):
        path = tmp_path / f"{status}.json"
        path.write_text(json.dumps({**ui_map, "status": status}), encoding="utf-8")
        report = evaluate(tmp_path / f"run-{status}", {check}, ui_map=path)
        assert statuses(report)[check] == expected
