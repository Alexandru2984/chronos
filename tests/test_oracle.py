import hashlib
import json

import pytest
from pydantic import ValidationError

from chronos_evaluator.fixtures import load_fixtures, validate_fixtures, variants, verify_fixture
from chronos_evaluator.oracle import (
    Definition,
    Interpretation,
    OracleTimeline,
    SimulationRangeError,
    canonical_json,
    state_hash,
)
from chronos_evaluator.oracle.engine import with_event_ids

FACTION = {
    "key": "Aurora",
    "population": 100,
    "food": 100,
    "energy": 100,
    "materials": 100,
    "technology": 10,
    "stability": 500,
}


def define(**extra) -> Definition:
    faction = {**FACTION, **extra.pop("faction", {})}
    return Definition.model_validate({"factions": [faction], **extra})


def scheduled(identifier, tick, field="food", delta=1):
    return {
        "id": identifier,
        "trigger": {"tick": tick},
        "effects": [{"faction": "Aurora", "field": field, "delta": delta}],
    }


def values(timeline, tick):
    return dict(timeline.snapshot(tick).factions["Aurora"])


def test_reference_scenario_literal_values():
    """Literals from section 8.3, independent of the fixture files."""
    timeline = OracleTimeline(define())
    timeline.advance(2)
    names = ("population", "food", "energy", "materials", "technology", "stability")
    assert [values(timeline, 1)[n] for n in names] == [101, 200, 100, 110, 10, 505]
    assert [values(timeline, 2)[n] for n in names] == [102, 301, 100, 120, 10, 510]


@pytest.mark.parametrize("fixture_id", sorted(load_fixtures()))
def test_hand_derived_fixtures(rubric, fixture_id):
    assert verify_fixture(load_fixtures()[fixture_id], rubric) == []


def test_wrong_expectations_are_detected(rubric):
    fixture = load_fixtures()["reference"]
    states = json.loads(fixture.model_dump_json())
    states["expected"]["states"]["2"]["Aurora"]["food"] = 300
    broken = type(fixture).model_validate(states)
    assert any("tick 2" in problem for problem in verify_fixture(broken, rubric))
    assert not any(validate_fixtures(rubric).values())


def test_simulation_fixtures_reference_simulation_checks(rubric):
    covered = {check for fixture in load_fixtures().values() for check in fixture.checks}
    exact = {
        check.id
        for check in rubric.checks()
        if check.id.startswith(("SIM-01", "SIM-02", "SIM-03", "SIM-04", "SIM-05", "SIM-06"))
    }
    assert exact <= covered


def test_canonical_serialization_and_hash_are_order_independent():
    second = {**FACTION, "key": "Borealis", "population": 7}
    forward = Definition.model_validate({"factions": [FACTION, second]})
    backward = Definition.model_validate({"factions": [second, FACTION]})
    one, two = OracleTimeline(forward), OracleTimeline(backward)
    for _ in range(5):
        a, b = one.advance(1), two.advance(1)
        assert canonical_json(a) == canonical_json(b)
        assert state_hash(a) == hashlib.sha256(canonical_json(a).encode()).hexdigest()
    assert " " not in canonical_json(one.snapshot(1))


def test_seed_does_not_influence_default_rules():
    one, two = OracleTimeline(define(seed=1)), OracleTimeline(define(seed=2))
    assert one.advance(20) == two.advance(20)


def test_stable_order_expectation_depends_on_identifiers():
    fixture = load_fixtures()["stable-order"]
    reversed_ids = with_event_ids(fixture.definition, {"a": "4", "b": "3", "c": "2", "d": "1"})
    assert OracleTimeline(reversed_ids).advance(1).factions["Aurora"]["technology"] != 800


def test_numeric_and_lexicographic_identifier_order():
    events = [scheduled("9", 1, "technology", 900), scheduled("10", 1, "technology", -500)]
    definition = define(faction={"technology": 500}, events=events)
    lexicographic = OracleTimeline(definition).advance(1)
    numeric = OracleTimeline(definition, Interpretation(identifier_order="numeric")).advance(1)
    assert lexicographic.factions["Aurora"]["technology"] == 900
    assert numeric.factions["Aurora"]["technology"] == 500


def test_every_fixture_has_exactly_one_primary_variant():
    for fixture in load_fixtures().values():
        found = list(variants(fixture.ambiguities))
        assert found[0].disposition == "primary"
        assert found[0].interpretation == Interpretation()
        assert sum(item.disposition == "primary" for item in found) == 1


def test_historical_and_nested_branches_are_isolated():
    root = OracleTimeline(define())
    root.advance(10)
    before = [state_hash(root.snapshot(tick)) for tick in range(11)]
    scarcity = define(events=[scheduled("famine", 6, "food", -500)])
    child = root.fork(4, scarcity)
    assert state_hash(child.snapshot(4)) == before[4]
    child.advance(6)
    grandchild = child.fork(8)
    assert grandchild.snapshot(8) == child.snapshot(8)
    grandchild.advance(3)
    assert [state_hash(root.snapshot(tick)) for tick in range(11)] == before
    assert state_hash(child.snapshot(5)) == before[5]
    assert state_hash(child.snapshot(6)) != before[6]
    assert child.tick == 10
    grandchild.replay()


def test_one_time_events_fired_before_a_fork_do_not_fire_again():
    fixture = load_fixtures()["conditional-once"]
    root = OracleTimeline(fixture.definition)
    root.advance(5)
    child = root.fork(3)
    child.advance(4)
    assert [item.tick for item in child.executions] == [2]
    earlier = root.fork(1)
    earlier.advance(4)
    assert [item.tick for item in earlier.executions] == [2]


def test_invalid_history_access():
    timeline = OracleTimeline(define())
    timeline.advance(2)
    for tick in (-1, 3):
        with pytest.raises(ValueError, match="invalid fork tick"):
            timeline.fork(tick)
        with pytest.raises(IndexError):
            timeline.snapshot(tick)
    with pytest.raises(ValueError, match="positive"):
        timeline.advance(0)


def test_replay_detects_tampering():
    timeline = OracleTimeline(define())
    timeline.advance(3)
    timeline.replay()
    timeline._states[2].factions["Aurora"]["food"] += 1  # type: ignore[index]
    with pytest.raises(AssertionError, match="diverged"):
        timeline.replay()


def test_overflow_is_reported_instead_of_wrapped():
    timeline = OracleTimeline(define(faction={"food": 2**63 - 1}))
    with pytest.raises(SimulationRangeError, match="food"):
        timeline.advance(1)


@pytest.mark.parametrize(
    "changes",
    [
        {"faction": {"population": -1}},
        {"faction": {"population": 2**63}},
        {"faction": {"technology": 1001}},
        {"faction": {"stability": -1}},
        {"faction": {"food": 1.5}},
        {"rates": {"growth_bp": 10_001}},
        {"rates": {"unknown": 1}},
        {"events": [scheduled("x", 0)]},
        {"events": [scheduled("x", 1), scheduled("x", 2)]},
        {"events": [scheduled("x", 1, "gold")]},
        {"relationships": [{"source": "Aurora", "target": "Nowhere", "score": 1}]},
        {"relationships": [{"source": "Aurora", "target": "Aurora", "score": 1}]},
        {
            "conditional_rules": [
                {
                    "id": "r",
                    "priority": 1,
                    "when": {
                        "faction": "Aurora",
                        "field": "food",
                        "operator": "like",
                        "value": 1,
                    },
                    "rates": {"food_production": 1},
                }
            ]
        },
    ],
)
def test_invalid_definitions_are_rejected(changes):
    with pytest.raises(ValidationError):
        define(**changes)
