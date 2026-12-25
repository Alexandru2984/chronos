import json
from pathlib import Path

import pytest

from chronos_evaluator.adapter import MANDATED_ENDPOINTS
from chronos_evaluator.rubric import Rubric, load_rubric

COMPOSE = """
services:
  backend:
    build: ./backend
    healthcheck: {test: ["CMD", "/app/healthcheck"]}
    depends_on:
      postgres: {condition: service_healthy}
    environment: {DATABASE_URL: "postgres://chronos:${POSTGRES_PASSWORD}@postgres/chronos"}
    deploy: {resources: {limits: {cpus: "1.0", memory: 512M}}}
  frontend:
    build: ./frontend
    healthcheck: {test: ["CMD", "wget", "-q", "http://127.0.0.1:8080/"]}
    ports: ["127.0.0.1:${CHRONOS_PORT:-8080}:8080"]
    deploy: {resources: {limits: {cpus: "0.25", memory: 128M}}}
  postgres:
    image: postgres:17-alpine
    healthcheck: {test: ["CMD-SHELL", "pg_isready"]}
    volumes: [data:/var/lib/postgresql/data]
    deploy: {resources: {limits: {cpus: "0.50", memory: 512M}}}
volumes: {data: {}}
"""


@pytest.fixture(scope="session")
def rubric() -> Rubric:
    return load_rubric()


@pytest.fixture
def source(tmp_path: Path) -> Path:
    """Minimal source tree that satisfies every static check."""
    paths: dict[str, dict[str, object]] = {}
    for method, route in MANDATED_ENDPOINTS.values():
        paths.setdefault(route, {})[method.lower()] = {"responses": {}}
    prose = "word " * 60
    dockerfile = "FROM golang:1.26 AS build\nFROM scratch\nCOPY --from=build /a /a\nUSER 10001\n"
    files = {
        "compose.yaml": COMPOSE,
        ".env.example": "CHRONOS_PORT=8080\nPOSTGRES_PASSWORD=change-me\n",
        "README.md": prose,
        "docs/architecture.md": prose,
        "docs/api.md": prose,
        "docs/simulation-engine.md": prose,
        "docs/limitations.md": prose,
        "docs/deployment.md": prose,
        "docs/testing.md": prose,
        "docs/security.md": prose,
        "docs/openapi.json": json.dumps({"openapi": "3.1.0", "paths": paths}),
        "backend/Dockerfile": dockerfile,
        "backend/go.mod": (
            "module example\n\ngo 1.26\n\nrequire (\n\tgithub.com/gin-gonic/gin v1.11.0\n"
            "\tgithub.com/jackc/pgx/v5 v5.7.0\n)\n"
        ),
        "backend/go.sum": "",
        "backend/internal/simulation/engine.go": 'package simulation\n\nimport "sort"\n',
        "backend/internal/auth/hash.go": 'import "golang.org/x/crypto/argon2"\n',
        "backend/migrations/0001_init.sql": (
            "CREATE TABLE a (id int UNIQUE, b int REFERENCES b, CHECK (id > 0));\n"
            "CREATE INDEX i ON a (b);\n"
        ),
        "frontend/Dockerfile": dockerfile,
        "frontend/package-lock.json": "{}",
        "frontend/package.json": json.dumps(
            {
                "dependencies": {"react": "19", "@xyflow/react": "12", "recharts": "3"},
                "devDependencies": {
                    name: "1"
                    for name in ("typescript", "vite", "tailwindcss", "vitest", "@playwright/test")
                },
            }
        ),
        "frontend/tsconfig.json": '{\n  // strict\n  "compilerOptions": {"strict": true,},\n}',
        ".github/workflows/ci.yml": "run: go test ./...\nrun: npx vitest run\nrun: npx tsc\n",
    }
    root = tmp_path / "source"
    for name, content in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    return root
