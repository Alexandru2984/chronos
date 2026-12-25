"""Cookies, CSRF, CORS, headers and credential exposure (criteria SEC-04 and SEC-06)."""

import json
import re
from http.cookies import SimpleCookie

import pytest

from chronos_evaluator.adapter import leaves
from chronos_evaluator.fixtures import load_fixtures
from chronos_evaluator.outcomes import prerequisite, proportion

REFERENCE = load_fixtures()["reference"].definition
FOREIGN_ORIGIN = "https://untrusted.example"
CREDENTIAL_KEY = re.compile(r"passw|pwd|secret|session_?token|token_hash")
HASH_VALUE = re.compile(r"^\$(?:2[aby]|argon2\w*|scrypt|pbkdf2[\w-]*)\$")


@pytest.fixture
def login_cookies(owner, anonymous):
    """Cookies set by a fresh login, with their attributes."""
    with prerequisite("log in"):
        reply = anonymous.expect(
            "login",
            email=owner.account.email,
            username=owner.account.username,
            password=owner.account.password,
        )
    cookies = SimpleCookie()
    for header in reply.headers.get_list("set-cookie"):
        cookies.load(header)
    return cookies


def uses_bearer_tokens(api):
    return api.adapter.authentication.mode == "bearer"


@pytest.mark.check("SEC-04.session-cookie")
def test_session_cookie_attributes(owner, login_cookies, details):
    if uses_bearer_tokens(owner.api) and not login_cookies:
        details["mechanism"] = "bearer token; no ambient credentials are set"
        return
    assert login_cookies, "the login sets no cookie although cookie sessions are used"
    attributes = {
        name: {
            "http_only": bool(morsel["httponly"]),
            "same_site": morsel["samesite"],
            "secure": bool(morsel["secure"]),
        }
        for name, morsel in login_cookies.items()
    }
    # `secure` is informative: the evaluated deployment is served over loopback HTTP.
    details["cookies"] = attributes
    # A script-readable cookie is legitimate only for double-submit CSRF tokens.
    sessions = {
        name: item for name, item in attributes.items() if not re.search(r"csrf|xsrf", name, re.I)
    }
    assert sessions, "no session cookie was set"
    for name, item in sessions.items():
        assert item["http_only"], f"cookie {name} is readable by scripts"
        assert item["same_site"].lower() in ("lax", "strict"), f"cookie {name} has no SameSite"


@pytest.mark.check("SEC-04.csrf")
def test_cross_origin_state_changes(owner, login_cookies, details):
    """Either the browser withholds the cookie or the server rejects the request."""
    if uses_bearer_tokens(owner.api) and not login_cookies:
        details["mechanism"] = "bearer token; cross-origin requests carry no credentials"
        return
    policies = {morsel["samesite"].lower() for morsel in login_cookies.values()}
    client = owner.api.clone()
    operation = client.adapter.operations["create_universe"]
    body = client.adapter.render(
        operation.body, owner.universe_variables(REFERENCE, "Cross-origin")
    )
    statuses = {}
    for content_type in ("application/json", "text/plain"):
        reply = client.send(
            "POST",
            client.path("create_universe"),
            content=json.dumps(body).encode(),
            headers={"Origin": FOREIGN_ORIGIN, "Content-Type": content_type},
            authenticate=False,
        )
        statuses[content_type] = reply.status
    client.close()
    details.update(same_site=sorted(policies), statuses=statuses)
    rejected = all(400 <= status < 500 for status in statuses.values())
    withheld = bool(policies) and policies <= {"lax", "strict"}
    assert rejected or withheld, "cross-origin requests with the session cookie are accepted"


@pytest.mark.check("SEC-04.cors")
def test_cors_is_restricted(owner, details):
    with prerequisite("read the profile"):
        owner.api.expect("me")
    path = owner.api.path("me")
    preflight = {"Access-Control-Request-Method": "POST"}
    for method, extra in (("GET", {}), ("OPTIONS", preflight)):
        reply = owner.api.send(method, path, headers={"Origin": FOREIGN_ORIGIN, **extra})
        allowed = reply.headers.get("access-control-allow-origin")
        details[method] = {
            "allow_origin": allowed,
            "allow_credentials": reply.headers.get("access-control-allow-credentials"),
        }
        assert allowed not in ("*", FOREIGN_ORIGIN), f"{method} allows the origin {allowed!r}"


@pytest.mark.check("SEC-04.security-headers")
def test_security_headers(anonymous, details):
    page = anonymous.send("GET", "/", headers={"Accept": "text/html"})
    assert page.status == 200, str(page)
    policy = page.headers.get("content-security-policy", "")
    present = {
        "X-Content-Type-Options": page.headers.get("x-content-type-options") == "nosniff",
        "frame protection": "x-frame-options" in page.headers or "frame-ancestors" in policy,
        "Content-Security-Policy": bool(policy),
        "Referrer-Policy": "referrer-policy" in page.headers,
    }
    details["present"] = present
    proportion(present, "baseline headers")


@pytest.mark.check("SEC-06.credentials-not-exposed")
def test_responses_contain_no_credentials(owner):
    with prerequisite("export a universe"):
        universe = owner.create_universe(REFERENCE, "Credentials")
        replies = [
            owner.api.expect("me"),
            owner.api.expect("get_universe", universe_id=universe.id),
            owner.api.expect("export_universe", universe_id=universe.id),
        ]
    session_values = {value for value in owner.api.cookies.values() if len(value) >= 16}
    for reply in replies:
        for path, value in leaves(reply.data):
            assert not CREDENTIAL_KEY.search(path), f"{reply.path} exposes the field {path}"
            assert not HASH_VALUE.match(str(value)), f"{reply.path} exposes a password hash"
            assert value not in session_values, f"{reply.path} exposes a session credential"
