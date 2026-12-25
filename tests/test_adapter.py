import json

import pytest
from pydantic import ValidationError

from chronos_evaluator.adapter import (
    DEFAULT_ADAPTER,
    MANDATED_ENDPOINTS,
    AdapterError,
    adapter_digest,
    load_adapter,
)
from chronos_evaluator.paths import ADAPTERS


def variant(tmp_path, **changes):
    document = {
        "extends": str(DEFAULT_ADAPTER),
        "id": "variant",
        "status": "verified",
        "justification": "Synthetic adapter of a self-test.",
        **changes,
    }
    path = tmp_path / "variant.json"
    path.write_text(json.dumps(document), encoding="utf-8")
    return path


def test_versioned_adapters_are_valid():
    default = load_adapter()
    assert set(MANDATED_ENDPOINTS) <= set(default.operations)
    assert not default.trusted
    synthetic = load_adapter(ADAPTERS / "synthetic.v1.json")
    assert synthetic.status == "synthetic"
    assert synthetic.variations(default)


def test_an_adapter_cannot_move_mandated_endpoints(tmp_path):
    moved = {"compare": {"path": "/api/v1/other"}}
    with pytest.raises((AdapterError, ValidationError)):
        load_adapter(variant(tmp_path, operations=moved))


def test_a_verified_adapter_needs_a_justification(tmp_path):
    with pytest.raises((AdapterError, ValidationError)):
        load_adapter(variant(tmp_path, justification=""))


def test_adapters_contain_no_unknown_fields(tmp_path):
    with pytest.raises((AdapterError, ValidationError)):
        load_adapter(variant(tmp_path, script="print('no code')"))


def test_the_digest_identifies_the_resolved_content(tmp_path):
    first = load_adapter(variant(tmp_path))
    second = load_adapter(variant(tmp_path, justification="Another justification."))
    assert adapter_digest(first) != adapter_digest(second)
    assert adapter_digest(first) == adapter_digest(load_adapter(variant(tmp_path)))
