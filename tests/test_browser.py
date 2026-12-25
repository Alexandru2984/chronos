"""The Playwright workflows themselves are exercised by `chronos-eval self-test`."""

import json
import re

from chronos_evaluator import browser
from chronos_evaluator.outcomes import ParticipantFailure
from chronos_evaluator.paths import E2E
from chronos_evaluator.results import Status, SuiteState
from chronos_evaluator.rubric import Suite

CHECKS = ["UI-01.create-universe", "UI-05.no-overflow"]


def test_every_browser_check_is_implemented(rubric):
    text = "".join(path.read_text(encoding="utf-8") for path in (E2E / "tests").glob("*.ts"))
    implemented = re.findall(r"^check\('([^']+)'", text, re.M)
    assert sorted(implemented) == sorted(
        check.id for check in rubric.checks() if check.suite is Suite.BROWSER
    )


def test_the_default_map_describes_every_control_and_page():
    ui_map = json.loads(browser.DEFAULT_UI_MAP.read_text(encoding="utf-8"))
    paths = [*(E2E / "tests").glob("*.ts"), E2E / "src" / "ui.ts"]
    text = "".join(path.read_text(encoding="utf-8") for path in paths)
    used = set(re.findall(r"\.(?:find|has|click|fill|fillOptional|submit)\('(\w+)'", text))
    assert used <= set(ui_map["elements"])
    assert set(re.findall(r"\.open\('(\w+)'", text)) <= set(ui_map["pages"])
    opened = {s["open"] for steps in ui_map["pages"].values() for s in steps if "open" in s}
    assert opened <= set(ui_map["elements"])
    for candidates in ui_map["elements"].values():
        for candidate in candidates:
            re.compile(candidate.get("name", ""))


def run(rubric, tmp_path, open_account):
    return browser.run_browser(
        rubric, CHECKS, open_account, identity="x", run_directory=tmp_path, timeout=5
    )


def test_a_missing_installation_is_not_a_participant_failure(rubric, tmp_path, monkeypatch):
    monkeypatch.setattr(browser, "PLAYWRIGHT", tmp_path / "missing")
    result = run(rubric, tmp_path, lambda: None)
    assert result.state == SuiteState.NOT_RUN
    assert {item.status for item in result.results} == {Status.NOT_TESTED}


def test_an_unprepared_scenario_blocks_the_checks(rubric, tmp_path, monkeypatch):
    def fail():
        raise ParticipantFailure("registration returned 500")

    monkeypatch.setattr(browser, "PLAYWRIGHT", tmp_path)
    result = run(rubric, tmp_path, fail)
    assert {item.status for item in result.results} == {Status.BLOCKED}
    assert not (tmp_path / "raw").exists()
