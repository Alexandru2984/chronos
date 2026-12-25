import hashlib
import json
import re
from collections import Counter

import pytest
from pydantic import ValidationError

from chronos_evaluator.paths import RUBRIC, SPECIFICATION
from chronos_evaluator.rubric import CATEGORY_POINTS, Rubric, Suite, ThresholdBands


@pytest.fixture
def document() -> dict:
    return json.loads(RUBRIC.read_text())


def test_weights_total_exactly_100(rubric):
    assert sum(criterion.points for criterion in rubric.criteria()) == 100
    assert {category.id: category.points for category in rubric.categories} == CATEGORY_POINTS


def test_rubric_is_bound_to_the_specification(rubric):
    digest = hashlib.sha256((SPECIFICATION / "PROMPT.md").read_bytes()).hexdigest()
    assert rubric.specification_sha256 == digest


def test_specification_references_exist_and_cover_all_requirement_sections(rubric):
    text = (SPECIFICATION / "PROMPT.md").read_text()
    sections = set(re.findall(r"^#{2,3} (\d+(?:\.\d+)?)\.? ", text, re.M))
    referenced = {ref for criterion in rubric.criteria() for ref in criterion.spec_refs}
    assert referenced <= sections
    # Sections 1, 3, 4, 24 and 25 describe the process rather than testable requirements.
    required = {str(number) for number in [2, *range(5, 24)]}
    assert required <= {ref.split(".")[0] for ref in referenced}


def test_every_suite_is_used(rubric):
    assert set(Counter(check.suite for check in rubric.checks())) == set(Suite)


def _criterion(document, criterion_id):
    return next(
        criterion
        for category in document["categories"]
        for criterion in category["criteria"]
        if criterion["id"] == criterion_id
    )


@pytest.mark.parametrize(
    ("mutate", "message"),
    [
        (lambda d: _criterion(d, "SIM-01").update(points=6), "criteria total 26"),
        (lambda d: d["categories"].pop(), "do not match the mandated"),
        (lambda d: d.update(total_points=99), "exactly 100"),
        (
            lambda d: _criterion(d, "SIM-01")["checks"][1].update(id="SIM-01.tick-1"),
            "duplicate identifiers",
        ),
        (
            lambda d: _criterion(d, "SIM-01")["checks"][0].update(id="SIM-02.tick-1"),
            "does not belong",
        ),
        (lambda d: _criterion(d, "ARCH-04")["checks"][0].pop("guidance"), "scoring guidance"),
        (lambda d: _criterion(d, "SIM-01")["checks"][0].update(weight=0), "greater than"),
        (lambda d: _criterion(d, "SIM-01").update(bonus=1), "Extra inputs"),
    ],
)
def test_invalid_rubrics_are_rejected(document, mutate, message):
    mutate(document)
    with pytest.raises(ValidationError, match=message):
        Rubric.model_validate(document)


def test_threshold_bands():
    bands = ThresholdBands.model_validate(
        {
            "type": "threshold_bands",
            "metric": "latency",
            "unit": "ms",
            "better": "lower",
            "bands": [{"limit": 50, "fraction": 1}, {"limit": 150, "fraction": 0.5}],
        }
    )
    assert [bands.fraction_for(value) for value in (50, 50.1, 150, 151)] == [1, 0.5, 0.5, 0]
    with pytest.raises(ValidationError, match="strictest"):
        ThresholdBands.model_validate({**bands.model_dump(), "better": "higher"})
