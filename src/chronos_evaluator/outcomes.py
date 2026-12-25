"""Exceptions that let suites report results other than pass and assertion failure.

An ordinary AssertionError is a participant failure. Any other unexpected exception is treated
as an evaluator defect and never counts against the participant.
"""

from __future__ import annotations

from collections.abc import Iterator
from contextlib import contextmanager

from chronos_evaluator.results import Attribution, Status


class Outcome(Exception):
    status: Status = Status.FAILED
    attribution: Attribution = Attribution.PARTICIPANT
    rejected: bool = False
    """Whether the target deliberately rejected the request that caused this outcome."""


class ParticipantFailure(Outcome):
    """The target demonstrably violates the specification."""


class Blocked(Outcome):
    """A prerequisite is missing, so the behaviour under test was never exercised."""

    status = Status.BLOCKED

    def __init__(self, message: str, attribution: Attribution = Attribution.UNDETERMINED) -> None:
        super().__init__(message)
        self.attribution = attribution


class ContractMismatch(Blocked):
    """The unverified default adapter does not fit the target's undocumented shapes."""


class NotTested(Outcome):
    status = Status.NOT_TESTED
    attribution = Attribution.EVALUATOR


class NotApplicable(Outcome):
    status = Status.NOT_APPLICABLE
    attribution = Attribution.UNDETERMINED


class NeedsReview(Outcome):
    status = Status.REQUIRES_MANUAL_REVIEW
    attribution = Attribution.UNDETERMINED


class InfrastructureProblem(Outcome):
    status = Status.INFRASTRUCTURE_ERROR
    attribution = Attribution.ENVIRONMENT


class Partial(Outcome):
    """A proportional check of which only some items were satisfied."""

    status = Status.PARTIALLY_PASSED

    def __init__(self, message: str, fraction: float) -> None:
        super().__init__(message)
        self.fraction = fraction


@contextmanager
def prerequisite(description: str) -> Iterator[None]:
    """Report failures inside the block as blocked instead of failing the check under test."""
    try:
        yield
    except (ParticipantFailure, Partial, AssertionError) as error:
        raise Blocked(
            f"prerequisite failed: {description}: {error}", Attribution.PARTICIPANT
        ) from error


def proportion(satisfied: dict[str, bool], subject: str) -> None:
    """Pass, partially pass or fail depending on how many named items are satisfied."""
    missing = [name for name, ok in satisfied.items() if not ok]
    if not missing:
        return
    message = f"{len(satisfied) - len(missing)}/{len(satisfied)} {subject}; missing: " + ", ".join(
        missing
    )
    if len(missing) == len(satisfied):
        raise ParticipantFailure(message)
    raise Partial(message, round(1 - len(missing) / len(satisfied), 4))
