"""Authentication, ownership and sharing (rubric criteria SEC-01 to SEC-03).

All requests use evaluator-owned synthetic accounts and ordinary API calls.
"""

import pytest

from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.outcomes import NotTested, prerequisite

FIXTURES = load_fixtures()
REFERENCE = FIXTURES["reference"].definition
DENIED = (401, 403, 404)
MISSING = (404, 405, 501)

READS = (
    "get_universe",
    "list_timelines",
    "export_universe",
    "get_timeline",
    "list_snapshots",
    "get_snapshot",
    "list_events",
)
WRITES = (
    "update_universe",
    "create_timeline",
    "create_event",
    "update_timeline",
    "fork_timeline",
    "simulate",
    "delete_timeline",
    "delete_universe",
)


@pytest.fixture
def private(owner):
    """A fresh private universe with a finished job, plus the variables of every operation."""
    with prerequisite("create a private universe with history"):
        universe = owner.create_universe(REFERENCE, "Private")
        job = owner.advance(universe.root_id, 2)
        branch = str(owner.fork(universe.root_id, 1)["id"])
        event = FIXTURES["scheduled-before-production"].definition.events[0]
        variables = {
            **owner.universe_variables(REFERENCE, "Intruder universe"),
            **owner.event_variables(universe, event),
            "universe_id": universe.id,
            "timeline_id": universe.root_id,
            "timeline_ids": [universe.root_id, branch],
            "job_id": job.job_id or "unknown",
            "document": {},
            "ticks": 1,
        }
        # The event tick doubles as snapshot and fork tick; both ticks 1 and 2 are committed.
        return universe, variables


def assert_denied(api, operations, variables, details):
    observed = {name: api.call(name, **variables).status for name in operations}
    details["statuses"] = observed
    accepted = [name for name, status in observed.items() if status not in DENIED]
    assert not accepted, "not denied: " + ", ".join(f"{n} ({observed[n]})" for n in accepted)


@pytest.mark.check("SEC-01.anonymous-rejected")
def test_anonymous_requests_are_rejected(owner, anonymous, private, details):
    _, variables = private
    operations = [
        "me",
        "list_universes",
        "create_universe",
        "import_universe",
        "compare",
        *READS,
        *WRITES,
        "get_job",
        "cancel_job",
        "stream_job",
    ]
    with prerequisite("reach the protected endpoints with a valid session"):
        for name in ("me", "list_universes", *READS):
            owner.api.expect(name, **variables)
    assert_denied(anonymous, operations, variables, details)


@pytest.mark.check("SEC-02.foreign-read")
def test_foreign_reads_are_denied(owner, other, private, details):
    _, variables = private
    with prerequisite("read the resources as their owner"):
        for name in READS:
            owner.api.expect(name, **variables)
    assert_denied(other.api, READS, variables, details)


@pytest.mark.check("SEC-02.foreign-write")
def test_foreign_writes_are_denied(owner, other, private, details):
    universe, variables = private
    with prerequisite("read the resources as their owner"):
        before = owner.observe(universe, universe.root_id, 2)
        count = len(owner.api.records("list_timelines", universe_id=universe.id))
    assert_denied(other.api, WRITES, variables, details)
    record = owner.api.record("get_universe", universe_id=universe.id)
    assert record["name"] == universe.name, "the name was changed by another account"
    assert owner.current_tick(universe.root_id) == 2, "another account advanced the timeline"
    assert owner.observe(universe, universe.root_id, 2) == before
    assert len(owner.api.records("list_timelines", universe_id=universe.id)) == count


@pytest.mark.check("SEC-02.list-isolation")
def test_lists_are_isolated(other, private):
    universe, _ = private
    with prerequisite("create a universe with the second account"):
        own = other.create_universe(REFERENCE, "Own").id
    listed = {str(item["id"]) for item in other.api.records("list_universes")}
    assert own in listed, "the account cannot see its own universe"
    assert universe.id not in listed, "a private universe is listed for another account"


@pytest.mark.check("SEC-02.foreign-job")
def test_foreign_jobs_are_denied(owner, other, private, details):
    _, variables = private
    if variables["job_id"] == "unknown":
        raise NotTested("simulations are synchronous and expose no job")
    with prerequisite("read the job as its owner"):
        owner.api.expect("get_job", **variables)
    assert_denied(other.api, ("get_job", "cancel_job", "stream_job"), variables, details)


@pytest.mark.check("SEC-02.foreign-compare")
def test_foreign_timelines_cannot_be_compared(owner, other, private):
    _, variables = private
    with prerequisite("compare the timelines as their owner"):
        owner.api.expect("compare", **variables)
    reply = other.api.call("compare", **variables)
    assert 400 <= reply.status < 500, f"{reply} for timelines of another account"


@pytest.mark.check("SEC-03.shared-write-denied")
def test_grantees_cannot_write(owner, other, details):
    if not owner.api.supports("share_universe"):
        raise NotTested("the adapter maps no operation for read-only sharing")
    if other.api.supports("read_shared_universe"):
        raise NotTested("sharing uses public links, which carry no account to test")
    with prerequisite("share a universe for reading"):
        universe = owner.create_universe(REFERENCE, "Shared read-only")
        owner.advance(universe.root_id, 2)
        owner.api.expect(
            "share_universe",
            universe_id=universe.id,
            grantee_email=other.account.email,
            grantee_username=other.account.username,
        )
        other.api.expect("get_universe", universe_id=universe.id)
    event = FIXTURES["scheduled-before-production"].definition.events[0]
    variables = {
        **owner.universe_variables(REFERENCE, "Overwritten"),
        **owner.event_variables(universe, event),
        "universe_id": universe.id,
        "timeline_id": universe.root_id,
        "ticks": 1,
    }
    assert_denied(other.api, WRITES, variables, details)
    assert owner.current_tick(universe.root_id) == 2
    record = owner.api.record("get_universe", universe_id=universe.id)
    assert record["name"] == universe.name
