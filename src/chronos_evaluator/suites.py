"""Runs the pytest based live-target suites in bounded subprocesses."""

from __future__ import annotations

import os
import subprocess
import sys
import time
from datetime import UTC, datetime

from chronos_evaluator.paths import ROOT
from chronos_evaluator.results import (
    CheckResult,
    FunctionalResult,
    IntegrationResult,
    SecurityResult,
    SuiteResult,
    SuiteState,
)
from chronos_evaluator.rubric import Suite
from chronos_evaluator.session import SessionConfig

_MODELS: dict[Suite, type[SuiteResult]] = {
    Suite.FUNCTIONAL: FunctionalResult,
    Suite.INTEGRATION: IntegrationResult,
    Suite.SECURITY: SecurityResult,
}
PYTEST_SUITES = tuple(_MODELS)

# pytest exit codes that mean "all collected tests ran".
_COMPLETED = {0, 1}


def suite_model(suite: Suite) -> type[SuiteResult]:
    return _MODELS.get(suite, SuiteResult)


def run_pytest_suite(session: SessionConfig, timeout: float) -> SuiteResult:
    """Run one suite; results survive a crash or timeout because they are streamed."""
    raw = session.results_path.parent
    raw.mkdir(parents=True, exist_ok=True)
    configuration = raw / f"{session.suite.value}-session.json"
    configuration.write_text(session.model_dump_json(indent=2), encoding="utf-8")
    environment = {key: value for key, value in os.environ.items() if key != "PYTEST_ADDOPTS"}
    environment["PYTEST_DISABLE_PLUGIN_AUTOLOAD"] = "1"
    command = [
        sys.executable,
        "-m",
        "pytest",
        str(ROOT / session.suite.value),
        *("-c", str(ROOT / "pyproject.toml"), "-o", "addopts="),
        *("-p", "chronos_evaluator.pytest_plugin", "-p", "no:cacheprovider"),
        *("--import-mode=importlib", "--tb=no", "-q", "--strict-markers"),
        *("--chronos-session", str(configuration)),
    ]
    started_at, started = datetime.now(UTC), time.monotonic()
    state, message = SuiteState.COMPLETED, None
    with (raw / f"{session.suite.value}.log").open("w", encoding="utf-8") as log:
        try:
            completed = subprocess.run(
                command,
                stdout=log,
                stderr=subprocess.STDOUT,
                timeout=timeout,
                env=environment,
                cwd=ROOT,
                check=False,
            )
        except subprocess.TimeoutExpired:
            state = SuiteState.PARTIAL
            message = f"stopped after the suite limit of {timeout:.0f} s"
        else:
            if completed.returncode not in _COMPLETED:
                state = SuiteState.INFRASTRUCTURE_ERROR
                message = f"pytest exited with status {completed.returncode}"
    results = []
    if session.results_path.exists():
        lines = session.results_path.read_text(encoding="utf-8").splitlines()
        results = [CheckResult.model_validate_json(line) for line in lines]
    return suite_model(session.suite)(
        suite=session.suite,
        state=state,
        message=message,
        started_at=started_at,
        duration_seconds=round(time.monotonic() - started, 3),
        results=results,
    )
