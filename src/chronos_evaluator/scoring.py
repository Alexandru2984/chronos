"""Deterministic scoring of check results against the rubric.

All arithmetic uses exact fractions. Points of unresolved or inapplicable checks are reported
in their own buckets and never redistributed to other checks or criteria.
"""

from __future__ import annotations

from collections.abc import Iterable, Mapping
from dataclasses import dataclass
from fractions import Fraction

from chronos_evaluator.results import (
    UNRESOLVED,
    AppliedOverride,
    CategoryScore,
    CheckResult,
    Coverage,
    CriterionResult,
    ManualReview,
    Score,
    Status,
)
from chronos_evaluator.rubric import TOTAL_POINTS, Check, Criterion, Rubric, Suite

# The most severe unresolved status names a criterion that is not fully resolved.
_UNRESOLVED_PRECEDENCE = (
    Status.INFRASTRUCTURE_ERROR,
    Status.BLOCKED,
    Status.REQUIRES_MANUAL_REVIEW,
    Status.NOT_TESTED,
)


class ScoringError(ValueError):
    """Results or reviews that contradict the rubric."""


@dataclass(frozen=True)
class Scorecard:
    checks: list[CheckResult]
    criteria: list[CriterionResult]
    categories: list[CategoryScore]
    coverage: Coverage
    score: Score


@dataclass
class _Buckets:
    awarded: Fraction = Fraction(0)
    lost: Fraction = Fraction(0)
    unresolved: Fraction = Fraction(0)
    not_applicable: Fraction = Fraction(0)

    def add(self, other: _Buckets) -> None:
        self.awarded += other.awarded
        self.lost += other.lost
        self.unresolved += other.unresolved
        self.not_applicable += other.not_applicable

    def fields(self) -> dict[str, float]:
        return {
            "points_awarded": _points(self.awarded),
            "points_lost": _points(self.lost),
            "points_unresolved": _points(self.unresolved),
            "points_not_applicable": _points(self.not_applicable),
        }


def _points(value: Fraction) -> float:
    return float(round(value, 4))


def _exact(value: float) -> Fraction:
    # Decimal text of the JSON value, so 0.1 scores as 1/10 instead of its binary expansion.
    return Fraction(repr(value))


def missing_result(check: Check, message: str = "No result was produced") -> CheckResult:
    status = Status.REQUIRES_MANUAL_REVIEW if check.suite is Suite.MANUAL else Status.NOT_TESTED
    text = "Pending manual review" if check.suite is Suite.MANUAL else message
    return CheckResult(check_id=check.id, suite=check.suite, status=status, message=text)


def complete_results(rubric: Rubric, results: Iterable[CheckResult]) -> list[CheckResult]:
    """Exactly one result per rubric check, in rubric order."""
    index = rubric.check_index()
    by_id: dict[str, CheckResult] = {}
    for result in results:
        check = index.get(result.check_id)
        if check is None:
            raise ScoringError(f"unknown check {result.check_id}")
        if check.suite is not result.suite:
            raise ScoringError(f"{result.check_id} belongs to {check.suite}, not {result.suite}")
        if result.check_id in by_id:
            raise ScoringError(f"duplicate result for {result.check_id}")
        by_id[result.check_id] = result
    return [by_id.get(check.id) or missing_result(check) for check in index.values()]


def apply_reviews(
    rubric: Rubric, results: Iterable[CheckResult], reviews: Iterable[ManualReview], run_id: str
) -> tuple[list[CheckResult], list[AppliedOverride]]:
    """Resolve pending checks with reviewer decisions, recording every replaced result."""
    effective = {r.check_id: r for r in complete_results(rubric, results)}
    overrides: list[AppliedOverride] = []
    seen: set[str] = set()
    for review in reviews:
        if review.run_id != run_id:
            raise ScoringError(f"review for run {review.run_id} applied to run {run_id}")
        if review.rubric_version != rubric.rubric_version:
            raise ScoringError(f"review uses rubric {review.rubric_version}")
        for entry in review.entries:
            current = effective.get(entry.check_id)
            if current is None:
                raise ScoringError(f"review of unknown check {entry.check_id}")
            if entry.check_id in seen:
                raise ScoringError(f"conflicting review entries for {entry.check_id}")
            seen.add(entry.check_id)
            if current.status not in UNRESOLVED and not entry.overrides_automated:
                raise ScoringError(
                    f"{entry.check_id} already has an automated result; set overrides_automated"
                )
            fraction = {Status.PASSED: 1.0, Status.FAILED: 0.0}.get(entry.status, entry.fraction)
            if current.suite is not Suite.MANUAL:
                overrides.append(
                    AppliedOverride(
                        check_id=entry.check_id,
                        reviewer=review.reviewer,
                        justification=entry.justification,
                        original_status=current.status,
                        original_fraction=current.fraction,
                        original_message=current.message,
                    )
                )
            effective[entry.check_id] = CheckResult(
                check_id=entry.check_id,
                suite=current.suite,
                status=entry.status,
                fraction=fraction,
                message=f"Manual review by {review.reviewer}: {entry.justification}",
                evidence=entry.evidence,
            )
    return list(effective.values()), overrides


def _score_criterion(
    category_id: str, criterion: Criterion, results: Mapping[str, CheckResult]
) -> tuple[CriterionResult, _Buckets]:
    total_weight = sum(check.weight for check in criterion.checks)
    buckets = _Buckets()
    checks = [(check, results[check.id]) for check in criterion.checks]
    for check, result in checks:
        share = Fraction(criterion.points * check.weight, total_weight)
        if result.status in UNRESOLVED:
            buckets.unresolved += share
        elif result.status is Status.NOT_APPLICABLE:
            buckets.not_applicable += share
        else:
            fraction = _exact(result.fraction or 0.0)
            buckets.awarded += share * fraction
            buckets.lost += share * (1 - fraction)

    points = Fraction(criterion.points)
    if criterion.scoring == "all_or_nothing" and buckets.not_applicable < points:
        if buckets.lost:
            buckets = _Buckets(lost=points)
        elif buckets.unresolved:
            buckets = _Buckets(unresolved=points)

    unresolved_ids = [check.id for check, result in checks if result.status in UNRESOLVED]
    if buckets.unresolved:
        present = {result.status for _, result in checks}
        status = next(s for s in _UNRESOLVED_PRECEDENCE if s in present)
    elif buckets.not_applicable == points:
        status = Status.NOT_APPLICABLE
    elif not buckets.lost:
        status = Status.PASSED
    elif not buckets.awarded:
        status = Status.FAILED
    else:
        status = Status.PARTIALLY_PASSED

    return (
        CriterionResult(
            criterion_id=criterion.id,
            category_id=category_id,
            title=criterion.title,
            status=status,
            required_for_ranking=criterion.required_for_ranking,
            points_available=criterion.points,
            check_ids=[check.id for check in criterion.checks],
            unresolved_check_ids=unresolved_ids if buckets.unresolved else [],
            **buckets.fields(),
        ),
        buckets,
    )


def score(
    rubric: Rubric, results: Iterable[CheckResult], extra_blockers: Iterable[str] = ()
) -> Scorecard:
    """Score a run. `extra_blockers` lists reasons beyond coverage that prevent finality."""
    checks = complete_results(rubric, results)
    index = {result.check_id: result for result in checks}
    criteria: list[CriterionResult] = []
    categories: list[CategoryScore] = []
    total = _Buckets()
    for category in rubric.categories:
        category_total = _Buckets()
        for criterion in category.criteria:
            result, buckets = _score_criterion(category.id, criterion, index)
            criteria.append(result)
            category_total.add(buckets)
        total.add(category_total)
        categories.append(
            CategoryScore(
                category_id=category.id,
                title=category.title,
                points_available=category.points,
                **category_total.fields(),
            )
        )

    if total.awarded + total.lost + total.unresolved + total.not_applicable != TOTAL_POINTS:
        raise ScoringError("internal error: points do not total 100")

    unresolved = [c.criterion_id for c in criteria if c.points_unresolved > 0]
    required = [c.criterion_id for c in criteria if c.points_unresolved and c.required_for_ranking]
    blockers = list(extra_blockers)
    if required:
        blockers.append(f"{len(required)} required criteria are unresolved")
    counts = {status: 0 for status in Status}
    for check in checks:
        counts[check.status] += 1
    resolved = TOTAL_POINTS - total.unresolved
    return Scorecard(
        checks=checks,
        criteria=criteria,
        categories=categories,
        coverage=Coverage(
            checks_total=len(checks),
            checks_by_status=counts,
            points_resolved=_points(resolved),
            points_unresolved=_points(total.unresolved),
            resolved_ratio=_points(resolved / TOTAL_POINTS),
            unresolved_criteria=unresolved,
            required_unresolved_criteria=required,
        ),
        score=Score(
            minimum=_points(total.awarded),
            maximum=_points(total.awarded + total.unresolved),
            definitive=not blockers,
            blocking_reasons=blockers,
            **total.fields(),
        ),
    )
