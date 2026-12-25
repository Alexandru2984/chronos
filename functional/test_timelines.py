"""Timelines, branching and snapshots (rubric criteria FUNC-05 and FUNC-06)."""

import pytest

from chronos_evaluator.client import assert_rejected
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions
from chronos_evaluator.oracle import OracleTimeline
from chronos_evaluator.outcomes import ParticipantFailure, prerequisite

FIXTURES = load_fixtures()
REFERENCE = FIXTURES["reference"].definition


@pytest.fixture
def universe(owner):
    """A reference universe advanced to tick 5."""
    with prerequisite("create and simulate a universe"):
        created = owner.create_universe(REFERENCE, "Branching")
        owner.advance(created.root_id, 5)
        return created


def oracle(ticks):
    timeline = OracleTimeline(REFERENCE)
    timeline.advance(ticks)
    return timeline


def factions(owner, universe, timeline_id, tick):
    return owner.observe(universe, timeline_id, tick).factions


@pytest.mark.check("FUNC-05.root-timeline")
def test_root_timeline_at_tick_zero(owner):
    created = owner.given_universe(REFERENCE, "Root")
    timelines = owner.api.records("list_timelines", universe_id=created.id)
    assert len(timelines) == 1, f"a new universe has {len(timelines)} timelines"
    assert owner.current_tick(str(timelines[0]["id"])) == 0


@pytest.mark.check("FUNC-05.fork-historical")
def test_fork_at_a_historical_tick(owner, universe):
    child = owner.api.record("get_timeline", timeline_id=owner.fork(universe.root_id, 3)["id"])
    assert str(child["parent_id"]) == universe.root_id
    assert int(child["fork_tick"]) == 3
    assert int(child["current_tick"]) == 3
    identifiers = {
        str(item["id"]) for item in owner.api.records("list_timelines", universe_id=universe.id)
    }
    assert identifiers == {universe.root_id, str(child["id"])}


@pytest.mark.check("FUNC-05.fork-inherits-state")
def test_fork_inherits_the_exact_state(owner, universe, details):
    child = str(owner.fork(universe.root_id, 3)["id"])
    try:
        inherited = factions(owner, universe, child, 3)
        parent = factions(owner, universe, universe.root_id, 3)
        assert_same_factions(inherited, parent, "fork tick 3")
        details["fork_snapshot"] = "available through the child"
    except ParticipantFailure as error:
        # The fork tick may only be stored with the parent; the next tick proves inheritance.
        details["fork_snapshot"] = str(error)
    owner.advance(child, 1)
    expected = oracle(4).snapshot(4).factions
    assert_same_factions(factions(owner, universe, child, 4), expected, "child at tick 4")


@pytest.mark.check("FUNC-05.nested-fork")
def test_nested_forks(owner, universe):
    child = str(owner.fork(universe.root_id, 2, "Child")["id"])
    owner.advance(child, 4)
    grandchild = owner.fork(child, 4, "Grandchild")
    record = owner.api.record("get_timeline", timeline_id=grandchild["id"])
    assert str(record["parent_id"]) == child
    owner.advance(str(record["id"]), 3)
    assert owner.current_tick(str(record["id"])) == 7
    observed = factions(owner, universe, str(record["id"]), 7)
    assert_same_factions(observed, oracle(7).snapshot(7).factions, "grandchild at tick 7")


@pytest.mark.check("FUNC-05.independent-evolution")
def test_branches_evolve_independently(owner, universe):
    event = FIXTURES["shortage-recovery"].definition.events[0]
    before = [factions(owner, universe, universe.root_id, tick) for tick in range(1, 6)]
    child = str(owner.fork(universe.root_id, 1, "Changed")["id"])
    sibling = str(owner.fork(universe.root_id, 1, "Unchanged")["id"])
    with prerequisite("schedule an event on the child"):
        owner.create_event(universe, child, event)
    owner.advance(child, 4)
    owner.advance(sibling, 4)
    after = [factions(owner, universe, universe.root_id, tick) for tick in range(1, 6)]
    assert after == before, "the parent history changed"
    assert owner.current_tick(universe.root_id) == 5
    assert factions(owner, universe, sibling, 5) == before[4], "the sibling was affected"
    changed = factions(owner, universe, child, 5)["Aurora"]
    assert changed["food"] == before[4]["Aurora"]["food"] + 10_000


@pytest.mark.check("FUNC-05.invalid-fork")
def test_invalid_fork_ticks_are_rejected(owner, universe):
    with prerequisite("fork at a valid tick"):
        owner.fork(universe.root_id, 5)
    for tick in (-1, 6, 1_000_000):
        reply = owner.api.call(
            "fork_timeline",
            timeline_id=universe.root_id,
            tick=tick,
            name="Invalid",
            description="",
        )
        assert_rejected(reply, f"fork tick {tick}")


@pytest.mark.check("FUNC-05.update")
def test_rename(owner, universe):
    name = owner.unique_name("Renamed")
    owner.api.expect(
        "update_timeline", timeline_id=universe.root_id, name=name, description="Renamed"
    )
    assert owner.api.record("get_timeline", timeline_id=universe.root_id)["name"] == name


@pytest.mark.check("FUNC-05.delete")
def test_delete_leaf(owner, universe):
    with prerequisite("fork a timeline"):
        child = str(owner.fork(universe.root_id, 2)["id"])
    owner.api.expect("delete_timeline", timeline_id=child)
    reply = owner.api.call("get_timeline", timeline_id=child)
    assert reply.status in (404, 410), f"{reply} after deletion"
    owner.advance(universe.root_id, 1)
    assert owner.current_tick(universe.root_id) == 6


@pytest.mark.check("FUNC-06.list")
def test_snapshot_list(owner, universe):
    snapshots = owner.api.records("list_snapshots", timeline_id=universe.root_id)
    assert {1, 2, 3, 4, 5} <= {int(item["tick"]) for item in snapshots}


@pytest.mark.check("FUNC-06.by-tick")
def test_any_committed_tick_can_be_inspected(owner, universe):
    for tick in range(1, 6):
        assert owner.observe(universe, universe.root_id, tick).tick == tick


@pytest.mark.check("FUNC-06.missing")
def test_uncommitted_tick(owner, universe):
    with prerequisite("read a committed snapshot"):
        owner.observe(universe, universe.root_id, 5)
    reply = owner.api.call("get_snapshot", timeline_id=universe.root_id, tick=999)
    assert_rejected(reply, "an uncommitted tick")
