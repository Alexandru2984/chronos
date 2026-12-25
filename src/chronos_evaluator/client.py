"""HTTP client translating canonical operations through an adapter and classifying failures."""

from __future__ import annotations

import json
import time
from collections.abc import Iterator, Mapping
from contextlib import contextmanager
from dataclasses import dataclass, field
from typing import Any
from urllib.parse import quote

import httpx

from chronos_evaluator.adapter import (
    MANDATED_ENDPOINTS,
    Adapter,
    Operation,
    is_missing,
    pick,
)
from chronos_evaluator.evidence import EvidenceRecorder
from chronos_evaluator.outcomes import (
    Blocked,
    ContractMismatch,
    InfrastructureProblem,
    NotTested,
    Outcome,
    ParticipantFailure,
)
from chronos_evaluator.results import Attribution

MAX_RESPONSE_BYTES = 64 * 1024 * 1024
MAX_RETRY_AFTER_SECONDS = 30.0
_MISSING_ENDPOINT = frozenset({404, 405, 501})
_STATE_CHANGING = frozenset({"POST", "PUT", "PATCH", "DELETE"})


@dataclass(frozen=True)
class Reply:
    method: str
    path: str
    status: int
    headers: httpx.Headers
    text: str
    duration_ms: float

    @property
    def ok(self) -> bool:
        return 200 <= self.status < 300

    @property
    def data(self) -> Any:
        """Parsed JSON body, or None when the body is empty or not JSON."""
        try:
            return json.loads(self.text)
        except ValueError:
            return None

    def __str__(self) -> str:
        return f"{self.method} {self.path} returned {self.status}"


@dataclass(frozen=True)
class Record:
    """An entity of the target, read through the field candidates of the adapter."""

    entity: str
    data: Mapping[str, Any]
    adapter: Adapter = field(repr=False)

    def get(self, name: str) -> Any:
        value = pick(self.data, self.adapter.entities[self.entity].get(name, [name]))
        return None if is_missing(value) else value

    def has(self, name: str) -> bool:
        return not is_missing(pick(self.data, self.adapter.entities[self.entity].get(name, [name])))

    def __getitem__(self, name: str) -> Any:
        value = self.get(name)
        if value is None:
            raise shape_error(self.adapter, f"{self.entity} has no usable field {name!r}")
        return value


def shape_error(adapter: Adapter, message: str) -> Outcome:
    """Blame the participant only when the adapter was verified against its documentation."""
    if adapter.trusted:
        return ParticipantFailure(f"{message} (documented by adapter {adapter.id})")
    return ContractMismatch(f"{message}; the unverified adapter {adapter.id} may not fit")


class Api:
    """One isolated client session (cookie jar and token) against the target."""

    def __init__(
        self,
        base_url: str,
        adapter: Adapter,
        recorder: EvidenceRecorder,
        *,
        timeout: float,
    ) -> None:
        self.base_url = base_url
        self.adapter = adapter
        self.recorder = recorder
        self.timeout = timeout
        self.token: str | None = None
        self._http = self._new_client()

    def _new_client(self) -> httpx.Client:
        return httpx.Client(
            base_url=self.base_url,
            timeout=self.timeout,
            follow_redirects=False,
            trust_env=False,
            headers={"User-Agent": "chronos-evaluator", "Accept": "application/json"},
        )

    def close(self) -> None:
        self._http.close()

    def clone(self, *, authenticated: bool = True) -> Api:
        """A separate connection pool, optionally sharing the current credentials."""
        other = Api(self.base_url, self.adapter, self.recorder, timeout=self.timeout)
        if authenticated:
            other.token = self.token
            other._http.cookies.update(self._http.cookies)
        return other

    @property
    def cookies(self) -> httpx.Cookies:
        return self._http.cookies

    # --- Transport -------------------------------------------------------------------------

    def send(
        self,
        method: str,
        path: str,
        body: Any = None,
        *,
        content: bytes | None = None,
        headers: Mapping[str, str] | None = None,
        authenticate: bool = True,
    ) -> Reply:
        """Send one request, honouring a bounded Retry-After when rate limited."""
        for attempt in range(3):
            reply = self._send_once(method, path, body, content, headers or {}, authenticate)
            if reply.status != 429:
                return reply
            if attempt < 2:
                time.sleep(_retry_after(reply))
        raise Blocked(f"{reply}: still rate limited after retries", Attribution.ENVIRONMENT)

    def _headers(self, method: str, headers: Mapping[str, str]) -> dict[str, str]:
        merged = dict(headers)
        if self.token:
            merged.setdefault("Authorization", f"Bearer {self.token}")
        csrf = self.adapter.authentication.csrf
        if csrf and method in _STATE_CHANGING:
            value = self._http.cookies.get(csrf.cookie)
            if value:
                merged.setdefault(csrf.header, value)
        return merged

    def _send_once(
        self,
        method: str,
        path: str,
        body: Any,
        content: bytes | None,
        headers: Mapping[str, str],
        authenticate: bool,
    ) -> Reply:
        merged = self._headers(method, headers) if authenticate else dict(headers)
        if content is not None:
            merged.setdefault("Content-Type", "application/json")
        logged_body = body if content is None else f"<raw body of {len(content)} bytes>"
        started = time.perf_counter()
        try:
            with self._http.stream(
                method,
                path,
                json=body if content is None and body is not None else None,
                content=content,
                headers=merged,
            ) as response:
                raw = bytearray()
                for chunk in response.iter_bytes():
                    raw += chunk
                    if len(raw) > MAX_RESPONSE_BYTES:
                        raise ParticipantFailure(f"{method} {path}: response exceeds 64 MiB")
        except httpx.TransportError as error:
            duration = (time.perf_counter() - started) * 1000
            self.recorder.exchange(
                method=method,
                path=path,
                request_body=logged_body,
                status=None,
                headers=[],
                response_text="",
                duration_ms=duration,
                error=type(error).__name__,
            )
            raise self._transport_failure(method, path, error) from error
        duration = (time.perf_counter() - started) * 1000
        text = raw.decode("utf-8", errors="replace")
        for value in response.cookies.values():
            self.recorder.redactor.register(value)
        self.recorder.exchange(
            method=method,
            path=path,
            request_body=logged_body,
            status=response.status_code,
            headers=response.headers.multi_items(),
            response_text=text,
            duration_ms=duration,
        )
        return Reply(method, path, response.status_code, response.headers, text, duration)

    def _transport_failure(self, method: str, path: str, error: Exception) -> Outcome:
        """A target that is otherwise healthy is responsible for a hanging or dropped request."""
        description = f"{method} {path}: {type(error).__name__}"
        try:
            probe = httpx.get(
                f"{self.base_url}/healthz", timeout=min(self.timeout, 5.0), trust_env=False
            )
        except httpx.TransportError:
            return InfrastructureProblem(f"{description}; the target is unreachable")
        return ParticipantFailure(
            f"{description} while /healthz still returned {probe.status_code}"
        )

    @contextmanager
    def stream(self, operation: str, /, **variables: Any) -> Iterator[httpx.Response]:
        definition = self._operation(operation)
        path = self.path(operation, **variables)
        headers = self._headers(definition.method, {"Accept": "text/event-stream"})
        try:
            with self._http.stream(definition.method, path, headers=headers) as response:
                yield response
        except httpx.TransportError as error:
            raise self._transport_failure(definition.method, path, error) from error

    # --- Canonical operations --------------------------------------------------------------

    def supports(self, operation: str) -> bool:
        return operation in self.adapter.operations

    def _operation(self, name: str) -> Operation:
        operation = self.adapter.operations.get(name)
        if operation is None:
            raise NotTested(
                f"the specification names no endpoint for {name} and adapter {self.adapter.id} "
                "does not map one"
            )
        return operation

    def path(self, name: str, /, **variables: Any) -> str:
        quoted = {key: quote(str(value), safe="") for key, value in variables.items()}
        return self._operation(name).path.format_map(quoted)

    def call(self, name: str, /, **variables: Any) -> Reply:
        """Perform an operation and return the reply without judging its status."""
        operation = self._operation(name)
        body = None
        if operation.body is not None:
            body = self.adapter.render(operation.body, variables)
        return self.send(operation.method, self.path(name, **variables), body)

    def expect(self, name: str, /, **variables: Any) -> Reply:
        """Perform an operation that the specification requires to succeed."""
        reply = self.call(name, **variables)
        if reply.ok:
            return reply
        if reply.status >= 500 and reply.status != 501:
            raise ParticipantFailure(f"{reply}: server error for a valid request")
        if reply.status in _MISSING_ENDPOINT:
            if name in MANDATED_ENDPOINTS or self.adapter.trusted:
                raise ParticipantFailure(f"{reply}: endpoint missing")
            raise ContractMismatch(f"{reply}: endpoint missing")
        error = shape_error(self.adapter, f"{reply} for a request considered valid")
        error.rejected = is_rejection(reply)
        raise error

    def record(self, name: str, /, **variables: Any) -> Record:
        return self.read(name, self.expect(name, **variables))

    def records(self, name: str, /, **variables: Any) -> list[Record]:
        reply = self.expect(name, **variables)
        returns = self._operation(name).returns
        assert returns and returns.many, f"{name} is not a collection"
        for root in returns.roots:
            data = pick(reply.data, [root])
            if data is None and root:
                return []
            if isinstance(data, list):
                items = [item if isinstance(item, dict) else {"id": item} for item in data]
                return [Record(returns.entity, item, self.adapter) for item in items]
        raise shape_error(self.adapter, f"{reply} without a recognisable collection")

    def read(self, name: str, reply: Reply) -> Record:
        """Interpret an already received reply as the entity of an operation."""
        returns = self._operation(name).returns
        assert returns and not returns.many, f"{name} does not return a single entity"
        for root in returns.roots:
            data = pick(reply.data, [root])
            if isinstance(data, dict):
                return Record(returns.entity, data, self.adapter)
        raise shape_error(self.adapter, f"{reply} without a JSON object")

    def adopt_token(self, reply: Reply) -> None:
        """Remember a bearer token when the adapter declares token authentication."""
        authentication = self.adapter.authentication
        if authentication.mode != "bearer":
            return
        token = pick(reply.data, authentication.token_paths)
        if not isinstance(token, str) or not token:
            raise shape_error(self.adapter, f"{reply} without a bearer token")
        self.recorder.redactor.register(token)
        self.token = token


def _retry_after(reply: Reply) -> float:
    try:
        delay = float(reply.headers.get("retry-after", "1"))
    except ValueError:
        delay = 1.0
    return min(max(delay, 0.1), MAX_RETRY_AFTER_SECONDS)


def is_rejection(reply: Reply) -> bool:
    """A deliberate client error, as opposed to a missing route or a missing session."""
    return 400 <= reply.status < 500 and reply.status not in (401, 405, 429)


def assert_rejected(reply: Reply, subject: str) -> None:
    assert not reply.ok, f"{reply}: {subject} was accepted"
    assert reply.status < 500, f"{reply}: {subject} caused a server error"
    assert is_rejection(reply), f"{reply}: {subject} was not rejected as a client error"
