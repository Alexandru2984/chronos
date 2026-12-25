"""Interprets reports of the participant's own tests, produced by an isolated operator run.

The evaluator never executes participant code. The operator runs the suites in a disposable
container and hands over their machine-readable reports.
"""

from __future__ import annotations

import json
import shutil
from collections.abc import Callable, Iterable
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from chronos_evaluator.evidence import file_digest
from chronos_evaluator.results import (
    Attribution,
    CheckResult,
    EvidenceRef,
    Status,
    SuiteResult,
    SuiteState,
)
from chronos_evaluator.rubric import Suite


class ReportError(ValueError):
    """A report that does not follow the documented format of its tool."""


@dataclass(frozen=True)
class Tally:
    passed: int
    failed: int
    skipped: int


def parse_go(text: str) -> Tally:
    """`go test -json ./...` output; a package that fails to build counts as one failure."""
    outcomes: dict[tuple[str, str], str] = {}
    for line in filter(None, text.splitlines()):
        try:
            event = json.loads(line)
        except ValueError:
            continue  # the toolchain interleaves plain build output
        if isinstance(event, dict) and event.get("Action") in ("pass", "fail", "skip"):
            outcomes[event.get("Package", ""), event.get("Test", "")] = event["Action"]
    if not outcomes:
        raise ReportError("no go test events found")
    tests = {key: value for key, value in outcomes.items() if key[1]}
    packages_with_failures = {package for (package, _), v in tests.items() if v == "fail"}
    broken = [
        key
        for key, value in outcomes.items()
        if not key[1] and value == "fail" and key[0] not in packages_with_failures
    ]
    values = list(tests.values())
    return Tally(values.count("pass"), values.count("fail") + len(broken), values.count("skip"))


def parse_vitest(text: str) -> Tally:
    """`vitest run --reporter=json` output."""
    data = _object(text)
    try:
        skipped = int(data.get("numPendingTests", 0)) + int(data.get("numTodoTests", 0))
        return Tally(int(data["numPassedTests"]), int(data["numFailedTests"]), skipped)
    except (KeyError, TypeError) as error:
        raise ReportError("not a Vitest JSON report") from error


def parse_playwright(text: str) -> Tally:
    """`playwright test --reporter=json` output; flaky tests count as failed."""
    data = _object(text)
    try:
        stats = data["stats"]
        failed = int(stats["unexpected"]) + int(stats["flaky"])
        return Tally(int(stats["expected"]), failed, int(stats["skipped"]))
    except (KeyError, TypeError) as error:
        raise ReportError("not a Playwright JSON report") from error


def _object(text: str) -> dict[str, Any]:
    try:
        data = json.loads(text)
    except ValueError as error:
        raise ReportError("not a JSON document") from error
    if not isinstance(data, dict):
        raise ReportError("not a JSON object")
    return data


REPORTS: dict[str, tuple[str, Callable[[str], Tally]]] = {
    "TEST-01.backend-suite": ("go-test.jsonl", parse_go),
    "TEST-03.frontend-suite": ("vitest.json", parse_vitest),
    "TEST-04.e2e-suite": ("playwright.json", parse_playwright),
}


def _evaluate(check_id: str, tally: Tally) -> CheckResult:
    executed = tally.passed + tally.failed
    details = {"passed": tally.passed, "failed": tally.failed, "skipped": tally.skipped}
    message = f"{tally.passed} of {executed} executed tests passed, {tally.skipped} skipped"
    ratio = round(tally.passed / executed, 4) if executed else 0.0
    if ratio in (0.0, 1.0) and (tally.failed or not executed):
        # Rounding must not hide a failure among many tests or invent a pass among many failures.
        ratio = min(max(ratio, 0.0001), 0.9999) if tally.passed else 0.0
    status = {0.0: Status.FAILED, 1.0: Status.PASSED}.get(ratio, Status.PARTIALLY_PASSED)
    return CheckResult(
        check_id=check_id,
        suite=Suite.TEST_EVIDENCE,
        status=status,
        fraction=ratio,
        attribution=None if status is Status.PASSED else Attribution.PARTICIPANT,
        message=message,
        details=details,
    )


def run_test_evidence(source: Path, run_directory: Path, selected: Iterable[str]) -> SuiteResult:
    chosen = set(selected)
    destination = run_directory / "evidence" / "tests"
    results = []
    for check_id, (name, parse) in REPORTS.items():
        if check_id not in chosen:
            continue
        report = source / name
        if not report.is_file():
            results.append(
                CheckResult(
                    check_id=check_id,
                    suite=Suite.TEST_EVIDENCE,
                    status=Status.NOT_TESTED,
                    attribution=Attribution.EVALUATOR,
                    message=f"no {name} was supplied",
                )
            )
            continue
        destination.mkdir(parents=True, exist_ok=True)
        copied = destination / name
        shutil.copyfile(report, copied)
        evidence = EvidenceRef(
            kind="test_report",
            path=copied.relative_to(run_directory).as_posix(),
            sha256=file_digest(copied),
            description=f"Report supplied by the operator as {name}",
        )
        try:
            result = _evaluate(check_id, parse(report.read_text("utf-8", errors="replace")))
        except ReportError as error:
            result = CheckResult(
                check_id=check_id,
                suite=Suite.TEST_EVIDENCE,
                status=Status.INFRASTRUCTURE_ERROR,
                attribution=Attribution.EVALUATOR,
                message=f"{name} cannot be interpreted: {error}",
            )
        results.append(result.model_copy(update={"evidence": [evidence]}))
    return SuiteResult(suite=Suite.TEST_EVIDENCE, state=SuiteState.COMPLETED, results=results)
