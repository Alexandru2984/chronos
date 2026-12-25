"""Restart and resource measurements, limited to one verified benchmark deployment."""

from __future__ import annotations

import json
import re
import subprocess
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from urllib.parse import urlsplit

import httpx

from chronos_evaluator.outcomes import InfrastructureProblem, NotTested, ParticipantFailure
from chronos_evaluator.session import LifecycleConfig

Runner = Callable[[Sequence[str], float], str]

_UNITS = {"B": 1 / 1048576, "KiB": 1 / 1024, "MiB": 1.0, "GiB": 1024.0}


def run_command(arguments: Sequence[str], timeout: float) -> str:
    try:
        completed = subprocess.run(
            list(arguments), capture_output=True, text=True, timeout=timeout, check=True
        )
    except (OSError, subprocess.SubprocessError) as error:
        raise InfrastructureProblem(f"{arguments[0]} {arguments[1]} failed: {error}") from error
    return completed.stdout


@dataclass(frozen=True)
class Container:
    id: str
    service: str
    image: str
    ports: str


@dataclass(frozen=True)
class ResourceSample:
    service: str
    database: bool
    cpu_percent: float
    memory_mib: float


class Deployment:
    """A deployment whose restarts the operator authorized explicitly."""

    def __init__(
        self, config: LifecycleConfig, base_url: str, runner: Runner = run_command
    ) -> None:
        self.config = config
        self.base_url = base_url
        self._run = runner

    def containers(self) -> list[Container]:
        """Containers of the project, after proving that it owns the evaluated port."""
        if self.config.mode != "compose" or not self.config.project:
            raise NotTested("no isolated Compose project was authorized for this evaluation")
        listing = self._run(
            [
                "docker",
                "ps",
                "--no-trunc",
                "--filter",
                f"label=com.docker.compose.project={self.config.project}",
                "--format",
                "{{json .}}",
            ],
            30,
        )
        containers = []
        for line in filter(None, listing.splitlines()):
            row = json.loads(line)
            labels = dict(item.partition("=")[::2] for item in row["Labels"].split(","))
            if labels.get("com.docker.compose.project") != self.config.project:
                raise InfrastructureProblem("docker returned a container of another project")
            service = labels.get("com.docker.compose.service", "")
            containers.append(Container(row["ID"], service, row["Image"], row["Ports"]))
        port = urlsplit(self.base_url).port
        if not any(f"127.0.0.1:{port}->" in container.ports for container in containers):
            raise InfrastructureProblem(
                f"project {self.config.project} does not publish 127.0.0.1:{port}; refusing to act"
            )
        return containers

    def restart(self) -> float:
        """Restart the deployment and return the seconds until it reports readiness."""
        started = time.monotonic()
        if self.config.mode == "synthetic":
            httpx.post(f"{self.base_url}/__synthetic/restart", timeout=30, trust_env=False)
        else:
            identifiers = [container.id for container in self.containers()]
            self._run(["docker", "restart", "--time", "15", *identifiers], 180)
        self.wait_ready()
        return time.monotonic() - started

    def wait_ready(self) -> None:
        deadline = time.monotonic() + self.config.ready_timeout
        while time.monotonic() < deadline:
            try:
                if httpx.get(f"{self.base_url}/readyz", timeout=5, trust_env=False).is_success:
                    return
            except httpx.TransportError:
                pass
            time.sleep(0.1)
        raise ParticipantFailure(
            f"the application was not ready {self.config.ready_timeout:.0f} s after a restart"
        )

    def resources(self) -> list[ResourceSample]:
        containers = {container.id: container for container in self.containers()}
        output = self._run(
            ["docker", "stats", "--no-stream", "--no-trunc", "--format", "{{json .}}", *containers],
            60,
        )
        samples = []
        for line in filter(None, output.splitlines()):
            row = json.loads(line)
            samples.append(
                ResourceSample(
                    service=containers[row["ID"]].service,
                    database="postgres" in containers[row["ID"]].image,
                    cpu_percent=float(row["CPUPerc"].rstrip("%")),
                    memory_mib=parse_memory(row["MemUsage"].partition("/")[0]),
                )
            )
        return samples


def parse_memory(value: str) -> float:
    match = re.fullmatch(r"\s*([\d.]+)\s*(B|KiB|MiB|GiB)\s*", value)
    if match is None:
        raise InfrastructureProblem(f"unexpected docker memory value {value!r}")
    return float(match[1]) * _UNITS[match[2]]
