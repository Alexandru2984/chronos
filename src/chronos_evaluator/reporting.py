"""Markdown renderings of evaluation and benchmark reports."""

from __future__ import annotations

from collections.abc import Iterable, Sequence
from typing import Any

from chronos_evaluator.results import (
    UNRESOLVED,
    BenchmarkReport,
    EvaluationReport,
    PerformanceResult,
    Status,
)
from chronos_evaluator.rubric import Rubric, Suite


def _cell(value: Any) -> str:
    if value is None:
        return "unknown"
    if isinstance(value, float):
        return f"{value:g}" if value == round(value, 2) else f"{value:.2f}"
    return str(value).replace("|", "\\|").replace("\n", " ").replace("<", "&lt;")


def table(header: Sequence[str], rows: Iterable[Sequence[Any]]) -> str:
    lines = [f"| {' | '.join(header)} |", f"|{'---|' * len(header)}"]
    lines += [f"| {' | '.join(_cell(value) for value in row)} |" for row in rows]
    return "\n".join(lines)


def _status(status: Status) -> str:
    return status.value.replace("_", " ")


def render_evaluation(report: EvaluationReport) -> str:
    score, run = report.score, report.run
    parts = [f"# Evaluation report: {run.run_id}"]
    if run.synthetic:
        parts.append("> Synthetic data produced by the evaluator. Not a benchmark result.")
    verdict = "Definitive" if score.definitive else "Provisional"
    parts.append(
        f"**{verdict} score: {_cell(score.points_awarded)} / 100** "
        f"(possible range {_cell(score.minimum)} to {_cell(score.maximum)})"
    )
    if score.blocking_reasons:
        parts.append("Not definitive because:\n\n" + _bullets(score.blocking_reasons))
    timing = run.timing
    parts += [
        "## Run",
        table(
            ("Field", "Value"),
            (
                ("Model", run.model_id),
                ("Provider", run.provider),
                ("Agent harness", run.agent_harness),
                ("Implementation commit", run.implementation_commit),
                ("Baseline commit", run.baseline_commit),
                ("Implementation time (s)", timing.implementation_seconds),
                ("Provider waiting time (s)", timing.provider_waiting_seconds),
                ("Total tokens", run.tokens.total_tokens),
                ("Requests", run.request_count),
                ("Evaluator / rubric", f"{report.evaluator_version} / {report.rubric_version}"),
                ("Adapter", report.adapter and f"{report.adapter.id} ({report.adapter.status})"),
                ("Frozen assets", report.freeze_sha256 or "modified"),
            ),
        ),
        "## Categories",
        table(
            ("Category", "Available", "Awarded", "Lost", "Unresolved", "Not applicable"),
            (
                (
                    category.title,
                    category.points_available,
                    category.points_awarded,
                    category.points_lost,
                    category.points_unresolved,
                    category.points_not_applicable,
                )
                for category in report.categories
            ),
        ),
        "## Coverage",
        f"{_cell(report.coverage.points_resolved)} of 100 points are resolved. Checks by status:",
        table(
            ("Status", "Checks"),
            ((_status(s), n) for s, n in report.coverage.checks_by_status.items() if n),
        ),
        "## Criteria",
        table(
            ("Criterion", "Title", "Status", "Awarded", "Available", "Unresolved"),
            (
                (
                    criterion.criterion_id,
                    criterion.title,
                    _status(criterion.status),
                    criterion.points_awarded,
                    criterion.points_available,
                    criterion.points_unresolved,
                )
                for criterion in report.criteria
            ),
        ),
    ]
    groups = (
        ("Failures", {Status.FAILED, Status.PARTIALLY_PASSED}),
        ("Unresolved checks", UNRESOLVED),
    )
    for title, statuses in groups:
        rows = [
            (item.check_id, _status(item.status), item.attribution or "", item.message)
            for item in report.checks
            if item.status in statuses
        ]
        if rows:
            header = ("Check", "Status", "Attribution", "Message")
            parts += [f"## {title}", table(header, rows)]
    for suite in report.suites:
        if isinstance(suite, PerformanceResult) and suite.measurements:
            parts += ["## Performance measurements", _measurements(suite)]
            parts += [f"Warning: {warning}" for warning in suite.environment_warnings]
    if report.overrides:
        parts += [
            "## Overridden automated results",
            table(
                ("Check", "Original status", "Reviewer", "Justification"),
                (
                    (
                        item.check_id,
                        _status(item.original_status),
                        item.reviewer,
                        item.justification,
                    )
                    for item in report.overrides
                ),
            ),
        ]
    if report.missing_data:
        parts += ["## Unavailable metadata", _bullets(report.missing_data)]
    return "\n\n".join(parts) + "\n"


def _bullets(items: Iterable[str]) -> str:
    return "\n".join(f"- {item}" for item in items)


def _measurements(suite: PerformanceResult) -> str:
    return table(
        ("Metric", "Median", "Unit", "Minimum", "Maximum", "Variation", "Samples"),
        (
            (
                item.metric,
                item.value if item.value is not None else f"missing: {item.missing_reason}",
                item.unit,
                "" if item.minimum is None else item.minimum,
                "" if item.maximum is None else item.maximum,
                ""
                if item.coefficient_of_variation is None
                else f"{item.coefficient_of_variation:.1%}",
                item.sample_count,
            )
            for item in suite.measurements
        ),
    )


def render_benchmark(report: BenchmarkReport) -> str:
    board = report.leaderboard
    parts = ["# Chronos benchmark report"]
    if report.synthetic:
        parts.append("> Synthetic data produced by the evaluator. Not a benchmark result.")
    parts.append(f"Ranking status: **{board.ranking_status}**")
    if board.provisional_reasons:
        parts.append("No ranks are published because:\n\n" + _bullets(board.provisional_reasons))
    categories = list(board.entries[0].category_scores) if board.entries else []
    parts += [
        "## Results",
        table(
            ("Rank", "Model", "Runs", "Score", "Range", *categories),
            (
                (
                    entry.rank or "-",
                    entry.model_id,
                    entry.run_count,
                    entry.score,
                    f"{_cell(entry.score_minimum)} to {_cell(entry.score_maximum)}",
                    *entry.category_scores.values(),
                )
                for entry in board.entries
            ),
        ),
        "## Runs",
        table(
            (
                "Model",
                "Run",
                "Awarded",
                "Unresolved",
                "Implementation (s)",
                "Waiting (s)",
                "Tokens",
            ),
            (
                (
                    participant.model_id,
                    run.run_id,
                    run.score.points_awarded,
                    run.score.points_unresolved,
                    run.timing.implementation_seconds,
                    run.timing.provider_waiting_seconds,
                    run.tokens.total_tokens,
                )
                for participant in report.participants
                for run in participant.runs
            ),
        ),
        f"Evaluator {report.evaluator_version}, rubric {report.rubric_version}.",
    ]
    return "\n\n".join(parts) + "\n"


def render_criteria(rubric: Rubric) -> str:
    """Reference table of every criterion and check, generated from the rubric."""
    parts = [
        "# Rubric criteria",
        f"Generated from `scoring/rubric.v1.json`, version {rubric.rubric_version}. "
        "Do not edit; run `chronos-eval generate`.",
    ]
    for category in rubric.categories:
        parts.append(f"## {category.id}: {category.title} ({category.points} points)")
        for criterion in category.criteria:
            references = ", ".join(criterion.spec_refs)
            parts += [
                f"### {criterion.id}: {criterion.title} ({criterion.points} points)",
                f"{criterion.description} Specification sections: {references}. "
                f"Scoring: {criterion.scoring.replace('_', ' ')}. "
                f"Applicability: {criterion.applicability}.",
                table(
                    ("Check", "Requirement", "Suite", "Weight", "Rule", "Evidence"),
                    (
                        (
                            check.id,
                            check.title
                            + (f". {check.guidance}" if check.suite is Suite.MANUAL else ""),
                            check.suite.value,
                            check.weight,
                            _rule(check.rule),
                            ", ".join(check.evidence),
                        )
                        for check in criterion.checks
                    ),
                ),
            ]
    return "\n\n".join(parts) + "\n"


def _rule(rule: Any) -> str:
    if rule.type == "proportional":
        return f"proportional: {rule.items}"
    if rule.type == "threshold_bands":
        sign = "≤" if rule.better == "lower" else "≥"
        bands = "; ".join(f"{sign} {b.limit:g} {rule.unit}: {b.fraction:g}" for b in rule.bands)
        return f"{bands}; otherwise 0"
    return "binary"
