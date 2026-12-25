"""Authorization policy that keeps live evaluations away from production applications."""

from __future__ import annotations

import csv
from dataclasses import dataclass
from urllib.parse import urlsplit

from chronos_evaluator.paths import SPECIFICATION

LOOPBACK_HOSTS = {"127.0.0.1": "127.0.0.1", "localhost": "127.0.0.1", "::1": "[::1]"}


class TargetRejected(ValueError):
    """The target is not an explicitly authorized, isolated benchmark deployment."""


@dataclass(frozen=True)
class Target:
    host: str
    port: int

    @property
    def base_url(self) -> str:
        return f"http://{self.host}:{self.port}"

    @property
    def authority(self) -> str:
        return f"{self.host}:{self.port}"


def benchmark_ports() -> frozenset[int]:
    with (SPECIFICATION / "models.tsv").open(encoding="utf-8", newline="") as handle:
        return frozenset(int(row["port"]) for row in csv.DictReader(handle, delimiter="|"))


def authorize(
    url: str, authorization: str | None, extra_ports: frozenset[int] = frozenset()
) -> Target:
    """Accept only loopback benchmark ports that the operator confirmed explicitly.

    `authorization` must repeat the exact host:port of the target. Ports outside the benchmark
    matrix additionally need to be listed in `extra_ports`.
    """
    parts = urlsplit(url)
    if parts.scheme != "http":
        raise TargetRejected("targets must use http on the loopback interface")
    if parts.username or parts.password or parts.query or parts.fragment:
        raise TargetRejected("target URLs must not contain credentials, queries or fragments")
    if parts.path not in ("", "/"):
        raise TargetRejected("target URLs must point to the application root")
    host = LOOPBACK_HOSTS.get(parts.hostname or "")
    if host is None:
        raise TargetRejected(
            f"{parts.hostname!r} is not a loopback address; benchmark deployments are bound to "
            "127.0.0.1 and public or production hosts are never evaluated"
        )
    try:
        port = parts.port
    except ValueError as error:
        raise TargetRejected(str(error)) from error
    if port is None or port < 1024:
        raise TargetRejected("an explicit unprivileged port is required")
    if port not in benchmark_ports() | extra_ports:
        raise TargetRejected(
            f"port {port} is not part of the benchmark matrix; confirm that it belongs to an "
            "isolated benchmark deployment with --allow-port"
        )
    target = Target(host, port)
    if authorization != target.authority:
        raise TargetRejected(f"pass --authorize-target {target.authority} to confirm the target")
    return target
