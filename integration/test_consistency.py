"""Transactional imports and concurrent simulation requests (rubric criterion SEC-07)."""

from concurrent.futures import ThreadPoolExecutor

import pytest

from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions, with_negative_population
from chronos_evaluator.oracle import OracleTimeline
from chronos_evaluator.outcomes import prerequisite

REFERENCE = load_fixtures()["reference"].definition


@pytest.mark.check("SEC-07.import-atomicity")
def test_rejected_import_leaves_no_data(open_lab, details):
    lab = open_lab("importer")
    with prerequisite("export a universe with history"):
        universe = lab.create_universe(REFERENCE, "Atomic")
        lab.advance(universe.root_id, 3)
        document = lab.api.expect("export_universe", universe_id=universe.id).data
        lab.api.expect("import_universe", document=document)
        # Damage at the end of the document is detected late, when a target that does not use a
        # transaction has already stored something. Targets may ignore that copy, though.
        late = with_negative_population(document, only_last=True)
        everywhere = with_negative_population(document)
        assert late is not None, "the export contains no population values"
    for name, damaged in (("last value", late), ("every value", everywhere)):
        before = {str(item["id"]) for item in lab.api.records("list_universes")}
        reply = lab.api.call("import_universe", document=damaged)
        assert reply.status < 500, f"{reply}: a damaged document caused a server error"
        if not reply.ok:
            details["rejected_damage"] = name
            after = {str(item["id"]) for item in lab.api.records("list_universes")}
            assert after == before, "a rejected import left partial data"
            return
    raise AssertionError("documents with negative populations are imported")


@pytest.mark.check("SEC-07.concurrent-advance")
def test_concurrent_requests_keep_the_timeline_consistent(owner, details):
    universe = owner.given_universe(REFERENCE, "Concurrent")

    def submit(client):
        return client.call("simulate", timeline_id=universe.root_id, ticks=5)

    clients = [owner.api.clone() for _ in range(4)]
    with ThreadPoolExecutor(max_workers=4) as pool:
        replies = list(pool.map(submit, clients))
    for client in clients:
        client.close()
    details["statuses"] = [reply.status for reply in replies]
    assert all(reply.status < 500 for reply in replies), "a concurrent request failed"
    accepted = [reply for reply in replies if reply.ok]
    assert accepted, "every concurrent request was rejected"
    completed = 0
    for reply in accepted:
        job = owner.api.read("simulate", reply)
        completed += not job.get("status") or owner.wait(job).status == "completed"
    tick = owner.current_tick(universe.root_id)
    details["completed_jobs"], details["final_tick"] = completed, tick
    assert tick == 5 * completed, f"{completed} completed jobs of 5 ticks lead to tick {tick}"
    observed = owner.observe(universe, universe.root_id, tick).factions
    expected = OracleTimeline(REFERENCE).advance(tick).factions
    assert_same_factions(observed, expected, f"tick {tick}")
