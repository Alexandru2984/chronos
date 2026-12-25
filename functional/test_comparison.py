"""Timeline comparison (rubric criterion FUNC-08)."""

import json
import re

import pytest

from chronos_evaluator.adapter import leaves
from chronos_evaluator.client import assert_rejected
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.oracle.model import STATE_FIELDS
from chronos_evaluator.outcomes import NeedsReview, prerequisite

FIXTURES = load_fixtures()
NON_FINITE = re.compile(r"(?<![\w.])[+-]?(?:nan|inf|infinity)(?![\w.])", re.I)


@pytest.fixture(scope="module")
def diverged(owner):
    """A parent and a child that differ by 10000 food after tick 3."""
    with prerequisite("create two diverging timelines"):
        universe = owner.create_universe(FIXTURES["reference"].definition, "Comparison")
        owner.advance(universe.root_id, 4)
        child = str(owner.fork(universe.root_id, 1)["id"])
        event = FIXTURES["shortage-recovery"].definition.events[0]
        owner.create_event(universe, child, event)
        owner.advance(child, 3)
        return universe, child


@pytest.mark.check("FUNC-08.compare")
def test_two_timelines_can_be_compared(owner, diverged, details):
    universe, child = diverged
    reply = owner.api.expect("compare", timeline_ids=[universe.root_id, child])
    text = json.dumps(reply.data).lower()
    missing = [name for name in STATE_FIELDS if name not in text]
    details["missing_metrics"] = missing
    if missing:
        raise NeedsReview(f"the comparison does not mention {', '.join(missing)}")


@pytest.mark.check("FUNC-08.differences")
def test_absolute_differences(owner, diverged, details):
    universe, child = diverged
    with prerequisite("observe both timelines"):
        states = [
            owner.observe(universe, timeline, 4).factions["Aurora"]["food"]
            for timeline in (universe.root_id, child)
        ]
        assert abs(states[0] - states[1]) == 10_000, "the timelines did not diverge as planned"
    reply = owner.api.expect("compare", timeline_ids=[universe.root_id, child])
    numbers = [abs(v) for _, v in leaves(reply.data) if type(v) in (int, float)]
    details["found"] = numbers.count(10_000)
    if 10_000 not in numbers:
        raise NeedsReview("the absolute food difference of 10000 is not reported literally")


@pytest.mark.check("FUNC-08.zero-denominator")
def test_zero_denominators(owner):
    with prerequisite("compare timelines whose values are zero"):
        universe = owner.create_universe(FIXTURES["zero-population"].definition, "Zero")
        owner.advance(universe.root_id, 2)
        child = str(owner.fork(universe.root_id, 1)["id"])
        owner.advance(child, 1)
    reply = owner.api.expect("compare", timeline_ids=[universe.root_id, child])
    found = NON_FINITE.findall(reply.text)
    assert not found, f"the comparison contains {sorted(set(found))}"
    assert reply.data is not None, "the comparison is not valid JSON"


@pytest.mark.check("FUNC-08.single-timeline")
def test_fewer_than_two_timelines_are_rejected(owner, diverged):
    universe, child = diverged
    with prerequisite("compare two timelines"):
        owner.api.expect("compare", timeline_ids=[universe.root_id, child])
    for identifiers in ([universe.root_id], []):
        reply = owner.api.call("compare", timeline_ids=identifiers)
        assert_rejected(reply, f"a comparison of {len(identifiers)} timelines")
