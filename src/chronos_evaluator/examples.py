"""Deterministic synthetic documents for dashboard development.

Names, scores and measurements are invented and every document is marked as synthetic.
"""

from __future__ import annotations

import hashlib
from datetime import UTC, datetime, timedelta
from typing import Any

from pydantic import BaseModel

from chronos_evaluator import EVALUATOR_VERSION
from chronos_evaluator.aggregation import aggregate, baseline_commit
from chronos_evaluator.evaluation import missing_data, rescore
from chronos_evaluator.evidence import file_digest
from chronos_evaluator.paths import RUBRIC, SPECIFICATION
from chronos_evaluator.performance import missing, summarise
from chronos_evaluator.results import (
    AdapterInfo,
    Attribution,
    BrowserIssue,
    BrowserResult,
    CheckResult,
    EnvironmentMetadata,
    EvaluationReport,
    EvidenceRef,
    HostLoad,
    ManualReview,
    Measurement,
    PerformanceResult,
    ProviderInterruption,
    ReviewEntry,
    RunMetadata,
    RunTiming,
    ScreenshotMetadata,
    Status,
    SuiteResult,
    SuiteState,
    TokenUsage,
)
from chronos_evaluator.rubric import Check, Proportional, Rubric, Suite, ThresholdBands
from chronos_evaluator.scoring import complete_results, score
from chronos_evaluator.suites import suite_model

EPOCH = datetime(2026, 1, 15, 12, 0, tzinfo=UTC)


def _digest(text: str) -> str:
    return hashlib.sha256(text.encode()).hexdigest()


def _draw(*parts: str) -> float:
    """Reproducible pseudo-random number in [0, 1) without any random state."""
    return int(_digest("/".join(parts))[:12], 16) / 16**12


def example_run(name: str, attempt: int, *, complete: bool) -> RunMetadata:
    start = EPOCH + timedelta(days=attempt)
    known: dict[str, Any] = {}
    if complete:
        implementation = 5400.0 + 600 * attempt
        known = {
            "timing": RunTiming(
                started_at=start,
                finished_at=start + timedelta(seconds=implementation + 900),
                wall_clock_seconds=implementation + 900,
                implementation_seconds=implementation,
                provider_waiting_seconds=900,
            ),
            "tokens": TokenUsage(
                input_tokens=4_200_000, output_tokens=310_000, total_tokens=4_510_000
            ),
            "request_count": 840,
            "failed_request_count": 6,
            "attempt_count": 1,
            "interruptions": [
                ProviderInterruption(kind="rate_limit", duration_seconds=900, started_at=start)
            ],
            "implementation_commit": _digest(f"{name}/{attempt}")[:40],
        }
    return RunMetadata(
        run_id=f"example-{name}-{attempt}",
        model_id=f"synthetic/{name}",
        model_slug=name,
        provider="synthetic",
        agent_harness="example-harness",
        wave="example",
        attempt=attempt,
        baseline_commit=baseline_commit(),
        prompt_sha256=file_digest(SPECIFICATION / "PROMPT.md"),
        synthetic=True,
        **known,
    )


def _environment() -> EnvironmentMetadata:
    load = HostLoad(load_1m=0.8, load_5m=0.7, load_15m=0.6, memory_available_mib=48_000)
    return EnvironmentMetadata(
        captured_at=EPOCH,
        operating_system="Example Linux",
        kernel="0.0.0-example",
        architecture="x86_64",
        cpu_count=10,
        memory_total_mib=61_440,
        python_version="3.14.0",
        node_version="v24.0.0",
        docker_version=None,
        load_before=load,
        load_after=load,
    )


def _evidence(check: Check) -> list[EvidenceRef]:
    if check.suite is Suite.BROWSER:
        path = "screenshots/desktop-1440x900/dashboard.png"
        return [EvidenceRef(kind="screenshot", path=path, sha256=_digest(path), description="View")]
    if check.suite in (Suite.FUNCTIONAL, Suite.INTEGRATION, Suite.SECURITY):
        path = f"evidence/http/{check.id}.jsonl"
        text = f"Redacted HTTP exchanges recorded for {check.id}"
        return [
            EvidenceRef(kind="http_exchange", path=path, sha256=_digest(path), description=text)
        ]
    return [EvidenceRef(kind=check.evidence[0].value, description="Synthetic example")]


def _measurement(rule: ThresholdBands, quality: float, name: str) -> Measurement:
    best = rule.bands[0].limit
    factor = 2.2 - 1.6 * quality if rule.better == "lower" else 0.3 + quality
    values = [best * factor * (0.97 + 0.03 * index) for index in range(3)]
    if rule.metric == "backend_memory_peak_mib" and quality < 0.5:
        return missing(rule.metric, rule.unit, f"no container access for {name}")
    return summarise(rule.metric, rule.unit, values, 300)


def _result(check: Check, name: str, quality: float, resolved: float) -> CheckResult | None:
    """None leaves the check without evidence, as in an incomplete evaluation."""
    if check.suite is Suite.MANUAL or _draw(name, check.id, "coverage") >= resolved:
        return None
    draw = _draw(name, check.id)
    status, fraction = (Status.PASSED, 1.0) if draw < quality else (Status.FAILED, 0.0)
    if status is Status.FAILED and isinstance(check.rule, Proportional):
        status, fraction = Status.PARTIALLY_PASSED, 0.5
    return CheckResult(
        check_id=check.id,
        suite=check.suite,
        status=status,
        fraction=fraction,
        attribution=None if status is Status.PASSED else Attribution.PARTICIPANT,
        message="Observed behaviour matches" if fraction == 1 else "Synthetic example of a defect",
        evidence=_evidence(check),
        duration_ms=round(20 + 400 * draw, 3),
    )


def _review(rubric: Rubric, run: RunMetadata, quality: float) -> ManualReview:
    steps = (0.0, 0.25, 0.5, 0.75, 1.0)
    entries = []
    for check in rubric.checks():
        if check.suite is not Suite.MANUAL:
            continue
        rating = steps[min(4, int(_draw(run.run_id, check.id) * 2 + quality * 3))]
        status = {0.0: Status.FAILED, 1.0: Status.PASSED}.get(rating, Status.PARTIALLY_PASSED)
        entries.append(
            ReviewEntry(
                check_id=check.id,
                status=status,
                fraction=rating,
                justification="Synthetic example of a reviewer justification.",
                evidence=[EvidenceRef(kind="reviewer_note", description="internal/example.go:42")],
            )
        )
    return ManualReview(
        run_id=run.run_id,
        reviewer="reviewer-1",
        reviewed_at=EPOCH + timedelta(days=30),
        rubric_version=rubric.rubric_version,
        entries=entries,
    )


def example_evaluation(
    rubric: Rubric, name: str, attempt: int, quality: float, *, complete: bool
) -> EvaluationReport:
    run = example_run(name, attempt, complete=complete)
    resolved = 1.01 if complete else 0.75
    suites: list[SuiteResult] = []
    for suite in Suite:
        if suite is Suite.MANUAL:
            continue
        checks = [check for check in rubric.checks() if check.suite is suite]
        found = [_result(check, run.run_id, quality, resolved) for check in checks]
        state = SuiteState.COMPLETED if complete else SuiteState.PARTIAL
        fields: dict[str, Any] = {
            "suite": suite,
            "state": state,
            "started_at": EPOCH,
            "duration_seconds": 42.0,
            "results": [item for item in found if item is not None],
        }
        if suite is Suite.PERFORMANCE:
            rules = [check.rule for check in checks if isinstance(check.rule, ThresholdBands)]
            measurements = [_measurement(rule, quality, name) for rule in rules]
            by_metric = {item.metric: item for item in measurements}
            fields["results"] = [_performance_check(check, by_metric) for check in checks]
            fields |= {"measurements": measurements, "workload_version": "1.0.0"}
            suites.append(PerformanceResult(**fields))
        elif suite is Suite.BROWSER:
            suites.append(BrowserResult(**fields, **_browser_fields()))
        else:
            suites.append(suite_model(suite)(**fields))
    results = [result for suite in suites for result in suite.results]
    card = score(rubric, complete_results(rubric, results))
    report = EvaluationReport(
        evaluation_id=f"{run.run_id}-20260115T120000Z",
        evaluator_version=EVALUATOR_VERSION,
        rubric_version=rubric.rubric_version,
        rubric_sha256=file_digest(RUBRIC),
        freeze_sha256=None,
        started_at=EPOCH,
        finished_at=EPOCH + timedelta(minutes=20),
        evaluation_duration_seconds=1200,
        run=run,
        environment=_environment(),
        adapter=AdapterInfo(
            id="synthetic-example", version="1.0.0", status="synthetic", sha256=_digest("adapter")
        ),
        selected_checks=[check.id for check in rubric.checks()],
        suites=suites,
        checks=card.checks,
        criteria=card.criteria,
        categories=card.categories,
        coverage=card.coverage,
        score=card.score,
        missing_data=missing_data(run),
    )
    reviews = [_review(rubric, run, quality)] if complete else []
    if complete and report.coverage.checks_by_status[Status.NOT_TESTED]:
        # Unavailable measurements are resolved explicitly by the reviewer.
        reviews[0].entries += [
            ReviewEntry(
                check_id=item.check_id,
                status=Status.NOT_APPLICABLE,
                justification="Synthetic example: the metric was unavailable for this run.",
                evidence=[EvidenceRef(kind="reviewer_note", description="Synthetic example")],
            )
            for item in report.checks
            if item.status is Status.NOT_TESTED
        ]
    return rescore(report, rubric, reviews)


def _performance_check(check: Check, measurements: dict[str, Measurement]) -> CheckResult:
    assert isinstance(check.rule, ThresholdBands)
    value = measurements[check.rule.metric].value
    fields: dict[str, Any] = {"check_id": check.id, "suite": Suite.PERFORMANCE}
    if value is None:
        return CheckResult(**fields, status=Status.NOT_TESTED, message="measurement unavailable")
    fraction = check.rule.fraction_for(value)
    status = {0.0: Status.FAILED, 1.0: Status.PASSED}.get(fraction, Status.PARTIALLY_PASSED)
    message = f"{check.rule.metric} = {value} {check.rule.unit}"
    return CheckResult(**fields, status=status, fraction=fraction, message=message)


def _browser_fields() -> dict[str, Any]:
    sizes = {
        "desktop-1440x900": (1440, 900),
        "laptop-1280x800": (1280, 800),
        "mobile-390x844": (390, 844),
    }
    return {
        "browser": "chromium (example)",
        "ui_map_sha256": _digest("ui-map"),
        "screenshots": [
            ScreenshotMetadata.model_validate(
                {
                    "path": f"screenshots/{viewport}/dashboard.png",
                    "sha256": _digest(viewport),
                    "page": "dashboard",
                    "viewport": viewport,
                    "width": width,
                    "height": height,
                }
            )
            for viewport, (width, height) in sizes.items()
        ],
        "issues": [
            BrowserIssue(kind="console_error", page="/", message="Synthetic example of an error")
        ],
    }


def example_documents(rubric: Rubric) -> dict[str, tuple[str, BaseModel]]:
    """File name to (schema name, document)."""
    alpha = [
        example_evaluation(rubric, "alpha", attempt, quality, complete=True)
        for attempt, quality in ((1, 0.93), (2, 0.88))
    ]
    beta = example_evaluation(rubric, "beta", 1, 0.7, complete=True)
    gamma = example_evaluation(rubric, "gamma", 1, 0.45, complete=False)
    generated_at = EPOCH + timedelta(days=31)
    suites = {suite.suite: suite for suite in alpha[0].suites}
    definitive = aggregate([*alpha, beta], rubric, generated_at)
    return {
        "run-metadata.json": ("run-metadata", alpha[0].run),
        "environment-metadata.json": ("environment-metadata", alpha[0].environment),
        "functional-result.json": ("functional-result", suites[Suite.FUNCTIONAL]),
        "integration-result.json": ("integration-result", suites[Suite.INTEGRATION]),
        "security-result.json": ("security-result", suites[Suite.SECURITY]),
        "browser-result.json": ("browser-result", suites[Suite.BROWSER]),
        "performance-result.json": ("performance-result", suites[Suite.PERFORMANCE]),
        "manual-review.json": ("manual-review", alpha[0].manual_reviews[0]),
        "coverage.json": ("coverage", gamma.coverage),
        "evaluation-definitive.json": ("evaluation-report", alpha[0]),
        "evaluation-provisional.json": ("evaluation-report", gamma),
        "participant-aggregate.json": ("participant-aggregate", definitive.participants[0]),
        "leaderboard-entry.json": ("leaderboard-entry", definitive.leaderboard.entries[0]),
        "benchmark-definitive.json": ("benchmark-report", definitive),
        "benchmark-provisional.json": (
            "benchmark-report",
            aggregate([*alpha, beta, gamma], rubric, generated_at),
        ),
    }
