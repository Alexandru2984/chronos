"""Input validation, workload limits and error handling (rubric criterion SEC-05)."""

import re

import pytest

from chronos_evaluator.client import assert_rejected
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.outcomes import ParticipantFailure, prerequisite

REFERENCE = load_fixtures()["reference"].definition
OVERSIZED_BYTES = 16 * 1024 * 1024
INTERNAL_DETAILS = re.compile(
    r"goroutine \d+|panic:|\.go:\d+|SQLSTATE|/src/|syntax error at or near|pgconn|password="
)


@pytest.fixture(scope="module")
def universe(owner):
    with prerequisite("create a universe"):
        return owner.create_universe(REFERENCE, "Limits")


@pytest.mark.check("SEC-05.malformed-json")
def test_malformed_json(owner, universe):
    for content in (b'{"name": ', b"not json", b'{"name": 5e}'):
        reply = owner.api.send("POST", owner.api.path("create_universe"), content=content)
        assert_rejected(reply, "malformed JSON")


@pytest.mark.check("SEC-05.request-size")
def test_oversized_request(owner, universe, details):
    """A single 16 MiB description, far beyond any legitimate metadata request."""

    def enlarge(variables):
        variables["description"] = "x" * OVERSIZED_BYTES

    try:
        accepted = owner.accepts(REFERENCE, enlarge)
    except ParticipantFailure as error:
        # Closing the connection while the body is still being sent is also a rejection.
        if "while /healthz" not in str(error):
            raise
        details["rejection"] = str(error)
        return
    assert accepted is None, "a 16 MiB request body was accepted"


@pytest.mark.check("SEC-05.job-length")
def test_job_length_limit(owner, universe):
    with prerequisite("simulate one tick"):
        owner.advance(universe.root_id, 1)
    for ticks in (1001, 10**9, 0, -5):
        reply = owner.api.call("simulate", timeline_id=universe.root_id, ticks=ticks)
        assert_rejected(reply, f"a job of {ticks} ticks")
    assert owner.current_tick(universe.root_id) == 1


@pytest.mark.check("SEC-05.error-format")
def test_errors_are_consistent_json(owner, anonymous, universe, details):
    replies = [
        anonymous.call("me"),
        owner.api.call("get_snapshot", timeline_id=universe.root_id, tick=999),
        owner.api.call("simulate", timeline_id=universe.root_id, ticks=0),
        owner.api.send("POST", owner.api.path("create_universe"), content=b"{"),
    ]
    shapes = []
    for reply in replies:
        assert 400 <= reply.status < 500, f"{reply} instead of a client error"
        assert isinstance(reply.data, dict), f"{reply} without a JSON object"
        leaked = INTERNAL_DETAILS.search(reply.text)
        assert not leaked, f"{reply} leaks internal details: {leaked and leaked[0]}"
        shapes.append(set(reply.data))
    common = set.intersection(*shapes)
    details["common_fields"] = sorted(common)
    assert common, f"error responses share no field: {[sorted(shape) for shape in shapes]}"
