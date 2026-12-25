import json

import pytest

from chronos_evaluator.results import Attribution, Status
from chronos_evaluator.rubric import Suite
from chronos_evaluator.static_analysis import CHECKS, run_static_analysis


def analyse(source):
    return {item.check_id: item for item in run_static_analysis(source, CHECKS).results}


def edit(source, name, old, new):
    path = source / name
    text = path.read_text(encoding="utf-8")
    assert old in text
    path.write_text(text.replace(old, new), encoding="utf-8")


def test_every_static_check_of_the_rubric_is_implemented(rubric):
    assert {c.id for c in rubric.checks() if c.suite is Suite.STATIC} == set(CHECKS)


def test_a_conforming_tree_passes_every_check(source):
    unexpected = {k: v.message for k, v in analyse(source).items() if v.status != Status.PASSED}
    assert unexpected == {}


FAILED, PARTIAL, REVIEW = Status.FAILED, Status.PARTIALLY_PASSED, Status.REQUIRES_MANUAL_REVIEW


@pytest.mark.parametrize(
    ("check", "status", "name", "old", "new"),
    [
        ("ARCH-01.go-version", FAILED, "backend/go.mod", "go 1.26", "go 1.21"),
        ("ARCH-01.backend-stack", PARTIAL, "backend/go.mod", "gin-gonic/gin", "labstack/echo"),
        ("ARCH-01.frontend-stack", PARTIAL, "frontend/package.json", "recharts", "victory"),
        ("ARCH-01.postgres-version", FAILED, "compose.yaml", "postgres:17", "postgres:16"),
        (
            "ARCH-01.no-prohibited-infrastructure",
            FAILED,
            "backend/go.mod",
            "github.com/jackc/pgx/v5 v5.7.0",
            "github.com/redis/go-redis/v9 v9.0.0",
        ),
        (
            "ARCH-02.engine-isolation",
            REVIEW,
            "backend/internal/simulation/engine.go",
            '"sort"',
            '"net/http"',
        ),
        (
            "ARCH-05.schema-constraints",
            PARTIAL,
            "backend/migrations/0001_init.sql",
            "UNIQUE",
            "",
        ),
        ("ARCH-07.typescript-strict", FAILED, "frontend/tsconfig.json", "true", "false"),
        ("ARCH-08.openapi-coverage", PARTIAL, "docs/openapi.json", "/compare", "/other"),
        ("SEC-06.password-hashing", REVIEW, "backend/internal/auth/hash.go", "argon2", "md4"),
        ("TEST-05.ci-workflow", PARTIAL, ".github/workflows/ci.yml", "go test", "echo"),
        ("DEP-01.published-port", FAILED, "compose.yaml", "127.0.0.1:${", "${"),
        ("DEP-01.health-checks", FAILED, "compose.yaml", "healthcheck:", "other:"),
        ("DEP-01.resource-limits", PARTIAL, "compose.yaml", '"0.25"', '"2.0"'),
        ("DEP-01.resource-limits", REVIEW, "compose.yaml", '"0.25"', '"${WEB_CPUS:-0.25}"'),
        ("DEP-02.multi-stage", PARTIAL, "backend/Dockerfile", "FROM golang:1.26 AS build\n", ""),
        ("DEP-02.non-root", PARTIAL, "backend/Dockerfile", "USER 10001", "USER root"),
        ("DEP-04.environment-template", PARTIAL, ".env.example", "POSTGRES_PASSWORD", "OTHER"),
        ("DEP-04.required-documents", PARTIAL, "README.md", "word ", ""),
    ],
)  # fmt: skip
def test_defects_are_detected(source, check, status, name, old, new):
    edit(source, name, old, new)
    result = analyse(source)[check]
    assert (result.status, result.message != "") == (status, True)


def test_forbidden_container_options_and_public_database(source):
    edit(
        source,
        "compose.yaml",
        "    image: postgres:17-alpine",
        "    image: postgres:17-alpine\n    container_name: db\n    privileged: true\n"
        "    network_mode: host\n    ports: ['5432:5432']",
    )
    results = analyse(source)
    assert results["DEP-01.database-private"].status == FAILED
    message = results["DEP-01.forbidden-options"].message
    assert all(term in message for term in ("container_name", "privileged", "host networking"))


def test_suspected_secrets_are_located_but_never_quoted(source):
    secret = "-----BEGIN " + "PRIVATE KEY-----\nQUJDREVGR0g="
    (source / "backend" / "key.go").write_text(f"const key = `{secret}`\n", encoding="utf-8")
    (source / ".env").write_text("PASSWORD=hunter2hunter2\n", encoding="utf-8")
    result = analyse(source)["SEC-06.no-committed-secrets"]
    assert result.status == REVIEW
    assert "backend/key.go:1" in result.message
    assert ".env" in result.message
    assert "hunter2" not in result.model_dump_json()
    assert "QUJD" not in result.model_dump_json()


def test_sql_built_from_strings_requires_review(source):
    code = 'q := "SELECT * FROM users WHERE id = " + id\n'
    (source / "backend" / "query.go").write_text(code, encoding="utf-8")
    assert analyse(source)["SEC-06.sql-construction"].status == REVIEW


def test_an_empty_tree_fails_without_evaluator_errors(tmp_path):
    results = analyse(tmp_path)
    assert Status.INFRASTRUCTURE_ERROR not in {item.status for item in results.values()}
    assert Status.PASSED not in {
        item.status for key, item in results.items() if key != "SEC-06.no-committed-secrets"
    }


def test_unexpected_structures_are_attributed_to_the_evaluator(source):
    (source / "compose.yaml").write_text("services: {backend: text}", encoding="utf-8")
    result = analyse(source)["DEP-01.forbidden-options"]
    assert result.status == Status.INFRASTRUCTURE_ERROR
    assert result.attribution == Attribution.EVALUATOR


def test_symlinks_are_not_followed(source, tmp_path):
    outside = tmp_path / "outside.json"
    outside.write_text(json.dumps({"dependencies": {"redis": "1"}}), encoding="utf-8")
    (source / "frontend" / "linked").mkdir()
    (source / "frontend" / "linked" / "package.json").symlink_to(outside)
    assert analyse(source)["ARCH-01.no-prohibited-infrastructure"].status == Status.PASSED
