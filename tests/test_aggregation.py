from datetime import UTC, datetime

import pytest

from chronos_evaluator.aggregation import AggregationError, aggregate
from chronos_evaluator.evaluation import EvaluationError
from chronos_evaluator.examples import example_evaluation

NOW = datetime(2026, 1, 1, tzinfo=UTC)


@pytest.fixture(scope="module")
def reports(rubric):
    return {
        "alpha-1": example_evaluation(rubric, "alpha", 1, 0.95, complete=True),
        "alpha-2": example_evaluation(rubric, "alpha", 2, 0.85, complete=True),
        "beta-1": example_evaluation(rubric, "beta", 1, 0.6, complete=True),
        "gamma-1": example_evaluation(rubric, "gamma", 1, 0.9, complete=False),
    }


def as_participant(report, **changes):
    """The same report as if it came from a real run."""
    run = report.run.model_copy(update={"synthetic": False, **changes})
    reasons = ["evaluation assets differ from the frozen manifest"]
    score = report.score.model_copy(
        update={
            "definitive": False,
            "blocking_reasons": [*report.score.blocking_reasons, *reasons],
        }
    )
    return report.model_copy(update={"run": run, "score": score})


def test_runs_of_a_model_are_averaged_and_ranked(reports, rubric):
    runs = [reports["alpha-1"], reports["alpha-2"], reports["beta-1"]]
    result = aggregate(runs, rubric, NOW)
    board = result.leaderboard
    assert board.ranking_status == "definitive"
    assert [(e.rank, e.model_id, e.run_count) for e in board.entries] == [
        (1, "synthetic/alpha", 2),
        (2, "synthetic/beta", 1),
    ]
    alpha = next(p for p in result.participants if p.model_id == "synthetic/alpha")
    scores = [run.score.points_awarded for run in runs[:2]]
    assert alpha.awarded.mean == pytest.approx(sum(scores) / 2, abs=1e-4)
    assert (alpha.awarded.minimum, alpha.awarded.maximum) == (min(scores), max(scores))
    assert [run.attempt for run in alpha.runs] == [1, 2]
    # Implementation time and provider waiting time stay separate.
    assert alpha.runs[0].timing.implementation_seconds != alpha.runs[0].timing.wall_clock_seconds


def test_unresolved_criteria_prevent_every_rank(reports, rubric):
    board = aggregate([reports["alpha-1"], reports["gamma-1"]], rubric, NOW).leaderboard
    assert board.ranking_status == "provisional"
    assert [entry.rank for entry in board.entries] == [None, None]
    assert "synthetic/gamma" in board.provisional_reasons[0]
    # Provisional entries are ordered by name, so that the order suggests no ranking.
    assert [e.model_id for e in board.entries] == ["synthetic/alpha", "synthetic/gamma"]


def test_equal_scores_share_a_rank(reports, rubric):
    twin = reports["alpha-1"].model_copy(
        update={
            "run": reports["alpha-1"].run.model_copy(
                update={"model_id": "synthetic/twin", "run_id": "twin"}
            ),
            "manual_reviews": [
                review.model_copy(update={"run_id": "twin"})
                for review in reports["alpha-1"].manual_reviews
            ],
        }
    )
    board = aggregate([reports["alpha-1"], twin, reports["beta-1"]], rubric, NOW).leaderboard
    assert [entry.rank for entry in board.entries] == [1, 1, 3]


def test_order_of_the_input_is_irrelevant(reports, rubric):
    runs = list(reports.values())
    assert aggregate(runs, rubric, NOW) == aggregate(runs[::-1], rubric, NOW)


def test_incomparable_reports_are_rejected(reports, rubric):
    alpha = reports["alpha-1"]
    with pytest.raises(AggregationError, match="no evaluation reports"):
        aggregate([], rubric, NOW)
    with pytest.raises(AggregationError, match="more than once"):
        aggregate([alpha, alpha], rubric, NOW)
    with pytest.raises(AggregationError, match="synthetic"):
        aggregate([alpha, as_participant(reports["beta-1"])], rubric, NOW)
    with pytest.raises(EvaluationError, match="rubric"):
        aggregate([alpha.model_copy(update={"rubric_version": "0.9.0"})], rubric, NOW)
    with pytest.raises(EvaluationError, match="inconsistent"):
        better = alpha.score.model_copy(update={"points_awarded": 100.0})
        aggregate([alpha.model_copy(update={"score": better})], rubric, NOW)


def test_unknown_or_different_baselines_prevent_a_ranking(reports, rubric):
    run = as_participant(reports["alpha-1"], baseline_commit=None, prompt_sha256="0" * 64)
    board = aggregate([run], rubric, NOW).leaderboard
    assert board.ranking_status == "provisional"
    text = " ".join(board.provisional_reasons)
    assert "baseline commit is unknown" in text
    assert "prompt checksum differs" in text
