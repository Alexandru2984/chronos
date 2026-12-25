"""Evidence recording with credential redaction."""

from __future__ import annotations

import hashlib
import json
import re
import threading
from collections.abc import Mapping
from pathlib import Path
from typing import Any

from chronos_evaluator.results import EvidenceRef

REDACTED = "[redacted]"
MAX_BODY_CHARACTERS = 32_768
_SENSITIVE = re.compile(r"passw|secret|token|authorization|cookie|csrf|session|credential", re.I)


def file_digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _cookie(value: str) -> str:
    """Keep the cookie name and attributes, which are evidence, but not its value."""
    pair, separator, attributes = value.partition(";")
    return f"{pair.partition('=')[0]}={REDACTED}{separator}{attributes}"


class Redactor:
    """Removes credentials by field name and by known secret value."""

    def __init__(self) -> None:
        self._values: set[str] = set()

    def register(self, value: str | None) -> None:
        if value and len(value) >= 6:
            self._values.add(value)

    def text(self, value: str) -> str:
        for secret in sorted(self._values, key=len, reverse=True):
            value = value.replace(secret, REDACTED)
        return value

    def data(self, value: Any) -> Any:
        if isinstance(value, dict):
            return {
                key: REDACTED
                if _SENSITIVE.search(str(key)) and isinstance(item, str)
                else self.data(item)
                for key, item in value.items()
            }
        if isinstance(value, list):
            return [self.data(item) for item in value]
        return self.text(value) if isinstance(value, str) else value

    def headers(self, headers: list[tuple[str, str]]) -> list[list[str]]:
        cleaned = []
        for name, value in headers:
            if name.lower() == "set-cookie":
                value = _cookie(value)
            elif _SENSITIVE.search(name):
                value = REDACTED
            cleaned.append([name.lower(), self.text(value)])
        return cleaned


class EvidenceRecorder:
    """Appends redacted HTTP exchanges to one JSON Lines file per check."""

    def __init__(self, run_directory: Path) -> None:
        self.root = run_directory
        self.redactor = Redactor()
        self._scope = "session"
        self._lock = threading.Lock()
        (self.root / "evidence" / "http").mkdir(parents=True, exist_ok=True)

    def begin(self, scope: str) -> None:
        self._scope = scope

    def _path(self, scope: str) -> Path:
        return self.root / "evidence" / "http" / f"{scope}.jsonl"

    def exchange(
        self,
        *,
        method: str,
        path: str,
        request_body: Any,
        status: int | None,
        headers: list[tuple[str, str]],
        response_text: str,
        duration_ms: float,
        error: str | None = None,
    ) -> None:
        try:
            body: Any = self.redactor.data(json.loads(response_text)) if response_text else None
        except (ValueError, RecursionError):
            body = self.redactor.text(response_text)
        rendered = json.dumps(body, ensure_ascii=False)
        if len(rendered) > MAX_BODY_CHARACTERS:
            body = {
                "truncated": rendered[:MAX_BODY_CHARACTERS],
                "sha256": hashlib.sha256(response_text.encode()).hexdigest(),
                "characters": len(response_text),
            }
        entry: Mapping[str, Any] = {
            "request": {
                "method": method,
                "path": self.redactor.text(path),
                "body": self.redactor.data(request_body),
            },
            "response": {
                "status": status,
                "headers": self.redactor.headers(headers),
                "body": body,
            },
            "duration_ms": round(duration_ms, 3),
            "error": error,
        }
        line = json.dumps(entry, ensure_ascii=False, default=str)
        with self._lock, self._path(self._scope).open("a", encoding="utf-8") as handle:
            handle.write(line + "\n")

    def references(self, scope: str) -> list[EvidenceRef]:
        path = self._path(scope)
        if not path.exists():
            return []
        return [
            EvidenceRef(
                kind="http_exchange",
                path=path.relative_to(self.root).as_posix(),
                sha256=file_digest(path),
                description=f"Redacted HTTP exchanges recorded for {scope}",
            )
        ]
