"""Versioned rubric definition: categories, criteria, checks and scoring rules."""

from __future__ import annotations

import json
from collections import Counter
from collections.abc import Iterator
from enum import StrEnum
from pathlib import Path
from typing import Annotated, Literal, Self

from pydantic import BaseModel, ConfigDict, Field, model_validator

from chronos_evaluator.paths import RUBRIC

TOTAL_POINTS = 100

CATEGORY_POINTS: dict[str, int] = {
    "SIM": 25,
    "FUNC": 20,
    "ARCH": 15,
    "SEC": 10,
    "UI": 10,
    "TEST": 10,
    "PERF": 5,
    "DEP": 5,
}


class Suite(StrEnum):
    """Producer responsible for the result of a check."""

    FUNCTIONAL = "functional"
    INTEGRATION = "integration"
    SECURITY = "security"
    BROWSER = "browser"
    PERFORMANCE = "performance"
    STATIC = "static"
    TEST_EVIDENCE = "test_evidence"
    MANUAL = "manual"


class EvidenceKind(StrEnum):
    HTTP_EXCHANGE = "http_exchange"
    MEASUREMENT = "measurement"
    SCREENSHOT = "screenshot"
    SOURCE_REFERENCE = "source_reference"
    TEST_REPORT = "test_report"
    REVIEWER_NOTE = "reviewer_note"


class StrictModel(BaseModel):
    model_config = ConfigDict(extra="forbid", frozen=True)


class Binary(StrictModel):
    """1 when the check passes, 0 when it fails."""

    type: Literal["binary"] = "binary"


class Proportional(StrictModel):
    """Fraction of independently verified items, reported by the producer."""

    type: Literal["proportional"]
    items: Annotated[str, Field(min_length=1, description="What is being counted")]


class Band(StrictModel):
    limit: float
    fraction: Annotated[float, Field(ge=0, le=1)]


class ThresholdBands(StrictModel):
    """First band whose limit is satisfied by the metric determines the fraction."""

    type: Literal["threshold_bands"]
    metric: str
    unit: str
    better: Literal["lower", "higher"]
    bands: Annotated[list[Band], Field(min_length=1)]

    @model_validator(mode="after")
    def _ordered(self) -> Self:
        limits = [band.limit for band in self.bands]
        fractions = [band.fraction for band in self.bands]
        if limits != sorted(limits, reverse=self.better == "higher"):
            raise ValueError("bands must be ordered from strictest to loosest limit")
        if fractions != sorted(fractions, reverse=True):
            raise ValueError("band fractions must decrease as limits loosen")
        return self

    def fraction_for(self, value: float) -> float:
        for band in self.bands:
            satisfied = value <= band.limit if self.better == "lower" else value >= band.limit
            if satisfied:
                return band.fraction
        return 0.0


Rule = Annotated[Binary | Proportional | ThresholdBands, Field(discriminator="type")]


class Check(StrictModel):
    id: Annotated[str, Field(pattern=r"^[A-Z]+-\d{2}\.[a-z0-9]+(-[a-z0-9]+)*$")]
    title: Annotated[str, Field(min_length=8)]
    suite: Suite
    weight: Annotated[int, Field(ge=1, le=10)] = 1
    rule: Rule = Binary()
    evidence: Annotated[list[EvidenceKind], Field(min_length=1)]
    guidance: str | None = Field(
        default=None, description="Scoring guidance; mandatory for manual checks"
    )

    @model_validator(mode="after")
    def _manual_guidance(self) -> Self:
        if self.suite is Suite.MANUAL and not self.guidance:
            raise ValueError(f"{self.id}: manual checks require scoring guidance")
        return self

    @property
    def criterion_id(self) -> str:
        return self.id.split(".", 1)[0]


class Criterion(StrictModel):
    id: Annotated[str, Field(pattern=r"^[A-Z]+-\d{2}$")]
    title: str
    description: str
    points: Annotated[int, Field(ge=1)]
    scoring: Literal["weighted", "all_or_nothing"] = "weighted"
    applicability: str = "always"
    required_for_ranking: bool = True
    spec_refs: Annotated[list[str], Field(min_length=1)]
    checks: Annotated[list[Check], Field(min_length=1)]

    @model_validator(mode="after")
    def _check_ids(self) -> Self:
        for check in self.checks:
            if check.criterion_id != self.id:
                raise ValueError(f"check {check.id} does not belong to criterion {self.id}")
        return self


class Category(StrictModel):
    id: str
    title: str
    points: int
    criteria: Annotated[list[Criterion], Field(min_length=1)]

    @model_validator(mode="after")
    def _points(self) -> Self:
        total = sum(criterion.points for criterion in self.criteria)
        if total != self.points:
            raise ValueError(f"category {self.id}: criteria total {total}, expected {self.points}")
        for criterion in self.criteria:
            if not criterion.id.startswith(f"{self.id}-"):
                raise ValueError(f"criterion {criterion.id} does not belong to {self.id}")
        return self


class Rubric(StrictModel):
    rubric_version: Annotated[str, Field(pattern=r"^\d+\.\d+\.\d+$")]
    specification_sha256: Annotated[str, Field(pattern=r"^[0-9a-f]{64}$")]
    total_points: int
    categories: list[Category]

    @model_validator(mode="after")
    def _invariants(self) -> Self:
        actual = {category.id: category.points for category in self.categories}
        if actual != CATEGORY_POINTS:
            raise ValueError(
                f"category points {actual} do not match the mandated {CATEGORY_POINTS}"
            )
        total = sum(actual.values())
        if total != TOTAL_POINTS or self.total_points != TOTAL_POINTS:
            raise ValueError(f"rubric must total exactly {TOTAL_POINTS} points, found {total}")
        ids = [c.id for c in self.criteria()] + [c.id for c in self.checks()]
        duplicates = sorted(key for key, count in Counter(ids).items() if count > 1)
        if duplicates:
            raise ValueError(f"duplicate identifiers: {duplicates}")
        return self

    def criteria(self) -> Iterator[Criterion]:
        for category in self.categories:
            yield from category.criteria

    def checks(self) -> Iterator[Check]:
        for criterion in self.criteria():
            yield from criterion.checks

    def check_index(self) -> dict[str, Check]:
        return {check.id: check for check in self.checks()}


def load_rubric(path: Path = RUBRIC) -> Rubric:
    return Rubric.model_validate(json.loads(path.read_text(encoding="utf-8")))
