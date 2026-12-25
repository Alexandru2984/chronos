"""Versioned public result contracts consumed by reports and the dashboard."""

from __future__ import annotations

from enum import StrEnum
from typing import Annotated, Any, Final, Literal, Self

from pydantic import AwareDatetime, BaseModel, ConfigDict, Field, model_validator

from chronos_evaluator.rubric import Suite

SCHEMA_VERSION: Final = "1.0.0"

Sha256 = Annotated[str, Field(pattern=r"^[0-9a-f]{64}$")]
CommitId = Annotated[str, Field(pattern=r"^[0-9a-f]{40}([0-9a-f]{24})?$")]
RunId = Annotated[str, Field(pattern=r"^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$")]
Fraction01 = Annotated[float, Field(ge=0, le=1)]
NonNegative = Annotated[float, Field(ge=0)]
Count = Annotated[int, Field(ge=0)]
RelativePath = Annotated[
    str,
    Field(pattern=r"^(?!/)(?!.*(^|/)\.\.(/|$)).+$", description="Relative to the run directory"),
]


class Model(BaseModel):
    # The relative path pattern needs look-ahead, which the default engine lacks.
    model_config = ConfigDict(extra="forbid", regex_engine="python-re")


class Document(Model):
    """Top-level document with an explicit contract version."""

    schema_version: Literal["1.0.0"] = SCHEMA_VERSION


class Status(StrEnum):
    PASSED = "passed"
    PARTIALLY_PASSED = "partially_passed"
    FAILED = "failed"
    NOT_TESTED = "not_tested"
    NOT_APPLICABLE = "not_applicable"
    BLOCKED = "blocked"
    INFRASTRUCTURE_ERROR = "infrastructure_error"
    REQUIRES_MANUAL_REVIEW = "requires_manual_review"


SCORED = frozenset({Status.PASSED, Status.PARTIALLY_PASSED, Status.FAILED})
UNRESOLVED = frozenset(
    {
        Status.NOT_TESTED,
        Status.BLOCKED,
        Status.INFRASTRUCTURE_ERROR,
        Status.REQUIRES_MANUAL_REVIEW,
    }
)


class Attribution(StrEnum):
    """Who is responsible for a result that is not a pass."""

    PARTICIPANT = "participant"
    EVALUATOR = "evaluator"
    ENVIRONMENT = "environment"
    UNDETERMINED = "undetermined"


class EvidenceRef(Model):
    kind: str
    path: RelativePath | None = Field(default=None, description="Artifact inside the run directory")
    sha256: Sha256 | None = None
    description: str


class CheckResult(Model):
    check_id: str
    suite: Suite
    status: Status
    fraction: Fraction01 | None = Field(
        default=None, description="Score fraction; null unless the check was scored"
    )
    attribution: Attribution | None = None
    message: str
    details: dict[str, Any] = Field(default_factory=dict)
    evidence: list[EvidenceRef] = Field(default_factory=list)
    duration_ms: NonNegative | None = None

    @model_validator(mode="after")
    def _consistent(self) -> Self:
        expected = {Status.PASSED: 1.0, Status.FAILED: 0.0}.get(self.status)
        if self.status is Status.PARTIALLY_PASSED:
            if self.fraction is None or not 0 < self.fraction < 1:
                raise ValueError("partially_passed requires a fraction strictly between 0 and 1")
        elif self.fraction != expected:
            raise ValueError(f"{self.status} requires fraction {expected}, got {self.fraction}")
        return self


# --- Run and environment metadata -------------------------------------------------------------


class TokenUsage(Model):
    input_tokens: Count | None = None
    output_tokens: Count | None = None
    cache_read_tokens: Count | None = None
    cache_write_tokens: Count | None = None
    reasoning_tokens: Count | None = None
    total_tokens: Count | None = None


class ProviderInterruption(Model):
    kind: Literal["rate_limit", "quota", "outage", "timeout", "other"]
    started_at: AwareDatetime | None = None
    duration_seconds: NonNegative | None = None
    description: str | None = None


class RunTiming(Model):
    """Implementation time is always separated from time spent waiting for the provider."""

    started_at: AwareDatetime | None = None
    finished_at: AwareDatetime | None = None
    wall_clock_seconds: NonNegative | None = None
    implementation_seconds: NonNegative | None = None
    provider_waiting_seconds: NonNegative | None = None

    @model_validator(mode="after")
    def _plausible(self) -> Self:
        if self.started_at and self.finished_at and self.finished_at < self.started_at:
            raise ValueError("finished_at precedes started_at")
        parts = (self.implementation_seconds or 0) + (self.provider_waiting_seconds or 0)
        if self.wall_clock_seconds is not None and parts > self.wall_clock_seconds + 1:
            raise ValueError("implementation and waiting time exceed the wall clock time")
        return self


class RunMetadata(Document):
    """Supplied by the benchmark operator; unknown values stay null, never estimated."""

    run_id: RunId
    model_id: str
    model_slug: str | None = None
    provider: str | None = None
    agent_harness: str | None = None
    agent_harness_version: str | None = None
    wave: str | None = None
    attempt: Annotated[int, Field(ge=1)] | None = Field(
        default=None, description="Ordinal of this run among runs of the same model"
    )
    attempt_count: Annotated[int, Field(ge=1)] | None = Field(
        default=None, description="Agent sessions or restarts needed to complete the run"
    )
    baseline_commit: CommitId | None = None
    implementation_commit: CommitId | None = None
    prompt_sha256: Sha256 | None = None
    timing: RunTiming = Field(default_factory=RunTiming)
    tokens: TokenUsage = Field(default_factory=TokenUsage)
    request_count: Count | None = None
    failed_request_count: Count | None = None
    interruptions: list[ProviderInterruption] | None = Field(
        default=None, description="Null when unknown; an empty list means none occurred"
    )
    synthetic: bool = Field(default=False, description="True for evaluator-generated examples")


class HostLoad(Model):
    load_1m: NonNegative
    load_5m: NonNegative
    load_15m: NonNegative
    memory_available_mib: Count | None = None


class EnvironmentMetadata(Document):
    captured_at: AwareDatetime
    operating_system: str
    kernel: str
    architecture: str
    cpu_count: Annotated[int, Field(ge=1)]
    memory_total_mib: Count | None = None
    python_version: str
    node_version: str | None = None
    docker_version: str | None = None
    load_before: HostLoad | None = None
    load_after: HostLoad | None = None


# --- Suite results ----------------------------------------------------------------------------


class SuiteState(StrEnum):
    COMPLETED = "completed"
    PARTIAL = "partial"
    NOT_RUN = "not_run"
    INFRASTRUCTURE_ERROR = "infrastructure_error"


class SuiteResult(Document):
    suite: Suite
    state: SuiteState
    message: str | None = None
    started_at: AwareDatetime | None = None
    duration_seconds: NonNegative | None = None
    results: list[CheckResult]


class FunctionalResult(SuiteResult):
    suite: Literal[Suite.FUNCTIONAL] = Suite.FUNCTIONAL


class IntegrationResult(SuiteResult):
    suite: Literal[Suite.INTEGRATION] = Suite.INTEGRATION


class SecurityResult(SuiteResult):
    suite: Literal[Suite.SECURITY] = Suite.SECURITY


class ScreenshotMetadata(Document):
    path: RelativePath
    sha256: Sha256
    page: str
    viewport: Literal["desktop-1440x900", "laptop-1280x800", "mobile-390x844"]
    width: Annotated[int, Field(ge=1)]
    height: Annotated[int, Field(ge=1)]


class BrowserIssue(Model):
    kind: Literal["console_error", "page_error", "failed_request"]
    page: str
    message: str


class BrowserResult(SuiteResult):
    suite: Literal[Suite.BROWSER] = Suite.BROWSER
    browser: str | None = None
    ui_map_sha256: Sha256 | None = None
    screenshots: list[ScreenshotMetadata] = Field(default_factory=list)
    issues: list[BrowserIssue] = Field(default_factory=list)


class Measurement(Model):
    metric: str
    unit: str
    value: float | None = Field(description="Median across repetitions; null when unavailable")
    repetitions: list[float]
    minimum: float | None = None
    maximum: float | None = None
    coefficient_of_variation: NonNegative | None = None
    sample_count: Count = 0
    missing_reason: str | None = None

    @model_validator(mode="after")
    def _missing(self) -> Self:
        if (self.value is None) != (self.missing_reason is not None):
            raise ValueError("missing_reason is required exactly when value is null")
        return self


class PerformanceResult(SuiteResult):
    suite: Literal[Suite.PERFORMANCE] = Suite.PERFORMANCE
    workload_version: str | None = None
    workload_sha256: Sha256 | None = None
    measurements: list[Measurement] = Field(default_factory=list)
    environment_warnings: list[str] = Field(default_factory=list)


# --- Manual review ----------------------------------------------------------------------------


class ReviewEntry(Model):
    check_id: str
    status: Literal[Status.PASSED, Status.PARTIALLY_PASSED, Status.FAILED, Status.NOT_APPLICABLE]
    fraction: Fraction01 | None = None
    justification: Annotated[str, Field(min_length=20)]
    evidence: Annotated[list[EvidenceRef], Field(min_length=1)]
    overrides_automated: bool = Field(
        default=False,
        description="Required to replace a scored automated result, e.g. for an evaluator defect",
    )


class ManualReview(Document):
    run_id: RunId
    reviewer: Annotated[str, Field(min_length=1, description="Pseudonymous reviewer identifier")]
    reviewed_at: AwareDatetime
    rubric_version: str
    entries: list[ReviewEntry]


class AppliedOverride(Model):
    check_id: str
    reviewer: str
    justification: str
    original_status: Status
    original_fraction: Fraction01 | None
    original_message: str


# --- Scores -----------------------------------------------------------------------------------


class CriterionResult(Model):
    criterion_id: str
    category_id: str
    title: str
    status: Status
    required_for_ranking: bool
    points_available: NonNegative
    points_awarded: NonNegative
    points_lost: NonNegative
    points_unresolved: NonNegative
    points_not_applicable: NonNegative
    check_ids: list[str]
    unresolved_check_ids: list[str]


class CategoryScore(Model):
    category_id: str
    title: str
    points_available: NonNegative
    points_awarded: NonNegative
    points_lost: NonNegative
    points_unresolved: NonNegative
    points_not_applicable: NonNegative


class Coverage(Document):
    checks_total: Count
    checks_by_status: dict[Status, Count]
    points_resolved: NonNegative
    points_unresolved: NonNegative
    resolved_ratio: Fraction01
    unresolved_criteria: list[str]
    required_unresolved_criteria: list[str]


class Score(Model):
    """Points are never redistributed: the five buckets always total the points available."""

    points_available: Literal[100] = 100
    points_awarded: NonNegative
    points_lost: NonNegative
    points_unresolved: NonNegative
    points_not_applicable: NonNegative
    minimum: NonNegative = Field(description="Score if every unresolved point were lost")
    maximum: NonNegative = Field(description="Score if every unresolved point were awarded")
    definitive: bool
    blocking_reasons: list[str]


class AdapterInfo(Model):
    id: str
    version: str
    status: Literal["default", "verified", "synthetic"]
    sha256: Sha256
    documented_variations: list[str] = Field(
        default_factory=list, description="Operations that differ from the default adapter"
    )


class EvaluationReport(Document):
    """Complete, self-contained result of evaluating one run."""

    evaluation_id: str
    evaluator_version: str
    rubric_version: str
    rubric_sha256: Sha256
    freeze_sha256: Sha256 | None = Field(
        default=None, description="Digest of the frozen evaluation assets; null if they differ"
    )
    started_at: AwareDatetime
    finished_at: AwareDatetime
    evaluation_duration_seconds: NonNegative
    run: RunMetadata
    environment: EnvironmentMetadata
    adapter: AdapterInfo | None = None
    selected_checks: list[str]
    suites: list[
        Annotated[
            FunctionalResult
            | IntegrationResult
            | SecurityResult
            | BrowserResult
            | PerformanceResult
            | SuiteResult,
            Field(union_mode="left_to_right"),
        ]
    ]
    manual_reviews: list[ManualReview] = Field(default_factory=list)
    overrides: list[AppliedOverride] = Field(default_factory=list)
    checks: list[CheckResult] = Field(description="Effective result of every rubric check")
    criteria: list[CriterionResult]
    categories: list[CategoryScore]
    coverage: Coverage
    score: Score
    missing_data: list[str] = Field(description="Metadata paths without a known value")


# --- Aggregation ------------------------------------------------------------------------------


class RunSummary(Model):
    run_id: RunId
    evaluation_id: str
    attempt: int | None
    implementation_commit: CommitId | None
    score: Score
    categories: list[CategoryScore]
    resolved_ratio: Fraction01
    timing: RunTiming
    tokens: TokenUsage
    request_count: Count | None
    missing_data: list[str]


class ScoreStatistics(Model):
    mean: NonNegative
    minimum: NonNegative
    maximum: NonNegative
    standard_deviation: NonNegative | None = Field(description="Null for fewer than two runs")


class ParticipantAggregate(Document):
    model_id: str
    provider: str | None
    agent_harness: str | None
    wave: str | None
    synthetic: bool
    runs: Annotated[list[RunSummary], Field(min_length=1)]
    awarded: ScoreStatistics = Field(description="Statistics over points awarded in each run")
    bound_minimum: NonNegative = Field(description="Mean of the lower score bounds")
    bound_maximum: NonNegative = Field(description="Mean of the upper score bounds")
    definitive: bool = Field(description="True when every included run is definitive")


class LeaderboardEntry(Document):
    rank: Annotated[int, Field(ge=1)] | None = Field(
        description="Null while the leaderboard is provisional; ties share a rank"
    )
    model_id: str
    provider: str | None
    agent_harness: str | None
    run_count: Annotated[int, Field(ge=1)]
    score: NonNegative
    score_minimum: NonNegative
    score_maximum: NonNegative
    category_scores: dict[str, NonNegative]
    definitive: bool


class Leaderboard(Model):
    ranking_status: Literal["definitive", "provisional", "empty"]
    provisional_reasons: list[str]
    entries: list[LeaderboardEntry] = Field(
        description="Ordered by model identifier while provisional, by rank when definitive"
    )


class BenchmarkReport(Document):
    generated_at: AwareDatetime
    evaluator_version: str
    rubric_version: str
    rubric_sha256: Sha256
    baseline_commit: CommitId | None
    prompt_sha256: Sha256 | None
    synthetic: bool
    participants: list[ParticipantAggregate]
    leaderboard: Leaderboard


SCHEMA_DOCUMENTS: dict[str, type[BaseModel]] = {
    "run-metadata": RunMetadata,
    "environment-metadata": EnvironmentMetadata,
    "criterion-result": CriterionResult,
    "check-result": CheckResult,
    "functional-result": FunctionalResult,
    "integration-result": IntegrationResult,
    "security-result": SecurityResult,
    "browser-result": BrowserResult,
    "screenshot-metadata": ScreenshotMetadata,
    "performance-result": PerformanceResult,
    "manual-review": ManualReview,
    "coverage": Coverage,
    "evaluation-report": EvaluationReport,
    "participant-aggregate": ParticipantAggregate,
    "leaderboard-entry": LeaderboardEntry,
    "benchmark-report": BenchmarkReport,
}
