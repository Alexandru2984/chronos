"""Simulation correctness, verified against the independent oracle (rubric category SIM)."""

import re

import pytest

from chronos_evaluator.adapter import leaves
from chronos_evaluator.client import shape_error
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import assert_same_factions
from chronos_evaluator.oracle import Definition
from chronos_evaluator.oracle.model import INT64_MAX, STATE_FIELDS
from chronos_evaluator.outcomes import NeedsReview, prerequisite

FIXTURES = load_fixtures()
SHA256 = re.compile(r"(?:sha256:)?[0-9a-f]{64}")

# Checks whose outcome is exactly "every fixture listing the check matches the oracle".
EXACT_CHECKS = [
    "SIM-02.floor-rounding",
    "SIM-02.zero-population",
    "SIM-02.stability-cap",
    "SIM-02.long-run",
    "SIM-03.food-shortage",
    "SIM-03.energy-shortage",
    "SIM-03.single-penalty",
    "SIM-03.recovery",
    "SIM-03.stability-floor",
    "SIM-03.population-floor",
    "SIM-04.resource-rates",
    "SIM-04.population-stability-rates",
    "SIM-05.before-production",
    "SIM-05.effect-targets",
    "SIM-05.stable-order",
    "SIM-06.one-time",
    "SIM-06.operators",
    "SIM-06.logical-operators",
    "SIM-06.no-recursion",
]


@pytest.mark.parametrize(
    "check_id",
    [pytest.param(name, marks=pytest.mark.check(name), id=name) for name in EXACT_CHECKS],
)
def test_exact_scenario(owner, details, check_id):
    fixtures = [fixture for fixture in FIXTURES.values() if check_id in fixture.checks]
    assert fixtures, f"no fixture implements {check_id}"
    details["matches"] = [owner.run_fixture(fixture) for fixture in fixtures]


@pytest.mark.parametrize(
    "tick",
    [
        pytest.param(1, marks=pytest.mark.check("SIM-01.tick-1")),
        pytest.param(2, marks=pytest.mark.check("SIM-01.tick-2")),
    ],
)
def test_reference_scenario(owner, details, tick):
    fixture = FIXTURES["reference"]
    universe = owner.given_universe(fixture.definition, "Reference")
    owner.advance(universe.root_id, tick)
    observed = owner.observe(universe, universe.root_id, tick).factions["Aurora"]
    details["observed"] = observed
    expected = fixture.expected.states[tick]["Aurora"].model_dump()
    assert_same_factions({"Aurora": observed}, {"Aurora": expected}, f"tick {tick}")


def assert_in_range(observation):
    for key, values in observation.factions.items():
        for name in STATE_FIELDS:
            limit = 1000 if name in ("technology", "stability") else INT64_MAX
            assert 0 <= values[name] <= limit, f"{key}.{name}={values[name]} is out of range"


@pytest.mark.check("SIM-05.bounded-effects")
def test_effects_stay_in_range(owner, details):
    """Clamping, rejecting or failing explicitly are all acceptable (AMB-09)."""
    fixture = FIXTURES["bounded-effects"]
    plain = fixture.definition.model_copy(update={"events": []})
    with prerequisite("create a universe with an unproblematic event"):
        universe = owner.create_universe(plain, "Bounded")
        control = FIXTURES["scheduled-before-production"].definition.events[0]
        owner.create_event(universe, universe.root_id, control)
    accepted = 0
    for event in fixture.definition.events:
        reply = owner.api.call(
            "create_event",
            timeline_id=universe.root_id,
            **owner.event_variables(universe, event),
        )
        assert reply.status < 500, f"{reply}: an extreme effect caused a server error"
        accepted += reply.ok
    details["accepted_events"] = accepted
    job = owner.start(universe.root_id, 2)
    details["job_status"] = owner.wait(job).status if job else "synchronous"
    for tick in range(owner.current_tick(universe.root_id) + 1):
        assert_in_range(owner.observe(universe, universe.root_id, tick))


@pytest.mark.check("SIM-06.relationship-effect")
def test_relationship_effects(owner, details):
    fixture = FIXTURES["relationship-effect"]
    universe = owner.given_universe(fixture.definition, "Diplomacy")
    owner.advance(universe.root_id, 3)
    observed = {tick: owner.observe(universe, universe.root_id, tick) for tick in (1, 2, 3)}
    if not any(item.relationships for item in observed.values()):
        raise shape_error(owner.api.adapter, "snapshots expose no relationship scores")
    exact = {tick: observed[tick] for tick in (1, 2)}
    details.update(owner.verify(fixture, universe, exact))
    # The third effect would leave the range; only the documented bounds are mandatory.
    assert all(-100 <= score <= 100 for score in observed[3].relationships.values())


@pytest.mark.check("SIM-07.identical-inputs")
def test_identical_inputs_evolve_identically(owner):
    definition = FIXTURES["composite"].definition
    runs = []
    for label in ("Twin A", "Twin B"):
        universe = owner.given_universe(definition, label)
        owner.advance(universe.root_id, 12)
        states = [owner.observe(universe, universe.root_id, tick) for tick in (1, 2, 5, 12)]
        runs.append([(state.tick, state.factions, state.relationships) for state in states])
    assert runs[0] == runs[1]


@pytest.mark.check("SIM-07.immutable-history")
def test_history_is_immutable(owner):
    universe = owner.given_universe(FIXTURES["composite"].definition, "History")
    owner.advance(universe.root_id, 3)
    before = [owner.observe(universe, universe.root_id, tick) for tick in (1, 2, 3)]
    owner.advance(universe.root_id, 7)
    assert [owner.observe(universe, universe.root_id, tick) for tick in (1, 2, 3)] == before


@pytest.mark.check("SIM-07.hash-format")
def test_snapshots_expose_sha256_hashes(owner, details):
    with prerequisite("simulate the reference universe"):
        universe = owner.create_universe(FIXTURES["reference"].definition, "Hashes")
        owner.advance(universe.root_id, 2)
    hashes = []
    for tick in (1, 2):
        reply = owner.api.expect("get_snapshot", timeline_id=universe.root_id, tick=tick)
        found = [v for _, v in leaves(reply.data) if isinstance(v, str) and SHA256.fullmatch(v)]
        if not found:
            raise shape_error(owner.api.adapter, "snapshots expose no SHA-256 state hash")
        hashes.append(found)
    details["hashes"] = hashes
    assert hashes[0] != hashes[1], "different states share the same hash"


@pytest.mark.check("SIM-07.hash-reproducible")
def test_parent_and_fork_share_hashes(owner):
    """Compared one tick after the fork, so both states were computed independently."""
    with prerequisite("fork an unmodified timeline"):
        universe = owner.create_universe(FIXTURES["reference"].definition, "Shared hash")
        owner.advance(universe.root_id, 5)
        child = str(owner.fork(universe.root_id, 3)["id"])
        owner.advance(child, 2)
    for tick in (4, 5):
        parent_state = owner.observe(universe, universe.root_id, tick)
        child_state = owner.observe(universe, child, tick)
        if parent_state.hash is None:
            raise shape_error(owner.api.adapter, "snapshots expose no state hash")
        if parent_state.hash == child_state.hash:
            continue
        assert parent_state.factions == child_state.factions, "the states themselves differ"
        if parent_state.faction_ids != child_state.faction_ids:
            raise NeedsReview("hashes differ together with faction identifiers (AMB-12)")
        raise AssertionError(f"identical states at tick {tick} have different hashes")


@pytest.mark.check("SIM-07.replay")
def test_replay_reproduces_history(owner, details):
    with prerequisite("simulate a universe with events"):
        universe = owner.create_universe(FIXTURES["composite"].definition, "Replay")
        owner.advance(universe.root_id, 6)
        before = owner.observe(universe, universe.root_id, 6)
    replay = owner.api.record("replay_timeline", timeline_id=universe.root_id)
    matches, digest = replay.get("matches"), replay.get("hash")
    details.update(matches=matches, hash=digest)
    if matches is None and digest is None:
        raise shape_error(owner.api.adapter, "the replay response reports no verification")
    assert matches in (None, True), "the target reports a replay mismatch"
    assert digest is None or before.hash is None or digest == before.hash
    assert owner.observe(universe, universe.root_id, 6) == before, "replay changed the history"


@pytest.mark.check("SIM-08.no-wraparound")
def test_large_values_never_wrap(owner, details):
    """Rejection, explicit failure and saturation are acceptable; wrong values are not."""
    with prerequisite("create an ordinary universe"):
        owner.create_universe(FIXTURES["reference"].definition, "Range control")
    fixture = FIXTURES["large-quantities"]
    universe = owner.accepts(fixture.definition)
    details["large_quantities_accepted"] = universe is not None
    if universe is not None:
        owner.advance(universe.root_id, 1)
        owner.verify(fixture, universe, {1: owner.observe(universe, universe.root_id, 1)})

    faction = FIXTURES["reference"].definition.factions[0]
    extreme = Definition(factions=[faction.model_copy(update={"food": INT64_MAX})])
    universe = owner.accepts(extreme)
    details["maximum_accepted"] = universe is not None
    if universe is None:
        return
    reply = owner.api.call("simulate", timeline_id=universe.root_id, ticks=1)
    assert reply.status < 500, f"{reply}: overflow caused a server error"
    if not reply.ok:
        return
    job = owner.api.read("simulate", reply)
    status = owner.wait(job).status if job.get("status") else "completed"
    details["overflow_status"] = status
    if status == "completed":
        food = owner.observe(universe, universe.root_id, 1).factions["Aurora"]["food"]
        assert food == INT64_MAX, f"overflow produced food={food}"


@pytest.mark.check("SIM-08.invalid-initial-state")
def test_invalid_initial_states_are_rejected(owner):
    definition = FIXTURES["reference"].definition
    with prerequisite("create a valid universe"):
        owner.create_universe(definition, "Valid control")
    for name, value in (
        ("population", -1),
        ("food", -5),
        ("technology", 1001),
        ("stability", 1001),
        ("stability", -1),
    ):

        def invalidate(variables, name=name, value=value):
            variables["factions"][0][name] = value

        assert owner.accepts(definition, invalidate) is None, f"{name}={value} was accepted"


def first_state(lab, definition, label):
    universe = lab.given_universe(definition, label)
    lab.advance(universe.root_id, 1)
    return universe, lab.observe(universe, universe.root_id, 1)


@pytest.mark.check("SIM-09.priority-order")
def test_priorities_not_insertion_order_decide(owner, details):
    fixture = FIXTURES["rule-priority"]
    rules = fixture.definition.conditional_rules
    backward = fixture.definition.model_copy(update={"conditional_rules": rules[::-1]})
    universe, first = first_state(owner, fixture.definition, "Priority")
    _, second = first_state(owner, backward, "Priority reversed")
    assert first.factions == second.factions, "rule insertion order changes the result"
    try:
        details.update(owner.verify(fixture, universe, {1: first}))
    except AssertionError as error:
        raise NeedsReview(f"deterministic, but neither rule applies alone: {error}") from error


@pytest.mark.check("SIM-09.technology-modifier")
def test_technology_modifier_changes_production(owner, details):
    """No formula is specified (AMB-08), so only effect and determinism are required."""
    fixture = FIXTURES["technology-modifier"]
    neutral = Definition(factions=fixture.definition.factions)
    _, modified = first_state(owner, fixture.definition, "Technology")
    _, repeated = first_state(owner, fixture.definition, "Technology repeat")
    _, baseline = first_state(owner, neutral, "Technology neutral")
    details.update(modified=modified.factions, neutral=baseline.factions)
    assert modified.factions == repeated.factions, "the modifier is not deterministic"
    if modified.factions == baseline.factions:
        raise shape_error(owner.api.adapter, "the technology modifier has no effect")
