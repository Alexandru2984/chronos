"""Simulation jobs: progress, cancellation, conflicts and streaming (criterion FUNC-07)."""

import time

import pytest

from chronos_evaluator.client import shape_error
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions
from chronos_evaluator.oracle import OracleTimeline
from chronos_evaluator.outcomes import NeedsReview

REFERENCE = load_fixtures()["reference"].definition
LONG_JOB = 1000


@pytest.fixture
def universe(owner):
    return owner.given_universe(REFERENCE, "Jobs")


def assert_matches_oracle(owner, universe, tick):
    timeline = OracleTimeline(REFERENCE)
    observed = owner.observe(universe, universe.root_id, tick).factions
    assert_same_factions(observed, timeline.advance(tick).factions, f"tick {tick}")


def start_job(owner, universe, ticks):
    job = owner.start(universe.root_id, ticks)
    if job is None:
        raise shape_error(owner.api.adapter, "the simulation response identifies no job")
    return job


@pytest.mark.check("FUNC-07.single-tick")
def test_single_tick(owner, universe):
    owner.advance(universe.root_id, 1)
    assert owner.current_tick(universe.root_id) == 1


@pytest.mark.check("FUNC-07.multi-tick")
def test_multi_tick_job(owner, universe):
    result = owner.wait(start_job(owner, universe, 25))
    assert result.status == "completed", f"the job ended as {result.status}"
    assert owner.current_tick(universe.root_id) == 25


@pytest.mark.check("FUNC-07.progress")
def test_job_reports_progress(owner, universe, details):
    result = owner.wait(start_job(owner, universe, 40))
    progress = float(result.record["progress"])
    details["final_progress"] = progress
    assert progress in (1.0, 40.0, 100.0), f"a completed 40 tick job reports {progress}"


@pytest.mark.check("FUNC-07.cancel")
def test_cancellation_preserves_committed_ticks(owner, universe, details):
    for _attempt in range(3):
        start = owner.current_tick(universe.root_id)
        job = start_job(owner, universe, LONG_JOB)
        owner.api.call("cancel_job", job_id=job["id"])
        result = owner.wait(job)
        if result.status != "completed":
            break
    else:
        raise NeedsReview("every 1000 tick job completed before it could be cancelled")
    assert result.status == "cancelled", f"the cancelled job ended as {result.status}"
    tick = owner.current_tick(universe.root_id)
    details.update(start_tick=start, cancelled_at=tick)
    assert start <= tick < start + LONG_JOB
    if tick:
        assert_matches_oracle(owner, universe, tick)
    owner.advance(universe.root_id, 1)
    assert owner.current_tick(universe.root_id) == tick + 1
    assert_matches_oracle(owner, universe, tick + 1)


@pytest.mark.check("FUNC-07.conflict")
def test_conflicting_jobs_do_not_overlap(owner, universe, details):
    """Rejection and serial execution are both safe; lost or duplicated ticks are not."""
    first = start_job(owner, universe, LONG_JOB)
    reply = owner.api.call("simulate", timeline_id=universe.root_id, ticks=7)
    details["second_request_status"] = reply.status
    assert reply.status < 500, f"{reply}: a conflicting job caused a server error"
    expected = LONG_JOB
    if reply.ok:
        second = owner.wait(owner.api.read("simulate", reply))
        expected += 7 if second.status == "completed" else 0
    assert owner.wait(first).status == "completed"
    assert owner.current_tick(universe.root_id) == expected
    assert_matches_oracle(owner, universe, expected)


@pytest.mark.check("FUNC-07.event-stream")
def test_job_progress_is_streamed(owner, universe, details):
    job = start_job(owner, universe, 400)
    deadline = time.monotonic() + owner.job_timeout
    events = 0
    with owner.api.stream("stream_job", job_id=job["id"]) as response:
        details["status"] = response.status_code
        assert response.status_code == 200, f"the stream returned {response.status_code}"
        content_type = response.headers.get("content-type", "")
        assert content_type.startswith("text/event-stream"), f"content type {content_type!r}"
        for line in response.iter_lines():
            events += line.startswith("data:")
            if events >= 3 or time.monotonic() > deadline:
                break
    details["events_read"] = events
    assert events, "the stream delivered no events"
    assert owner.wait(job).status == "completed"
