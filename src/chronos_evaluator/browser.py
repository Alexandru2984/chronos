"""Seeds synthetic data and runs the Playwright suite with a single worker."""

from __future__ import annotations

import json
import os
import subprocess
import time
from collections.abc import Callable, Iterable
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from chronos_evaluator.evidence import file_digest
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import Lab, synthetic_account
from chronos_evaluator.outcomes import Outcome
from chronos_evaluator.paths import E2E
from chronos_evaluator.results import (
    Attribution,
    BrowserIssue,
    BrowserResult,
    CheckResult,
    EvidenceRef,
    ScreenshotMetadata,
    Status,
    SuiteState,
)
from chronos_evaluator.rubric import Rubric, Suite

DEFAULT_UI_MAP = E2E / "ui-maps" / "default.v1.json"
PLAYWRIGHT = E2E / "node_modules" / ".bin" / "playwright"
ACTION_TIMEOUT_MS = 5_000
CHECK_TIMEOUT_MS = 90_000


def _seed(lab: Lab, identity: str) -> dict[str, Any]:
    """A universe with history, events and a branch, created through the API."""
    universe = lab.create_universe(load_fixtures()["composite"].definition, "Observatory")
    lab.advance(universe.root_id, 20)
    branch_name = "Alternate Future"
    branch = lab.api.record(
        "fork_timeline",
        timeline_id=universe.root_id,
        tick=10,
        name=branch_name,
        description="Synthetic branch",
    )
    lab.advance(str(branch["id"]), 5)
    inspected = lab.observe(universe, universe.root_id, 7)
    newcomer = synthetic_account(identity, "newcomer")
    lab.api.recorder.redactor.register(newcomer.password)
    headers = {"Accept": "application/json"}
    if lab.api.token:
        headers["Authorization"] = f"Bearer {lab.api.token}"
    if cookies := "; ".join(f"{name}={value}" for name, value in lab.api.cookies.items()):
        headers["Cookie"] = cookies
    return {
        "apiHeaders": headers,
        "account": vars(lab.account),
        "newAccount": vars(newcomer),
        "universe": {
            "id": universe.id,
            "name": universe.name,
            "rootId": universe.root_id,
            "branchName": branch_name,
            "currentTick": 20,
            "inspectedTick": 7,
            "inspectedPopulation": inspected.factions["Borealis"]["population"],
            "universesPath": lab.api.path("list_universes"),
            "universePath": lab.api.path("get_universe", universe_id=universe.id),
            "timelinesPath": lab.api.path("list_timelines", universe_id=universe.id),
            "timelinePath": lab.api.path("get_timeline", timeline_id=universe.root_id),
            "currentTickPaths": lab.api.adapter.entities["timeline"]["current_tick"],
        },
    }


def _unavailable(
    checks: list[str], state: SuiteState, status: Status, message: str
) -> BrowserResult:
    attribution = (
        Attribution.EVALUATOR if status is not Status.BLOCKED else Attribution.UNDETERMINED
    )
    return BrowserResult(
        state=state,
        message=message,
        results=[
            CheckResult(
                check_id=check,
                suite=Suite.BROWSER,
                status=status,
                attribution=attribution,
                message=message,
            )
            for check in checks
        ],
    )


def _interpret(line: dict[str, Any], run_directory: Path) -> tuple[CheckResult, BrowserResult]:
    screenshots = [ScreenshotMetadata.model_validate(item) for item in line["screenshots"]]
    evidence = [
        EvidenceRef(
            kind="screenshot",
            path=item.path,
            sha256=item.sha256,
            description=f"{item.page} at {item.viewport}",
        )
        for item in screenshots
    ]
    if failure := line["details"].pop("failure_screenshot", None):
        evidence.append(
            EvidenceRef(
                kind="screenshot",
                path=failure,
                sha256=file_digest(run_directory / failure),
                description="Page at the time of the failure",
            )
        )
    issues = [BrowserIssue.model_validate(item) for item in line["issues"]]
    evidence.append(
        EvidenceRef(kind="screenshot", path="raw/browser.jsonl", description="Browser observations")
    )
    result = CheckResult(
        check_id=line["check_id"],
        suite=Suite.BROWSER,
        status=line["status"],
        fraction=line["fraction"],
        attribution=line["attribution"],
        message=line["message"],
        details=line["details"],
        evidence=evidence,
        duration_ms=line["duration_ms"],
    )
    partial = BrowserResult(
        state=SuiteState.COMPLETED,
        browser=line["browser"],
        screenshots=screenshots,
        issues=issues,
        results=[],
    )
    return result, partial


def run_browser(
    rubric: Rubric,
    selected: Iterable[str],
    open_account: Callable[[], Lab],
    *,
    identity: str,
    run_directory: Path,
    ui_map: Path = DEFAULT_UI_MAP,
    timeout: float,
) -> BrowserResult:
    chosen = set(selected)
    checks = [c.id for c in rubric.checks() if c.suite is Suite.BROWSER and c.id in chosen]
    if not PLAYWRIGHT.exists():
        return _unavailable(
            checks,
            SuiteState.NOT_RUN,
            Status.NOT_TESTED,
            "Playwright is not installed; run `npm ci` in e2e/",
        )
    try:
        lab = open_account()
        seeded = _seed(lab, identity)
    except (Outcome, AssertionError) as error:
        reason = f"the scenario for the browser could not be prepared: {error}"
        return _unavailable(checks, SuiteState.NOT_RUN, Status.BLOCKED, reason)

    raw = run_directory / "raw"
    raw.mkdir(parents=True, exist_ok=True)
    output = raw / "browser.jsonl"
    output.unlink(missing_ok=True)
    session = raw / "browser-session.json"
    session.touch(mode=0o600)
    session.write_text(
        json.dumps(
            {
                "baseUrl": lab.api.base_url,
                "runDirectory": str(run_directory),
                "uiMapPath": str(ui_map.resolve()),
                "selectedChecks": checks,
                "actionTimeoutMs": ACTION_TIMEOUT_MS,
                "checkTimeoutMs": CHECK_TIMEOUT_MS,
                **seeded,
            }
        ),
        encoding="utf-8",
    )
    started_at, started = datetime.now(UTC), time.monotonic()
    state = SuiteState.COMPLETED
    message: str | None = None
    try:
        with (raw / "browser.log").open("w", encoding="utf-8") as log:
            completed = subprocess.run(
                [str(PLAYWRIGHT), "test", "--workers=1"],
                cwd=E2E,
                env={**os.environ, "CHRONOS_E2E_SESSION": str(session), "CI": "1"},
                stdout=log,
                stderr=subprocess.STDOUT,
                timeout=timeout,
                check=False,
            )
        if completed.returncode:
            state = SuiteState.INFRASTRUCTURE_ERROR
            message = f"Playwright exited with status {completed.returncode}; see raw/browser.log"
    except subprocess.TimeoutExpired:
        state, message = SuiteState.PARTIAL, f"stopped after the suite limit of {timeout:.0f} s"
    finally:
        # The session holds live credentials and is not evidence.
        session.unlink(missing_ok=True)

    results: list[CheckResult] = []
    merged = BrowserResult(state=state, message=message, results=[])
    lines = output.read_text(encoding="utf-8").splitlines() if output.exists() else []
    for line in lines:
        result, partial = _interpret(json.loads(line), run_directory)
        results.append(result)
        merged.browser = partial.browser
        known = {item.path for item in merged.screenshots}
        merged.screenshots += [item for item in partial.screenshots if item.path not in known]
        merged.issues += partial.issues
    return merged.model_copy(
        update={
            "results": results,
            "started_at": started_at,
            "ui_map_sha256": file_digest(ui_map),
            "duration_seconds": round(time.monotonic() - started, 3),
        }
    )
