"""Locations of versioned evaluator assets inside the repository checkout."""

from pathlib import Path

# The evaluator runs from an editable checkout: its rubric, fixtures and suites
# are versioned repository files rather than package data.
ROOT = Path(__file__).resolve().parents[2]

SPECIFICATION = ROOT / "specification"
RUBRIC = ROOT / "scoring" / "rubric.v1.json"
FREEZE_MANIFEST = ROOT / "scoring" / "freeze.v1.json"
SIMULATION_FIXTURES = ROOT / "fixtures" / "simulation"
AMBIGUITIES = ROOT / "fixtures" / "ambiguities.v1.json"
WORKLOAD = ROOT / "performance" / "workload.v1.json"
ADAPTERS = ROOT / "adapters"
SCHEMAS = ROOT / "schemas" / "v1"
EXAMPLES = ROOT / "examples"
DOCS = ROOT / "docs"
E2E = ROOT / "e2e"
REPORTS = ROOT / "reports"
