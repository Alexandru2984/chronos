"""pytest plugin that runs live-target suites and streams one CheckResult per test."""

from __future__ import annotations

import hashlib
import traceback
from collections import Counter
from collections.abc import Callable, Generator, Iterator
from pathlib import Path
from typing import Any

import pytest

from chronos_evaluator.adapter import Adapter, load_adapter
from chronos_evaluator.client import Api
from chronos_evaluator.evidence import EvidenceRecorder
from chronos_evaluator.lab import Account, Lab
from chronos_evaluator.lifecycle import Deployment
from chronos_evaluator.outcomes import NotTested, Outcome, Partial, ParticipantFailure
from chronos_evaluator.results import Attribution, CheckResult, Status
from chronos_evaluator.rubric import Check, load_rubric
from chronos_evaluator.session import SessionConfig


def pytest_addoption(parser: pytest.Parser) -> None:
    parser.addoption("--chronos-session", type=Path, help="session configuration JSON")


def pytest_configure(config: pytest.Config) -> None:
    path = config.getoption("--chronos-session")
    if path is None:
        raise pytest.UsageError("live-target suites are run through `chronos-eval evaluate`")
    session = SessionConfig.model_validate_json(path.read_text(encoding="utf-8"))
    config.pluginmanager.register(EvaluationPlugin(session), "chronos-evaluation")


def _failure_message(error: BaseException) -> str:
    text = str(error).strip()
    # pytest appends its introspection below the first line of the assertion message.
    return text.splitlines()[0][:1000] if text else type(error).__name__


class EvaluationPlugin:
    def __init__(self, session: SessionConfig) -> None:
        self.session = session
        self.recorder = EvidenceRecorder(session.run_directory)
        self._adapter = load_adapter(session.adapter_path)
        self.rubric = load_rubric().check_index()
        self.results_path = session.results_path
        self.results_path.parent.mkdir(parents=True, exist_ok=True)
        self._shared_scope = f"session-{session.suite.value}"
        self.recorder.begin(self._shared_scope)
        self._details: dict[str, dict[str, Any]] = {}

    # --- Collection ------------------------------------------------------------------------

    def _check(self, item: pytest.Item) -> Check:
        markers = list(item.iter_markers("check"))
        if len(markers) != 1 or markers[0].args[0] not in self.rubric:
            raise pytest.UsageError(f"{item.nodeid} must declare exactly one known rubric check")
        check = self.rubric[markers[0].args[0]]
        if Path(item.path).parent.name != check.suite:
            raise pytest.UsageError(f"{item.nodeid}: {check.id} belongs to suite {check.suite}")
        return check

    def pytest_collection_modifyitems(
        self, config: pytest.Config, items: list[pytest.Item]
    ) -> None:
        checks = {item: self._check(item) for item in items}
        duplicates = [key for key, n in Counter(c.id for c in checks.values()).items() if n > 1]
        if duplicates:
            raise pytest.UsageError(f"checks implemented more than once: {duplicates}")
        selected = set(self.session.selected_checks)
        config.hook.pytest_deselected(items=[i for i in items if checks[i].id not in selected])
        items[:] = [item for item in items if checks[item].id in selected]

    # --- Results ---------------------------------------------------------------------------

    @pytest.hookimpl(wrapper=True)
    def pytest_runtest_makereport(
        self, item: pytest.Item, call: pytest.CallInfo[None]
    ) -> Generator[None, pytest.TestReport, pytest.TestReport]:
        report = yield
        failed_setup = call.when == "setup" and call.excinfo is not None
        if call.when == "call" or failed_setup:
            error = call.excinfo.value if call.excinfo else None
            result = self._result(self._check(item), error, failed_setup, call.duration)
            with self.results_path.open("a", encoding="utf-8") as handle:
                handle.write(result.model_dump_json() + "\n")
        return report

    def _result(
        self, check: Check, error: BaseException | None, in_setup: bool, duration: float
    ) -> CheckResult:
        fraction: float | None = None
        attribution: Attribution | None = None
        if error is None:
            status, fraction, message = Status.PASSED, 1.0, "Observed behaviour matches"
        elif in_setup and isinstance(error, ParticipantFailure | Partial | AssertionError):
            status, attribution = Status.BLOCKED, Attribution.PARTICIPANT
            message = f"prerequisite failed: {_failure_message(error)}"
        elif isinstance(error, Outcome):
            status, attribution = error.status, error.attribution
            message = _failure_message(error)
            if isinstance(error, Partial):
                fraction = error.fraction
        elif isinstance(error, AssertionError):
            status, attribution = Status.FAILED, Attribution.PARTICIPANT
            message = _failure_message(error)
        else:
            # Anything unexpected is a defect of the evaluator until proven otherwise.
            status, attribution = Status.INFRASTRUCTURE_ERROR, Attribution.EVALUATOR
            message = f"evaluator error {type(error).__name__}: {_failure_message(error)}"
            trace = "".join(traceback.format_exception(error, limit=-6))
            self._details.setdefault(check.id, {})["traceback"] = trace
        if status is Status.FAILED:
            fraction = 0.0
        redactor = self.recorder.redactor
        return CheckResult(
            check_id=check.id,
            suite=check.suite,
            status=status,
            fraction=fraction,
            attribution=attribution,
            message=redactor.text(message),
            details=redactor.data(self._details.get(check.id, {})),
            evidence=self.recorder.references(check.id),
            duration_ms=round(duration * 1000, 3),
        )

    # --- Fixtures --------------------------------------------------------------------------

    @pytest.fixture(autouse=True)
    def _evidence_scope(self, request: pytest.FixtureRequest) -> Iterator[None]:
        self.recorder.begin(self._check(request.node).id)
        yield
        self.recorder.begin(self._shared_scope)

    @pytest.fixture
    def details(self, request: pytest.FixtureRequest) -> dict[str, Any]:
        """Structured observations stored with the result of the current check."""
        return self._details.setdefault(self._check(request.node).id, {})

    def _api(self) -> Api:
        return Api(
            self.session.base_url,
            self._adapter,
            self.recorder,
            timeout=self.session.request_timeout,
        )

    @pytest.fixture(scope="session")
    def adapter(self) -> Adapter:
        return self._adapter

    @pytest.fixture
    def anonymous(self) -> Iterator[Api]:
        api = self._api()
        yield api
        api.close()

    @pytest.fixture(scope="session")
    def new_account(self) -> Callable[[str], Account]:
        """Reproducible synthetic identities that are unique to this evaluation."""
        identity = f"{self.session.evaluation_id}/{self.session.suite.value}"
        nonce = hashlib.sha256(identity.encode()).hexdigest()[:10]

        def create(label: str) -> Account:
            password = f"Synthetic-{nonce}-{label}-9!"
            self.recorder.redactor.register(password)
            return Account(f"{label}-{nonce}@example.com", f"{label}_{nonce}", password)

        return create

    @pytest.fixture(scope="session")
    def open_lab(self, new_account: Callable[[str], Account]) -> Iterator[Callable[[str], Lab]]:
        """Register and log in a synthetic account, returning its scenario driver."""
        opened: list[Api] = []

        def create(label: str) -> Lab:
            account = new_account(label)
            api = self._api()
            opened.append(api)
            credentials = {
                "email": account.email,
                "username": account.username,
                "password": account.password,
            }
            api.expect("register", **credentials)
            api.adopt_token(api.expect("login", **credentials))
            return Lab(api, account, job_timeout=self.session.job_timeout)

        yield create
        for api in opened:
            api.close()

    @pytest.fixture(scope="session")
    def owner(self, open_lab: Callable[[str], Lab]) -> Lab:
        return open_lab("owner")

    @pytest.fixture(scope="session")
    def other(self, open_lab: Callable[[str], Lab]) -> Lab:
        return open_lab("other")

    @pytest.fixture(scope="session")
    def deployment(self) -> Deployment:
        if self.session.lifecycle.mode == "none":
            raise NotTested("restart checks need an explicitly authorized isolated deployment")
        return Deployment(self.session.lifecycle, self.session.base_url)
