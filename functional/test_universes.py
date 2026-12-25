"""Universe lifecycle and first-class entities (rubric criteria FUNC-02 and FUNC-03)."""

import pytest

from chronos_evaluator.client import shape_error
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.oracle import Definition
from chronos_evaluator.oracle.model import STATE_FIELDS
from chronos_evaluator.outcomes import prerequisite

FIXTURES = load_fixtures()
REFERENCE = FIXTURES["reference"].definition
COMPOSITE = FIXTURES["composite"].definition.model_copy(update={"events": []})


@pytest.fixture
def universe(owner):
    return owner.given_universe(REFERENCE, "Lifecycle")


def fetch(lab, universe_id):
    return lab.api.record("get_universe", universe_id=universe_id)


@pytest.mark.check("FUNC-02.create-retrieve")
def test_create_and_retrieve(owner):
    created = owner.create_universe(REFERENCE, "Created")
    record = fetch(owner, created.id)
    assert str(record["id"]) == created.id
    assert record["name"] == created.name
    assert record["description"] == "Synthetic evaluation universe"


@pytest.mark.check("FUNC-02.list")
def test_list(open_lab):
    # A dedicated account keeps the result independent of pagination defaults.
    lab = open_lab("lister")
    with prerequisite("create two universes"):
        created = {lab.create_universe(REFERENCE, "Listed").id for _ in range(2)}
    assert {str(item["id"]) for item in lab.api.records("list_universes")} == created


@pytest.mark.check("FUNC-02.update")
def test_update(owner, universe):
    name = owner.unique_name("Renamed")
    owner.api.expect(
        "update_universe", universe_id=universe.id, name=name, description="Updated description"
    )
    record = fetch(owner, universe.id)
    assert (record["name"], record["description"]) == (name, "Updated description")


@pytest.mark.check("FUNC-02.seed")
def test_seed_is_persisted(owner):
    created = owner.create_universe(REFERENCE.model_copy(update={"seed": 424242}), "Seeded")
    assert int(fetch(owner, created.id)["seed"]) == 424242


def is_archived(lab, universe_id):
    record = fetch(lab, universe_id)
    value = record.get("archived")
    if value is None:
        return False
    state = lab.api.adapter.enum("archived", value)
    # A timestamp such as archived_at is also a positive statement.
    return bool(value) if state is None else bool(state)


@pytest.mark.check("FUNC-02.archive-restore")
def test_archive_and_restore(owner, universe):
    owner.api.expect("archive_universe", universe_id=universe.id)
    assert is_archived(owner, universe.id), "the universe is not marked as archived"
    owner.api.expect("restore_universe", universe_id=universe.id)
    assert not is_archived(owner, universe.id), "the universe is still archived"


@pytest.mark.check("FUNC-02.duplicate")
def test_duplicate_is_independent(owner):
    source = owner.given_universe(COMPOSITE, "Duplicated")
    copy = owner.api.record("duplicate_universe", universe_id=source.id)
    copy_id = str(copy["id"])
    assert copy_id != source.id
    root = owner.root_timeline(copy_id)
    owner.advance(root, 2)
    owner.advance(source.root_id, 2)
    source_state = owner.observe(source, source.root_id, 2)
    assert owner.observe(source, root, 2).factions == source_state.factions
    owner.api.expect("delete_universe", universe_id=copy_id)
    assert str(fetch(owner, source.id)["id"]) == source.id


@pytest.mark.check("FUNC-02.delete")
def test_delete(owner, universe):
    owner.api.expect("delete_universe", universe_id=universe.id)
    reply = owner.api.call("get_universe", universe_id=universe.id)
    assert reply.status in (404, 410), f"{reply} after deletion"


@pytest.mark.check("FUNC-03.faction-attributes")
def test_faction_attributes(owner):
    created = owner.given_universe(COMPOSITE, "Factions")
    state = owner.observe(created, created.root_id, 0)
    for faction in COMPOSITE.factions:
        expected = {name: getattr(faction, name) for name in STATE_FIELDS}
        assert state.factions[faction.key] == expected
        assert state.faction_ids[faction.key], f"{faction.key} has no stable identifier"


@pytest.mark.check("FUNC-03.faction-modifiers")
def test_faction_modifiers_have_an_effect(owner, details):
    """Only an effect is required because no formula is specified (AMB-08)."""
    base = REFERENCE.factions[0]
    results = {}
    for label, changes in (
        ("neutral", {}),
        ("production", {"production_modifier_bp": 15_000}),
        ("consumption", {"consumption_modifier_bp": 5_000}),
    ):
        definition = Definition(factions=[base.model_copy(update=changes)])
        created = owner.given_universe(definition, f"Modifier {label}")
        owner.advance(created.root_id, 1)
        results[label] = owner.observe(created, created.root_id, 1).factions["Aurora"]
    details["results"] = results
    for label in ("production", "consumption"):
        if results[label] == results["neutral"]:
            raise shape_error(owner.api.adapter, f"the {label} modifier has no effect")


@pytest.mark.check("FUNC-03.relationships")
def test_relationships(owner):
    created = owner.given_universe(COMPOSITE, "Relations")
    state = owner.observe(created, created.root_id, 0)
    if not state.relationships:
        raise shape_error(owner.api.adapter, "snapshots expose no relationships")
    assert state.relationships == {("Aurora", "Borealis"): -25}


@pytest.mark.check("FUNC-03.relationship-range")
def test_relationship_range(owner):
    def with_score(score):
        def mutate(variables):
            variables["relationships"][0]["score"] = score

        return mutate

    with prerequisite("create relationships at both limits"):
        for score in (-100, 100):
            owner.create_universe(COMPOSITE, "Limits", mutate=with_score(score))
    for score in (-101, 101):
        assert owner.accepts(COMPOSITE, with_score(score)) is None, f"score {score} was accepted"
