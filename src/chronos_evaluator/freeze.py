"""Integrity manifest proving that evaluation assets were not changed between participants."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path

from chronos_evaluator import EVALUATOR_VERSION
from chronos_evaluator.evidence import file_digest
from chronos_evaluator.paths import FREEZE_MANIFEST, ROOT

# Everything that can influence a score. Participant adapters and UI maps are created later and
# are identified by their own digest in every report.
FROZEN = (
    "specification/*",
    "scoring/rubric.v1.json",
    "fixtures/**/*.json",
    "performance/workload.v1.json",
    "adapters/default.v1.json",
    "functional/*.py",
    "integration/*.py",
    "security/*.py",
    "src/chronos_evaluator/**/*.py",
    "e2e/package-lock.json",
    "e2e/playwright.config.ts",
    "e2e/src/*.ts",
    "e2e/tests/*.ts",
    "e2e/ui-maps/default.v1.json",
    "pyproject.toml",
    "requirements.lock",
)
EXCLUDED = "src/chronos_evaluator/synthetic/"


def frozen_files(root: Path = ROOT) -> dict[str, str]:
    paths = {path for pattern in FROZEN for path in root.glob(pattern) if path.is_file()}
    names = sorted(path.relative_to(root).as_posix() for path in paths)
    return {name: file_digest(root / name) for name in names if not name.startswith(EXCLUDED)}


def _digest(files: dict[str, str]) -> str:
    return hashlib.sha256(json.dumps(files, sort_keys=True).encode()).hexdigest()


def write_manifest(path: Path = FREEZE_MANIFEST) -> str:
    files = frozen_files()
    digest = _digest(files)
    document = {"evaluator_version": EVALUATOR_VERSION, "digest": digest, "files": files}
    path.write_text(json.dumps(document, indent=2) + "\n", encoding="utf-8")
    return digest


def compare_manifest(path: Path = FREEZE_MANIFEST) -> list[str]:
    """Names of added, removed and changed assets; empty when everything is frozen."""
    if not path.exists():
        return ["the freeze manifest does not exist"]
    recorded = json.loads(path.read_text(encoding="utf-8"))["files"]
    current = frozen_files()
    return sorted(
        name for name in recorded.keys() | current.keys() if recorded.get(name) != current.get(name)
    )


def frozen_digest() -> str | None:
    """Digest of the frozen assets, or None when the checkout deviates from the manifest."""
    if compare_manifest():
        return None
    return str(json.loads(FREEZE_MANIFEST.read_text(encoding="utf-8"))["digest"])
