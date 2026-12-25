"""Every injected defect must be classified correctly and attributed to the right party."""

from dataclasses import dataclass, field

import pytest
from targets import evaluate, statuses

from chronos_evaluator.evaluation import EvaluationError, rescore, verify_report
from chronos_evaluator.results import Attribution, ManualReview, Status
from chronos_evaluator.rubric import Suite
from chronos_evaluator.synthetic.server import FAULTS

PASSED, FAILED, BLOCKED = Status.PASSED, Status.FAILED, Status.BLOCKED


@dataclass(frozen=True)
class Scenario:
    """Expected statuses of a representative selection for one defect."""

    expected: dict[str, Status]
    attributions: dict[str, Attribution] = field(default_factory=dict)


SCENARIOS = {
    "wrong_growth": Scenario(
        {"SIM-01.tick-2": FAILED, "SIM-02.long-run": FAILED},
        {"SIM-01.tick-2": Attribution.PARTICIPANT},
    ),
    "missing_compare": Scenario({"FUNC-08.compare": FAILED, "FUNC-02.create-retrieve": PASSED}),
    "hang_compare": Scenario({"FUNC-08.compare": FAILED, "SEC-02.foreign-compare": BLOCKED}),
    "bad_snapshot_schema": Scenario({"SIM-01.tick-2": FAILED, "FUNC-02.create-retrieve": PASSED}),
    "broken_create": Scenario(
        {"FUNC-02.create-retrieve": FAILED, "SIM-01.tick-2": BLOCKED, "FUNC-01.login": PASSED}
    ),
    "partial_export": Scenario({"FUNC-09.export-complete": Status.PARTIALLY_PASSED}),
    "no_ownership": Scenario({"SEC-02.foreign-read": FAILED, "SEC-01.anonymous-rejected": PASSED}),
    "accept_invalid": Scenario({"FUNC-05.invalid-fork": FAILED}),
    "volatile": Scenario({"SEC-07.state-survives-restart": FAILED}),
    "refire_events": Scenario({"SEC-07.event-idempotency": FAILED}),
    # Waiting as requested must not cost points, and throttled reads are not comparable.
    "throttle": Scenario({"FUNC-02.create-retrieve": PASSED, "PERF-01.read-latency": BLOCKED}),
    "insecure_headers": Scenario({"SEC-04.security-headers": FAILED, "SEC-04.csrf": FAILED}),
}  # fmt: skip


@pytest.fixture(scope="module")
def defects(tmp_path_factory):
    root = tmp_path_factory.mktemp("defects")

    return {
        name: evaluate(root / name, scenario.expected, faults=[name])
        for name, scenario in SCENARIOS.items()
    }


def test_every_fault_of_the_stub_has_a_scenario():
    assert {*SCENARIOS, "broken_ui"} == set(FAULTS)


@pytest.mark.parametrize("name", SCENARIOS)
def test_defects_are_classified(defects, name):
    report, scenario = defects[name], SCENARIOS[name]
    found = statuses(report)
    assert {check: found[check] for check in scenario.expected} == scenario.expected
    by_id = {item.check_id: item for item in report.checks}
    for check, attribution in scenario.attributions.items():
        assert by_id[check].attribution == attribution
    assert Status.INFRASTRUCTURE_ERROR not in found.values()


def test_reviews_resolve_checks_and_manipulation_is_detected(defects, rubric):
    report = defects["missing_compare"]
    review = ManualReview.model_validate(
        {
            "run_id": "self-test",
            "reviewer": "reviewer-1",
            "reviewed_at": "2026-01-01T00:00:00Z",
            "rubric_version": rubric.rubric_version,
            "entries": [
                {
                    "check_id": check.id,
                    "status": "passed",
                    "justification": "Synthetic justification of the reviewer.",
                    "evidence": [{"kind": "reviewer_note", "description": "note"}],
                }
                for check in rubric.checks()
                if check.suite is Suite.MANUAL
            ],
        }
    )
    reviewed = rescore(report, rubric, [review])
    assert reviewed.score.points_awarded > report.score.points_awarded
    verify_report(reviewed, rubric)
    inflated = reviewed.score.model_copy(update={"points_awarded": 99.0})
    with pytest.raises(EvaluationError, match="inconsistent score"):
        verify_report(reviewed.model_copy(update={"score": inflated}), rubric)
