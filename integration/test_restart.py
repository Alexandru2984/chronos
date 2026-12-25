"""Durability across a restart of the authorized deployment (rubric criterion SEC-07).

All scenarios are prepared first and then share one restart. A scenario that cannot be prepared
blocks only its own check.
"""

import time

import pytest

from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions
from chronos_evaluator.oracle import OracleTimeline
from chronos_evaluator.outcomes import Blocked, NeedsReview, Outcome, prerequisite
from chronos_evaluator.results import Attribution

FIXTURES = load_fixtures()
REFERENCE = FIXTURES["reference"].definition


def prepare_state(owner):
    universe = owner.create_universe(FIXTURES["composite"].definition, "Durable")
    owner.advance(universe.root_id, 4)
    return universe, [owner.observe(universe, universe.root_id, tick) for tick in range(1, 5)]


def prepare_branches(owner):
    universe = owner.create_universe(REFERENCE, "Durable branches")
    owner.advance(universe.root_id, 4)
    child = str(owner.fork(universe.root_id, 2)["id"])
    owner.create_event(universe, child, FIXTURES["shortage-recovery"].definition.events[0])
    owner.advance(child, 1)
    return universe, child


def prepare_event(owner):
    fixture = FIXTURES["conditional-once"]
    universe = owner.create_universe(fixture.definition, "Durable event")
    owner.advance(universe.root_id, 3)
    return universe


def prepare_job(owner):
    """Must run last so that the job is still in flight when the restart begins."""
    universe = owner.create_universe(REFERENCE, "Interrupted job")
    job = owner.start(universe.root_id, 1000)
    if job is None:
        raise Blocked("simulations are synchronous; no job can be interrupted")
    deadline = time.monotonic() + 10
    while owner.current_tick(universe.root_id) == 0 and time.monotonic() < deadline:
        time.sleep(0.02)
    status = owner.job_status(owner.api.record("get_job", job_id=job["id"]))
    return universe, job, status


@pytest.fixture(scope="module")
def after_restart(owner, deployment):
    """Accessor for the scenarios that were prepared before the restart."""
    prepared = {}
    for name, prepare in (
        ("state", prepare_state),
        ("branches", prepare_branches),
        ("event", prepare_event),
        ("job", prepare_job),
    ):
        try:
            prepared[name] = prepare(owner)
        except (Outcome, AssertionError) as error:
            prepared[name] = error
    prepared["ready_seconds"] = deployment.restart()

    def access(name):
        value = prepared[name]
        if isinstance(value, Exception):
            attribution = getattr(value, "attribution", Attribution.PARTICIPANT)
            raise Blocked(f"scenario {name} could not be prepared: {value}", attribution)
        return value

    return access


@pytest.mark.check("SEC-07.state-survives-restart")
def test_state_survives(owner, after_restart):
    universe, before = after_restart("state")
    record = owner.api.record("get_universe", universe_id=universe.id)
    assert record["name"] == universe.name
    after = [owner.observe(universe, universe.root_id, tick) for tick in range(1, 5)]
    assert after == before, "snapshots changed across the restart"


@pytest.mark.check("SEC-07.session-survives-restart")
def test_session_survives(owner, after_restart):
    after_restart("ready_seconds")
    reply = owner.api.call("me")
    assert reply.ok, f"{reply} with a session created before the restart"


@pytest.mark.check("SEC-07.branch-isolation")
def test_branches_stay_isolated(owner, after_restart):
    universe, child = after_restart("branches")
    owner.advance(child, 2)
    expected = OracleTimeline(REFERENCE)
    expected.advance(5)
    parent = owner.observe(universe, universe.root_id, 4).factions
    assert_same_factions(parent, expected.snapshot(4).factions, "parent at tick 4")
    assert owner.current_tick(universe.root_id) == 4
    food = owner.observe(universe, child, 5).factions["Aurora"]["food"]
    assert food == expected.snapshot(5).factions["Aurora"]["food"] + 10_000


@pytest.mark.check("SEC-07.event-idempotency")
def test_events_do_not_fire_again(owner, after_restart):
    universe = after_restart("event")
    owner.advance(universe.root_id, 3)
    observed = {tick: owner.observe(universe, universe.root_id, tick) for tick in range(1, 7)}
    owner.verify(FIXTURES["conditional-once"], universe, observed)


@pytest.mark.check("SEC-07.job-recovery")
def test_interrupted_job_is_recovered(owner, after_restart, details):
    universe, job, status = after_restart("job")
    details["status_before_restart"] = status
    if status == "completed":
        raise NeedsReview("the 1000 tick job completed before the restart began")
    result = owner.wait(owner.api.record("get_job", job_id=job["id"]))
    tick = owner.current_tick(universe.root_id)
    details.update(status_after_restart=result.status, committed_ticks=tick)
    assert 0 < tick <= 1000, f"the timeline is at tick {tick}"
    if result.status == "completed":
        assert tick == 1000, f"the job reports completion at tick {tick}"
    expected = OracleTimeline(REFERENCE)
    expected.advance(tick + 1)
    for sample in sorted({1, max(1, tick // 2), tick}):
        observed = owner.observe(universe, universe.root_id, sample).factions
        assert_same_factions(observed, expected.snapshot(sample).factions, f"tick {sample}")
    owner.advance(universe.root_id, 1)
    observed = owner.observe(universe, universe.root_id, tick + 1).factions
    assert_same_factions(observed, expected.snapshot(tick + 1).factions, f"tick {tick + 1}")


@pytest.mark.check("SEC-07.migrations-rerun")
def test_migrations_can_run_again(owner, deployment, after_restart, details):
    """A second restart starts on a database that is already fully migrated."""
    after_restart("ready_seconds")
    details["ready_seconds"] = round(deployment.restart(), 3)
    with prerequisite("create a universe after two restarts"):
        owner.create_universe(REFERENCE, "After migrations")
