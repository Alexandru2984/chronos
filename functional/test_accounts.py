"""Registration, login, profile and sessions (rubric criterion FUNC-01)."""

import pytest

from chronos_evaluator.client import shape_error
from chronos_evaluator.outcomes import prerequisite


def credentials(account):
    return {
        "email": account.email,
        "username": account.username,
        "password": account.password,
    }


def is_authenticated(api):
    reply = api.call("me")
    assert reply.status < 500, f"{reply}: profile request failed"
    return reply.ok


@pytest.mark.check("FUNC-01.register")
def test_register(anonymous, new_account):
    anonymous.expect("register", **credentials(new_account("register")))


@pytest.mark.check("FUNC-01.login")
def test_login_from_a_fresh_client(anonymous, new_account):
    account = credentials(new_account("login"))
    with prerequisite("register an account"):
        anonymous.clone(authenticated=False).expect("register", **account)
    anonymous.adopt_token(anonymous.expect("login", **account))
    assert is_authenticated(anonymous), "the login did not establish a session"


@pytest.mark.check("FUNC-01.profile")
def test_profile(owner):
    email = owner.api.record("me").get("email")
    if email is None:
        raise shape_error(owner.api.adapter, "the profile exposes no email address")
    assert str(email).lower() == owner.account.email


@pytest.mark.check("FUNC-01.invalid-login")
def test_wrong_password_is_rejected(owner, anonymous):
    account = {**credentials(owner.account), "password": "Wrong-password-0!"}
    reply = anonymous.call("login", **account)
    assert reply.status in (400, 401, 403, 422), f"{reply} for a wrong password"
    assert not is_authenticated(anonymous), "a rejected login established a session"


@pytest.mark.check("FUNC-01.session-persistence")
def test_session_survives_new_connections(owner):
    clone = owner.api.clone()
    assert is_authenticated(clone), "the session is bound to a single connection"
    clone.close()


@pytest.mark.check("FUNC-01.logout")
def test_logout_invalidates_the_session(open_lab):
    lab = open_lab("logout")
    stolen = lab.api.clone()
    with prerequisite("use the session before logging out"):
        assert is_authenticated(stolen)
    lab.api.expect("logout")
    assert not is_authenticated(stolen), "the session is still valid after logout"
