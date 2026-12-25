"""Import, export and read-only sharing (rubric criterion FUNC-09)."""

import copy

import pytest

from chronos_evaluator.client import Record, assert_rejected
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions, with_negative_population
from chronos_evaluator.outcomes import NeedsReview, NotTested, prerequisite, proportion

COMPOSITE = load_fixtures()["composite"].definition


@pytest.fixture(scope="module")
def exported(owner):
    """A universe with events and a branch, together with its export document."""
    with prerequisite("create a universe with history"):
        universe = owner.create_universe(COMPOSITE, "Export")
        owner.advance(universe.root_id, 3)
        child = str(owner.fork(universe.root_id, 2)["id"])
        owner.advance(child, 2)
    with prerequisite("export the universe"):
        reply = owner.api.expect("export_universe", universe_id=universe.id)
        assert isinstance(reply.data, dict), "the export is not a JSON object"
    return universe, reply.data


def keys(data):
    if isinstance(data, dict):
        for key, value in data.items():
            yield key.lower()
            yield from keys(value)
    elif isinstance(data, list):
        for value in data:
            yield from keys(value)


@pytest.mark.check("FUNC-09.export-versioned")
def test_export_is_versioned(owner, exported, details):
    version = Record("document", exported[1], owner.api.adapter).get("version")
    details["version"] = version
    if version is None and any("version" in key for key in keys(exported[1])):
        raise NeedsReview("a version is present but not at a recognised location")
    assert version is not None, "the export document has no version"


@pytest.mark.check("FUNC-09.export-complete")
def test_export_is_complete(exported, details):
    names = set(keys(exported[1]))
    sections = {
        "factions": ("faction",),
        "rules": ("rule", "rate"),
        "timelines": ("timeline",),
        "snapshots": ("snapshot",),
        "event history": ("execution", "executed", "history"),
    }
    present = {
        section: any(term in name for name in names for term in terms)
        for section, terms in sections.items()
    }
    details["sections"] = present
    proportion(present, "mandatory export sections")


@pytest.mark.check("FUNC-09.round-trip")
def test_import_round_trip(owner, exported):
    universe, document = exported
    imported = str(owner.api.record("import_universe", document=document)["id"])
    assert imported != universe.id, "the import replaced the original universe"
    timelines = owner.api.records("list_timelines", universe_id=imported)
    assert len(timelines) == 2, f"the import has {len(timelines)} instead of 2 timelines"
    root = owner.root_timeline(imported)
    assert owner.current_tick(root) == 3
    for tick in (1, 2, 3):
        original = owner.observe(universe, universe.root_id, tick)
        restored = owner.observe(universe, root, tick)
        assert_same_factions(restored.factions, original.factions, f"imported tick {tick}")


@pytest.mark.check("FUNC-09.malformed-import")
def test_malformed_documents_are_rejected(owner, exported, details):
    _, document = exported
    with prerequisite("import a valid document"):
        owner.api.expect("import_universe", document=document)
    variants = {"empty object": {}, "list": [], "foreign document": {"hello": "world"}}
    if (negative := with_negative_population(document)) is not None:
        variants["negative population"] = negative
    if (cyclic := make_cyclic(owner.api.adapter, document)) is not None:
        variants["cyclic timelines"] = cyclic
    details["variants"] = sorted(variants)
    for name, variant in variants.items():
        assert_rejected(owner.api.call("import_universe", document=variant), name)


def make_cyclic(adapter, document):
    """Make the root a child of its own branch when the timelines section is recognisable."""
    corrupted = copy.deepcopy(document)
    timelines = Record("document", corrupted, adapter).get("timelines")
    if not isinstance(timelines, list) or not all(isinstance(t, dict) for t in timelines):
        return None
    records = [Record("timeline", item, adapter) for item in timelines]
    roots = [item for item in records if item.get("parent_id") is None]
    children = [item for item in records if item.get("parent_id") is not None]
    if len(roots) != 1 or not children or children[0].get("id") is None:
        return None
    for name in adapter.entities["timeline"]["parent_id"]:
        if name in children[0].data:
            roots[0].data[name] = children[0]["id"]
            return corrupted
    return None


@pytest.mark.check("FUNC-09.share-read")
def test_shared_universe_is_readable(owner, other):
    if not owner.api.supports("share_universe"):
        raise NotTested("the adapter maps no operation for read-only sharing")
    with prerequisite("create a private universe"):
        universe = owner.create_universe(COMPOSITE, "Shared")
        assert not other.api.call("get_universe", universe_id=universe.id).ok, "not private"
    share = owner.api.record(
        "share_universe",
        universe_id=universe.id,
        grantee_email=other.account.email,
        grantee_username=other.account.username,
    )
    operation = "get_universe"
    if other.api.supports("read_shared_universe"):
        operation = "read_shared_universe"
    record = other.api.record(operation, universe_id=universe.id, share_id=share.get("id"))
    assert record["name"] == universe.name
