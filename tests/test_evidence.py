import json

from chronos_evaluator.evidence import EvidenceRecorder, file_digest

SECRET = "Generated-Secret-123!"


def test_credentials_are_never_written(tmp_path):
    recorder = EvidenceRecorder(tmp_path)
    recorder.redactor.register(SECRET)
    recorder.begin("FUNC-01.login")
    recorder.exchange(
        method="POST",
        path=f"/api/v1/auth/login?echo={SECRET}",
        request_body={"email": "a@example.test", "password": "other-password"},
        status=200,
        headers=[
            ("Set-Cookie", "sid=abcdef123456; HttpOnly; SameSite=Lax"),
            ("Authorization", "Bearer abcdef"),
            ("Content-Type", "application/json"),
        ],
        response_text=json.dumps({"access_token": "abcdef", "note": f"hello {SECRET}"}),
        duration_ms=1.23456,
    )
    reference = recorder.references("FUNC-01.login")[0]
    text = (tmp_path / reference.path).read_text(encoding="utf-8")
    for secret in (SECRET, "other-password", "abcdef"):
        assert secret not in text
    # Names and attributes remain because they are the evidence of the cookie policy.
    assert "sid=[redacted]; HttpOnly; SameSite=Lax" in text
    assert "a@example.test" in text
    assert reference.sha256 == file_digest(tmp_path / reference.path)


def test_large_and_malformed_bodies_are_bounded(tmp_path):
    recorder = EvidenceRecorder(tmp_path)
    recorder.begin("large")
    common = {"method": "GET", "path": "/", "request_body": None, "status": 200, "headers": []}
    recorder.exchange(**common, response_text=json.dumps(["x" * 100] * 5000), duration_ms=1)
    recorder.exchange(**common, response_text="<html>not json", duration_ms=1)
    path = tmp_path / recorder.references("large")[0].path
    lines = path.read_text(encoding="utf-8").splitlines()
    assert len(lines[0]) < 40_000
    assert json.loads(lines[0])["response"]["body"]["characters"] > 500_000
    assert json.loads(lines[1])["response"]["body"] == "<html>not json"
