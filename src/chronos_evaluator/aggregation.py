"""Combines evaluation reports into participant aggregates and a leaderboard."""

from __future__ import annotations

import statistics
from collections import Counter, defaultdict
from collections.abc import Iterable
from datetime import datetime

from chronos_evaluator import EVALUATOR_VERSION
from chronos_evaluator.evaluation import verify_report
from chronos_evaluator.evidence import file_digest
from chronos_evaluator.paths import RUBRIC, SPECIFICATION
from chronos_evaluator.results import (
    BenchmarkReport,
    EvaluationReport,
    Leaderboard,
    LeaderboardEntry,
    ParticipantAggregate,
    RunSummary,
    ScoreStatistics,
)
from chronos_evaluator.rubric import Rubric


class AggregationError(ValueError):
    """Reports that cannot be compared with each other."""


def baseline_commit() -> str:
    return (SPECIFICATION / "baseline.commit").read_text(encoding="ascii").strip()


def _mean(values: Iterable[float]) -> float:
    return round(statistics.fmean(values), 4)


def _summary(report: EvaluationReport) -> RunSummary:
    return RunSummary(
        run_id=report.run.run_id,
        evaluation_id=report.evaluation_id,
        attempt=report.run.attempt,
        implementation_commit=report.run.implementation_commit,
        score=report.score,
        categories=report.categories,
        resolved_ratio=report.coverage.resolved_ratio,
        timing=report.run.timing,
        tokens=report.run.tokens,
        request_count=report.run.request_count,
        missing_data=report.missing_data,
    )


def _participant(reports: list[EvaluationReport]) -> ParticipantAggregate:
    ordered = sorted(reports, key=lambda report: (report.run.attempt or 0, report.run.run_id))
    first = ordered[0].run
    awarded = [report.score.points_awarded for report in ordered]
    return ParticipantAggregate(
        model_id=first.model_id,
        provider=first.provider,
        agent_harness=first.agent_harness,
        wave=first.wave,
        synthetic=first.synthetic,
        runs=[_summary(report) for report in ordered],
        awarded=ScoreStatistics(
            mean=_mean(awarded),
            minimum=min(awarded),
            maximum=max(awarded),
            standard_deviation=round(statistics.stdev(awarded), 4) if len(awarded) > 1 else None,
        ),
        bound_minimum=_mean(report.score.minimum for report in ordered),
        bound_maximum=_mean(report.score.maximum for report in ordered),
        definitive=all(report.score.definitive for report in ordered),
    )


def _comparability(reports: list[EvaluationReport]) -> list[str]:
    """Reasons why runs may not have been performed under identical conditions."""
    if reports[0].run.synthetic:
        return []
    baseline = baseline_commit()
    prompt = file_digest(SPECIFICATION / "PROMPT.md")
    reasons = []
    for run in (report.run for report in reports):
        for label, value, expected in (
            ("baseline commit", run.baseline_commit, baseline),
            ("prompt checksum", run.prompt_sha256, prompt),
        ):
            if value is None:
                reasons.append(f"{run.run_id}: the {label} is unknown")
            elif value != expected:
                reasons.append(f"{run.run_id}: the {label} differs from the benchmark")
    return reasons


def _leaderboard(participants: list[ParticipantAggregate], reasons: list[str]) -> Leaderboard:
    pending = [item.model_id for item in participants if not item.definitive]
    if pending:
        reasons = [*reasons, f"unresolved evaluation criteria: {', '.join(sorted(pending))}"]
    definitive = not reasons
    ordered = sorted(
        participants,
        key=lambda item: (
            -item.awarded.mean if definitive else 0.0,
            item.model_id,
            item.agent_harness or "",
        ),
    )
    entries = []
    for item in ordered:
        # Standard competition ranking: equal scores share a rank and the next rank is skipped.
        better = sum(other.awarded.mean > item.awarded.mean for other in participants)
        entries.append(
            LeaderboardEntry(
                rank=better + 1 if definitive else None,
                model_id=item.model_id,
                provider=item.provider,
                agent_harness=item.agent_harness,
                run_count=len(item.runs),
                score=item.awarded.mean,
                score_minimum=item.bound_minimum,
                score_maximum=item.bound_maximum,
                category_scores={
                    category.category_id: _mean(
                        run.categories[index].points_awarded for run in item.runs
                    )
                    for index, category in enumerate(item.runs[0].categories)
                },
                definitive=item.definitive,
            )
        )
    return Leaderboard(
        ranking_status="definitive" if definitive else "provisional",
        provisional_reasons=reasons,
        entries=entries,
    )


def aggregate(
    reports: list[EvaluationReport], rubric: Rubric, generated_at: datetime
) -> BenchmarkReport:
    if not reports:
        raise AggregationError("no evaluation reports were supplied")
    for report in reports:
        verify_report(report, rubric)
        if report.evaluator_version != EVALUATOR_VERSION:
            raise AggregationError(
                f"{report.evaluation_id} was produced by evaluator {report.evaluator_version}"
            )
    counts = Counter(report.run.run_id for report in reports)
    if duplicates := sorted(run_id for run_id, count in counts.items() if count > 1):
        raise AggregationError(f"runs evaluated more than once: {', '.join(duplicates)}")
    synthetic = {report.run.synthetic for report in reports}
    if len(synthetic) > 1:
        raise AggregationError("synthetic and participant reports cannot be combined")

    groups: dict[tuple[str, str], list[EvaluationReport]] = defaultdict(list)
    for report in reports:
        groups[report.run.model_id, report.run.agent_harness or ""].append(report)
    participants = [_participant(groups[key]) for key in sorted(groups)]

    def common(values: set[str | None]) -> str | None:
        return next(iter(values)) if len(values) == 1 else None

    return BenchmarkReport(
        generated_at=generated_at,
        evaluator_version=EVALUATOR_VERSION,
        rubric_version=rubric.rubric_version,
        rubric_sha256=file_digest(RUBRIC),
        baseline_commit=common({report.run.baseline_commit for report in reports}),
        prompt_sha256=common({report.run.prompt_sha256 for report in reports}),
        synthetic=synthetic.pop(),
        participants=participants,
        leaderboard=_leaderboard(participants, _comparability(reports)),
    )
