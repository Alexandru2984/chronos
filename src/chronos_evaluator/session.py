"""Configuration handed from the orchestrator to the suite subprocesses."""

from __future__ import annotations

from pathlib import Path
from typing import Annotated, Literal

from pydantic import Field

from chronos_evaluator.results import Model
from chronos_evaluator.rubric import Suite


class LifecycleConfig(Model):
    """How, and whether, the isolated deployment may be restarted and measured."""

    mode: Literal["none", "compose", "synthetic"] = "none"
    project: str | None = None
    ready_timeout: Annotated[float, Field(gt=0, le=600)] = 120


class SessionConfig(Model):
    evaluation_id: str
    suite: Suite
    base_url: str
    adapter_path: Path
    run_directory: Path
    selected_checks: list[str]
    request_timeout: Annotated[float, Field(gt=0, le=120)] = 15
    job_timeout: Annotated[float, Field(gt=0, le=1800)] = 120
    lifecycle: LifecycleConfig = Field(default_factory=LifecycleConfig)

    @property
    def results_path(self) -> Path:
        return self.run_directory / "raw" / f"{self.suite.value}.jsonl"
