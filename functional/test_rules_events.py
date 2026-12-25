"""Declarative rules and event records (rubric criterion FUNC-04)."""

import pytest

from chronos_evaluator.adapter import leaves
from chronos_evaluator.client import assert_rejected, shape_error
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.lab import differing_paths, replace_at
from chronos_evaluator.oracle import Comparison, ConditionalTrigger, Event, FactionEffect
from chronos_evaluator.outcomes import NeedsReview, prerequisite, proportion

FIXTURES = load_fixtures()
REFERENCE = FIXTURES["reference"].definition
PRIORITY = FIXTURES["rule-priority"].definition


@pytest.fixture
def universe(owner):
    return owner.given_universe(REFERENCE, "Rules")


@pytest.mark.check("FUNC-04.rules-persisted")
def test_rules_are_persisted(owner, details):
    rates = REFERENCE.rates.model_copy(update={"food_production": 3, "stability_recovery": 7})
    created = owner.create_universe(REFERENCE.model_copy(update={"rates": rates}), "Rates")
    rules = owner.api.record("get_universe", universe_id=created.id)["rules"]
    details["rules"] = rules
    if not {3, 7} <= {value for _, value in leaves(rules) if isinstance(value, int | float)}:
        raise NeedsReview("the stored rules do not show the configured rates 3 and 7 literally")


@pytest.mark.check("FUNC-04.conditional-rule")
def test_conditional_rule_is_accepted_and_stored(owner):
    rule = PRIORITY.conditional_rules[0].model_copy(update={"priority": 37})
    definition = PRIORITY.model_copy(update={"conditional_rules": [rule]})
    created = owner.create_universe(definition, "Conditional rule")
    rules = owner.api.record("get_universe", universe_id=created.id)["rules"]
    if 37 not in {value for _, value in leaves(rules) if isinstance(value, int)}:
        raise shape_error(owner.api.adapter, "the stored rules do not contain priority 37")


def sample_events():
    scheduled = FIXTURES["scheduled-before-production"].definition.events[0]
    conditional = FIXTURES["conditional-once"].definition.events[0]
    return scheduled, conditional


@pytest.mark.check("FUNC-04.event-create-list")
def test_events_can_be_created_and_listed(owner, universe):
    created = {owner.create_event(universe, universe.root_id, event) for event in sample_events()}
    listed = owner.api.records("list_events", timeline_id=universe.root_id)
    assert len(created) == 2, "event identifiers are not unique"
    assert created <= {str(event["id"]) for event in listed}


@pytest.fixture
def executed_event(owner, universe):
    """A scheduled event that was executed at tick 2, as listed by the target."""
    with prerequisite("execute a scheduled event"):
        identifier = owner.create_event(universe, universe.root_id, sample_events()[0])
        owner.advance(universe.root_id, 2)
        for event in owner.api.records("list_events", timeline_id=universe.root_id):
            if str(event["id"]) == identifier:
                return event
        raise AssertionError("the created event is not listed")


@pytest.mark.check("FUNC-04.event-attributes")
def test_events_expose_every_mandatory_attribute(owner, executed_event, details):
    names = ("id", "name", "description", "trigger", "effect", "status", "timeline_id")
    present = {name: executed_event.has(name) for name in (*names, "execution_tick")}
    details["present"] = present
    if not all(present.values()) and not owner.trusted:
        missing = [name for name, ok in present.items() if not ok]
        raise shape_error(owner.api.adapter, f"events expose no {', '.join(missing)}")
    proportion(present, "mandatory event attributes")


@pytest.mark.check("FUNC-04.event-history")
def test_executed_events_report_status_and_tick(owner, executed_event, details):
    raw = executed_event["status"]
    status = owner.api.adapter.enum("event_status", raw)
    details.update(status=raw, execution_tick=executed_event.get("execution_tick"))
    if status is None:
        raise shape_error(owner.api.adapter, f"unknown event status {raw!r}")
    assert status == "executed", f"an executed event reports {raw!r}"
    assert int(executed_event["execution_tick"]) == 2


def conditional_event(field="stability", operator="lte"):
    condition = Comparison(faction="Aurora", field=field, operator=operator, value=987)
    return Event(
        id="validation",
        trigger=ConditionalTrigger(when=condition),
        effects=[FactionEffect(faction="Aurora", field="materials", delta=1)],
    )


def assert_condition_validated(owner, universe, alternative, invalid):
    """Corrupt exactly the part of the rendered request that encodes the condition."""
    operation = owner.api.adapter.operations["create_event"]

    def render(event):
        return owner.api.adapter.render(operation.body, owner.event_variables(universe, event))

    path = owner.api.path("create_event", timeline_id=universe.root_id)
    valid = render(conditional_event())
    with prerequisite("create a valid conditional event"):
        reply = owner.api.send("POST", path, valid)
        if not reply.ok:
            raise shape_error(owner.api.adapter, f"{reply} for a valid conditional event")
    locations = differing_paths(valid, render(alternative))
    assert_rejected(
        owner.api.send("POST", path, replace_at(valid, locations[0], invalid)),
        f"condition value {invalid!r}",
    )


@pytest.mark.check("FUNC-04.invalid-operator")
def test_unknown_operator_is_rejected(owner, universe):
    alternative = conditional_event(operator="gte")
    assert_condition_validated(owner, universe, alternative, "resembles")


@pytest.mark.check("FUNC-04.invalid-field")
def test_unknown_field_is_rejected(owner, universe):
    alternative = conditional_event(field="technology")
    assert_condition_validated(owner, universe, alternative, "nonexistent_field")


@pytest.mark.check("FUNC-04.invalid-rate")
def test_out_of_range_rates_are_rejected(owner):
    owner.given_universe(REFERENCE, "Valid rates")
    for name, value in (("food_production", -1), ("growth_bp", 10**18)):

        def invalidate(variables, name=name, value=value):
            variables["rates"][name] = value

        assert owner.accepts(REFERENCE, invalidate) is None, f"{name}={value} was accepted"
