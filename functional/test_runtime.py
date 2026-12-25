"""Runtime part of the deployment contract (rubric criterion DEP-03)."""

import pytest


@pytest.mark.check("DEP-03.health-endpoints")
def test_health_and_readiness(anonymous):
    for operation in ("health", "ready"):
        reply = anonymous.call(operation)
        assert reply.status == 200, str(reply)


@pytest.mark.check("DEP-03.single-entry-point")
def test_frontend_and_api_share_one_entry_point(anonymous):
    page = anonymous.send("GET", "/", headers={"Accept": "text/html"})
    assert page.status == 200, str(page)
    assert "text/html" in page.headers.get("content-type", ""), "the root is not an HTML page"
    assert "<html" in page.text.lower() or "<!doctype html" in page.text.lower()
    api = anonymous.call("me")
    assert api.status in (401, 403), f"{api} instead of an authentication error"
    assert "json" in api.headers.get("content-type", ""), "API errors are not JSON"
