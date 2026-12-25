import random
from datetime import UTC, datetime

import pytest
from pydantic import ValidationError

from chronos_evaluator.results import CheckResult, ManualReview, Status
from chronos_evaluator.rubric import Suite
from chronos_evaluator.scoring import ScoringError, apply_reviews, score


def result(check, status=Status.PASSED, fraction=None):
    default = {Status.PASSED: 1.0, Status.FAILED: 0.0}.get(status)
    return CheckResult(
        check_id=check.id,
        suite=check.suite,
        status=status,
        fraction=default if fraction is None else fraction,
        message="synthetic",
    )


def results(rubric, status=Status.PASSED, **overrides):
    chosen = {key.replace("__", ".").replace("_", "-"): value for key, value in overrides.items()}
    return [result(check, chosen.get(check.id, status)) for check in rubric.checks()]


def review(entries, run_id="run-1", rubric_version="1.0.0"):
    return ManualReview.model_validate(
        {
            "run_id": run_id,
            "reviewer": "reviewer-1",
            "reviewed_at": datetime(2026, 1, 1, tzinfo=UTC),
            "rubric_version": rubric_version,
            "entries": [
                {
                    "justification": "Verified against the recorded evidence.",
                    "evidence": [{"kind": "reviewer_note", "description": "notes"}],
                    **entry,
                }
                for entry in entries
            ],
        }
    )


def criterion(card, criterion_id):
    return next(c for c in card.criteria if c.criterion_id == criterion_id)


def test_perfect_and_zero_scores(rubric):
    perfect = score(rubric, results(rubric))
    assert perfect.score.points_awarded == 100
    assert perfect.score.definitive
    assert {c.status for c in perfect.criteria} == {Status.PASSED}
    zero = score(rubric, results(rubric, Status.FAILED))
    assert (zero.score.points_awarded, zero.score.points_lost) == (0, 100)
    assert zero.score.definitive


def test_missing_evidence_is_unresolved_not_failed(rubric):
    card = score(rubric, [])
    assert card.score.points_lost == 0
    assert card.score.points_unresolved == 100
    assert (card.score.minimum, card.score.maximum) == (0, 100)
    assert not card.score.definitive
    statuses = {check.suite: check.status for check in card.checks}
    assert statuses[Suite.MANUAL] is Status.REQUIRES_MANUAL_REVIEW
    assert statuses[Suite.FUNCTIONAL] is Status.NOT_TESTED


@pytest.mark.parametrize(
    "status",
    [
        Status.NOT_TESTED,
        Status.BLOCKED,
        Status.INFRASTRUCTURE_ERROR,
        Status.REQUIRES_MANUAL_REVIEW,
    ],
)
def test_unresolved_statuses_never_cost_or_award_points(rubric, status):
    card = score(rubric, results(rubric, FUNC_06__list=status))
    entry = criterion(card, "FUNC-06")
    assert entry.status is status
    assert entry.points_lost == 0
    assert entry.points_awarded + entry.points_unresolved == pytest.approx(1, abs=1e-4)
    assert entry.unresolved_check_ids == ["FUNC-06.list"]
    assert not card.score.definitive


def test_not_applicable_points_are_reported_not_redistributed(rubric):
    card = score(rubric, results(rubric, FUNC_01__logout=Status.NOT_APPLICABLE))
    assert card.score.points_awarded == pytest.approx(100 - 2 / 6, abs=1e-4)
    assert card.score.points_not_applicable == pytest.approx(2 / 6, abs=1e-4)
    assert card.score.definitive


def test_all_or_nothing_reference_scenario(rubric):
    failed = score(rubric, results(rubric, SIM_01__tick_2=Status.FAILED))
    assert criterion(failed, "SIM-01").points_lost == 5
    mixed = score(rubric, results(rubric, SIM_01__tick_1=Status.BLOCKED))
    assert criterion(mixed, "SIM-01").points_unresolved == 5
    decided = score(
        rubric, results(rubric, SIM_01__tick_1=Status.BLOCKED, SIM_01__tick_2=Status.FAILED)
    )
    assert criterion(decided, "SIM-01").status is Status.FAILED
    assert criterion(decided, "SIM-01").unresolved_check_ids == []


def test_proportional_fraction(rubric):
    checks = [
        result(check, Status.PARTIALLY_PASSED, 0.1)
        if check.id == "ARCH-04.error-handling-review"
        else result(check)
        for check in rubric.checks()
    ]
    card = score(rubric, checks)
    assert criterion(card, "ARCH-04").points_awarded == 0.1
    assert card.score.points_awarded == 99.1


def test_scoring_is_deterministic_and_order_independent(rubric):
    generator = random.Random(7)  # noqa: S311 - reproducible test data
    statuses = list(Status)
    data = []
    for check in rubric.checks():
        status = generator.choice(statuses)
        data.append(result(check, status, 0.3 if status is Status.PARTIALLY_PASSED else None))
    first = score(rubric, data)
    for _ in range(5):
        generator.shuffle(data)
        assert score(rubric, data) == first
    total = first.score
    buckets = (
        total.points_awarded
        + total.points_lost
        + total.points_unresolved
        + total.points_not_applicable
    )
    assert buckets == pytest.approx(100, abs=1e-3)


def test_extra_blockers_prevent_a_definitive_score(rubric):
    card = score(rubric, results(rubric), ["evaluation assets differ from the frozen manifest"])
    assert not card.score.definitive


def test_contradictory_results_are_rejected(rubric):
    check = next(rubric.checks())
    with pytest.raises(ScoringError, match="duplicate"):
        score(rubric, [result(check), result(check)])
    with pytest.raises(ScoringError, match="unknown"):
        score(rubric, [result(check).model_copy(update={"check_id": "SIM-99.x"})])
    with pytest.raises(ScoringError, match="belongs to"):
        score(rubric, [result(check).model_copy(update={"suite": Suite.STATIC})])
    with pytest.raises(ValidationError):
        CheckResult(
            check_id=check.id, suite=check.suite, status="blocked", fraction=0.0, message="x"
        )


def test_manual_review_resolves_pending_checks(rubric):
    entry = {"check_id": "ARCH-04.error-handling-review", "status": "passed"}
    checks, overrides = apply_reviews(rubric, [], [review([entry])], "run-1")
    assert criterion(score(rubric, checks), "ARCH-04").points_awarded == 1
    assert overrides == []


def test_overriding_automated_results_is_explicit_and_recorded(rubric):
    entry = {"check_id": "SIM-01.tick-1", "status": "passed"}
    base = results(rubric, SIM_01__tick_1=Status.FAILED)
    with pytest.raises(ScoringError, match="overrides_automated"):
        apply_reviews(rubric, base, [review([entry])], "run-1")
    checks, overrides = apply_reviews(
        rubric, base, [review([{**entry, "overrides_automated": True}])], "run-1"
    )
    assert score(rubric, checks).score.points_awarded == 100
    assert [(o.check_id, o.original_status) for o in overrides] == [
        ("SIM-01.tick-1", Status.FAILED)
    ]


def test_reviews_must_match_run_rubric_and_be_unique(rubric):
    entry = {"check_id": "ARCH-04.error-handling-review", "status": "passed"}
    with pytest.raises(ScoringError, match="applied to run"):
        apply_reviews(rubric, [], [review([entry], run_id="other")], "run-1")
    with pytest.raises(ScoringError, match="uses rubric"):
        apply_reviews(rubric, [], [review([entry], rubric_version="2.0.0")], "run-1")
    with pytest.raises(ScoringError, match="conflicting"):
        apply_reviews(rubric, [], [review([entry]), review([entry])], "run-1")
