"""Host conditions recorded with every evaluation. Host names are deliberately excluded."""

from __future__ import annotations

import os
import platform
import subprocess
from datetime import UTC, datetime
from pathlib import Path

from chronos_evaluator.results import EnvironmentMetadata, HostLoad


def _memory(field: str) -> int | None:
    try:
        for line in Path("/proc/meminfo").read_text(encoding="ascii").splitlines():
            if line.startswith(f"{field}:"):
                return int(line.split()[1]) // 1024
    except (OSError, ValueError):
        pass
    return None


def host_load() -> HostLoad:
    one, five, fifteen = os.getloadavg()
    return HostLoad(
        load_1m=round(one, 2),
        load_5m=round(five, 2),
        load_15m=round(fifteen, 2),
        memory_available_mib=_memory("MemAvailable"),
    )


def _version(*command: str) -> str | None:
    try:
        completed = subprocess.run(command, capture_output=True, text=True, timeout=10, check=True)
    except (OSError, subprocess.SubprocessError):
        return None
    return completed.stdout.strip() or None


def _operating_system() -> str:
    try:
        return platform.freedesktop_os_release().get("PRETTY_NAME", platform.system())
    except OSError:
        return platform.system()


def capture_environment() -> EnvironmentMetadata:
    return EnvironmentMetadata(
        captured_at=datetime.now(UTC),
        operating_system=_operating_system(),
        kernel=platform.release(),
        architecture=platform.machine(),
        cpu_count=os.cpu_count() or 1,
        memory_total_mib=_memory("MemTotal"),
        python_version=platform.python_version(),
        node_version=_version("node", "--version"),
        docker_version=_version("docker", "--version"),
        load_before=host_load(),
    )
