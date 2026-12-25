"""Orchestrates one evaluation and assembles its self-contained report."""

from __future__ import annotations

import json
from collections.abc import Callable, Iterable
from dataclasses import dataclass, field
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

import httpx
from pydantic import BaseModel

from chronos_evaluator import EVALUATOR_VERSION
from chronos_evaluator.adapter import DEFAULT_ADAPTER, adapter_digest, load_adapter
from chronos_evaluator.browser import DEFAULT_UI_MAP, run_browser
from chronos_evaluator.client import Api
from chronos_evaluator.environment import capture_environment, host_load
from chronos_evaluator.evidence import EvidenceRecorder, file_digest
from chronos_evaluator.freeze import frozen_digest
from chronos_evaluator.lab import Lab, open_lab, synthetic_account
from chronos_evaluator.lifecycle import Deployment
from chronos_evaluator.logs import LOGGER, add_log_file, log
from chronos_evaluator.paths import RUBRIC, WORKLOAD
from chronos_evaluator.performance import run_performance
from chronos_evaluator.results import (
    AdapterInfo,
    Attribution,
    CheckResult,
    EvaluationReport,
    ManualReview,
    PerformanceResult,
    RunMetadata,
    Status,
    SuiteResult,
    SuiteState,
)
from chronos_evaluator.rubric import Rubric, Suite, load_rubric
from chronos_evaluator.scoring import Scorecard, apply_reviews, score
from chronos_evaluator.session import LifecycleConfig, SessionConfig
from chronos_evaluator.static_analysis import run_static_analysis
from chronos_evaluator.suites import run_pytest_suite, suite_model
from chronos_evaluator.target import Target
from chronos_evaluator.test_evidence import run_test_evidence

REPORT_NAME = "evaluation.json"

# Performance runs first so that every participant is measured on the same, empty database.
LIVE_SUITES = (
    Suite.PERFORMANCE,
    Suite.FUNCTIONAL,
    Suite.SECURITY,
    Suite.BROWSER,
    Suite.INTEGRATION,
)


class EvaluationError(ValueError):
    """An evaluation that cannot be started or a report that is inconsistent."""


@dataclass(frozen=True)
class EvaluationRequest:
    run: RunMetadata
    output: Path
    selected: frozenset[str]
    target: Target | None = None
    adapter_path: Path = DEFAULT_ADAPTER
    ui_map: Path = DEFAULT_UI_MAP
    workload: Path = WORKLOAD
    source: Path | None = None
    test_evidence: Path | None = None
    lifecycle: LifecycleConfig = field(default_factory=LifecycleConfig)
    request_timeout: float = 15
    job_timeout: float = 120
    suite_timeout: float = 1800


def missing_data(run: RunMetadata) -> list[str]:
    """Dotted paths of metadata without a known value; nothing is ever estimated."""

    def visit(model: BaseModel, prefix: str) -> Iterable[str]:
        for name in type(model).model_fields:
            value = getattr(model, name)
            if value is None:
                yield f"{prefix}{name}"
            elif isinstance(value, BaseModel):
                yield from visit(value, f"{prefix}{name}.")

    return sorted(visit(run, ""))


def score_blockers(
    freeze_sha256: str | None, suites: Iterable[SuiteResult], synthetic: bool
) -> list[str]:
    """Reasons beyond coverage that prevent a definitive score."""
    if synthetic:
        return []
    blockers = []
    if freeze_sha256 is None:
        blockers.append("evaluation assets differ from the frozen manifest")
    for suite in suites:
        if isinstance(suite, PerformanceResult) and suite.workload_sha256 not in (
            None,
            file_digest(WORKLOAD),
        ):
            blockers.append("performance was measured with a non-standard workload")
    return blockers


class Evaluator:
    def __init__(self, request: EvaluationRequest) -> None:
        self.request = request
        self.rubric = load_rubric()
        self.started_at = datetime.now(UTC)
        self.evaluation_id = f"{request.run.run_id}-{self.started_at:%Y%m%dT%H%M%SZ}"
        self.adapter = load_adapter(request.adapter_path)

    def _selected(self, suite: Suite) -> list[str]:
        return [
            check.id
            for check in self.rubric.checks()
            if check.suite is suite and check.id in self.request.selected
        ]

    def _uniform(
        self,
        suite: Suite,
        state: SuiteState,
        status: Status,
        message: str,
        attribution: Attribution = Attribution.EVALUATOR,
    ) -> SuiteResult:
        """The same unresolved result for every selected check of a suite."""
        return suite_model(suite)(
            suite=suite,
            state=state,
            message=message,
            results=[
                CheckResult(
                    check_id=check,
                    suite=suite,
                    status=status,
                    attribution=attribution,
                    message=message,
                )
                for check in self._selected(suite)
            ],
        )

    def _complete(self, result: SuiteResult) -> SuiteResult:
        """Account for selected checks that an interrupted or defective suite did not report."""
        reported = {item.check_id for item in result.results}
        absent = [check for check in self._selected(result.suite) if check not in reported]
        if not absent:
            return result
        reason = result.message or "the suite produced no result for this check"
        crashed = result.state is SuiteState.INFRASTRUCTURE_ERROR
        extra = [
            CheckResult(
                check_id=check,
                suite=result.suite,
                status=Status.INFRASTRUCTURE_ERROR if crashed else Status.NOT_TESTED,
                attribution=Attribution.EVALUATOR,
                message=reason,
            )
            for check in absent
        ]
        return result.model_copy(update={"results": [*result.results, *extra]})

    # --- Live suites -----------------------------------------------------------------------

    def _reachable(self, target: Target) -> str | None:
        try:
            httpx.get(
                f"{target.base_url}/healthz", timeout=self.request.request_timeout, trust_env=False
            )
        except httpx.TransportError as error:
            return f"the target {target.authority} is unreachable: {type(error).__name__}"
        return None

    def _account(self, target: Target, suite: Suite) -> Callable[[], Lab]:
        def create() -> Lab:
            recorder = EvidenceRecorder(self.request.output)
            recorder.begin(f"session-{suite.value}")
            api = Api(target.base_url, self.adapter, recorder, timeout=self.request.request_timeout)
            account = synthetic_account(f"{self.evaluation_id}/{suite.value}", suite.value)
            return open_lab(api, account, job_timeout=self.request.job_timeout)

        return create

    def _run_live(self, suite: Suite, target: Target, cpu_count: int) -> SuiteResult:
        request = self.request
        selected = self._selected(suite)
        if suite is Suite.PERFORMANCE:
            return run_performance(
                self.rubric,
                selected,
                self._account(target, suite),
                Deployment(request.lifecycle, target.base_url),
                request.workload,
                request.output,
                cpu_count,
            )
        if suite is Suite.BROWSER:
            return run_browser(
                self.rubric,
                selected,
                self._account(target, suite),
                identity=f"{self.evaluation_id}/{suite.value}",
                run_directory=request.output,
                ui_map=request.ui_map,
                timeout=request.suite_timeout,
            )
        session = SessionConfig(
            evaluation_id=self.evaluation_id,
            suite=suite,
            base_url=target.base_url,
            adapter_path=request.adapter_path.resolve(),
            run_directory=request.output.resolve(),
            selected_checks=selected,
            request_timeout=request.request_timeout,
            job_timeout=request.job_timeout,
            lifecycle=request.lifecycle,
        )
        return run_pytest_suite(session, request.suite_timeout)

    def _guarded(self, suite: Suite, target: Target, cpu_count: int) -> SuiteResult:
        """A defect of the evaluator must neither blame the target nor lose other suites."""
        try:
            return self._run_live(suite, target, cpu_count)
        except Exception as error:
            LOGGER.exception("suite_crashed", extra={"fields": {"suite": suite.value}})
            state, status = SuiteState.INFRASTRUCTURE_ERROR, Status.INFRASTRUCTURE_ERROR
            message = f"evaluator error {type(error).__name__}: {error}"
            return self._uniform(suite, state, status, message)

    def _live_results(self, cpu_count: int) -> list[SuiteResult]:
        target = self.request.target
        results = []
        for suite in LIVE_SUITES:
            if not self._selected(suite):
                continue
            if target is None:
                message = "no target was evaluated"
                results.append(self._uniform(suite, SuiteState.NOT_RUN, Status.NOT_TESTED, message))
                continue
            # Checked before every suite: a crash must not be mistaken for missing features.
            if failure := self._reachable(target):
                state, status = SuiteState.INFRASTRUCTURE_ERROR, Status.INFRASTRUCTURE_ERROR
                results.append(
                    self._uniform(suite, state, status, failure, Attribution.ENVIRONMENT)
                )
                log("suite_skipped", suite=suite.value, reason=failure)
                continue
            log("suite_started", suite=suite.value, checks=len(self._selected(suite)))
            result = self._complete(self._guarded(suite, target, cpu_count))
            results.append(result)
            log(
                "suite_finished",
                suite=suite.value,
                state=result.state.value,
                duration_seconds=result.duration_seconds,
                passed=sum(item.status is Status.PASSED for item in result.results),
                total=len(result.results),
            )
        return results

    def _offline_results(self) -> list[SuiteResult]:
        request = self.request
        runners: tuple[tuple[Suite, Path | None, Callable[[Path], SuiteResult], str], ...] = (
            (
                Suite.STATIC,
                request.source,
                lambda path: run_static_analysis(path, request.selected),
                "no source directory was supplied",
            ),
            (
                Suite.TEST_EVIDENCE,
                request.test_evidence,
                lambda path: run_test_evidence(path, request.output, request.selected),
                "no reports of the participant's tests were supplied",
            ),
        )
        results = []
        for suite, path, run, message in runners:
            if not self._selected(suite):
                continue
            if path is None:
                state, status = SuiteState.NOT_RUN, Status.NOT_TESTED
                results.append(self._uniform(suite, state, status, message))
            else:
                results.append(self._complete(run(path)))
                log("suite_finished", suite=suite.value, total=len(results[-1].results))
        return results

    # --- Assembly --------------------------------------------------------------------------

    def run(self) -> EvaluationReport:
        output = self.request.output
        if output.exists() and any(output.iterdir()):
            raise EvaluationError(f"{output} already contains results; choose another --output")
        output.mkdir(parents=True, exist_ok=True)
        handler = add_log_file(output / "evaluator.log.jsonl")
        try:
            return self._run(output)
        finally:
            LOGGER.removeHandler(handler)
            handler.close()

    def _run(self, output: Path) -> EvaluationReport:
        run = self.request.run
        log("evaluation_started", evaluation_id=self.evaluation_id, run_id=run.run_id)
        environment = capture_environment()
        suites = [*self._offline_results(), *self._live_results(environment.cpu_count)]
        environment = environment.model_copy(update={"load_after": host_load()})
        freeze = frozen_digest()
        blockers = score_blockers(freeze, suites, run.synthetic)
        card = score(self.rubric, _results(suites), blockers)
        finished_at = datetime.now(UTC)
        base = load_adapter()
        report = EvaluationReport(
            evaluation_id=self.evaluation_id,
            evaluator_version=EVALUATOR_VERSION,
            rubric_version=self.rubric.rubric_version,
            rubric_sha256=file_digest(RUBRIC),
            freeze_sha256=freeze,
            started_at=self.started_at,
            finished_at=finished_at,
            evaluation_duration_seconds=round((finished_at - self.started_at).total_seconds(), 3),
            run=run,
            environment=environment,
            adapter=AdapterInfo(
                id=self.adapter.id,
                version=self.adapter.version,
                status=self.adapter.status,
                sha256=adapter_digest(self.adapter),
                documented_variations=self.adapter.variations(base),
            )
            if self.request.target
            else None,
            selected_checks=[c.id for c in self.rubric.checks() if c.id in self.request.selected],
            suites=suites,
            missing_data=missing_data(run),
            **_scorecard_fields(card),
        )
        write_document(output / REPORT_NAME, report)
        log(
            "evaluation_finished",
            evaluation_id=self.evaluation_id,
            points_awarded=report.score.points_awarded,
            points_unresolved=report.score.points_unresolved,
            definitive=report.score.definitive,
        )
        return report


def _results(suites: Iterable[SuiteResult]) -> list[CheckResult]:
    return [result for suite in suites for result in suite.results]


def _scorecard_fields(card: Scorecard) -> dict[str, Any]:
    return {
        "checks": card.checks,
        "criteria": card.criteria,
        "categories": card.categories,
        "coverage": card.coverage,
        "score": card.score,
    }


def write_document(path: Path, document: BaseModel) -> None:
    """Write atomically so that readers never observe a partial document."""
    temporary = path.with_suffix(path.suffix + ".tmp")
    text = json.dumps(document.model_dump(mode="json"), indent=2, ensure_ascii=False)
    temporary.write_text(text + "\n", encoding="utf-8")
    temporary.replace(path)


def rescore(
    report: EvaluationReport, rubric: Rubric, reviews: list[ManualReview]
) -> EvaluationReport:
    """Recompute every derived field from the raw suite results and the given reviews."""
    if report.rubric_version != rubric.rubric_version:
        raise EvaluationError(f"the report uses rubric {report.rubric_version}")
    if report.rubric_sha256 != file_digest(RUBRIC):
        raise EvaluationError("the report was produced with different rubric content")
    checks, overrides = apply_reviews(rubric, _results(report.suites), reviews, report.run.run_id)
    blockers = score_blockers(report.freeze_sha256, report.suites, report.run.synthetic)
    card = score(rubric, checks, blockers)
    fields = {**_scorecard_fields(card), "manual_reviews": reviews, "overrides": overrides}
    return report.model_copy(update=fields)


def verify_report(report: EvaluationReport, rubric: Rubric) -> None:
    """Reject reports whose scores do not follow from their own evidence."""
    expected = rescore(report, rubric, report.manual_reviews)
    names = ("checks", "criteria", "categories", "coverage", "score", "overrides")
    changed = [name for name in names if getattr(report, name) != getattr(expected, name)]
    if changed:
        raise EvaluationError(f"{report.evaluation_id}: inconsistent {', '.join(changed)}")


def load_report(path: Path) -> EvaluationReport:
    if path.is_dir():
        path = path / REPORT_NAME
    return EvaluationReport.model_validate_json(path.read_text(encoding="utf-8"))


__all__ = [
    "EvaluationError",
    "EvaluationRequest",
    "Evaluator",
    "load_report",
    "missing_data",
    "rescore",
    "verify_report",
    "write_document",
]
