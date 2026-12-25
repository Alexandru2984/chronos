"""Objective source checks. Files are only read; participant code is never executed.

Heuristics that cannot prove a violation report `requires_manual_review` instead of a failure.
"""

from __future__ import annotations

import json
import re
from collections.abc import Callable, Iterable, Iterator
from functools import cached_property
from pathlib import Path
from typing import Any

import yaml

from chronos_evaluator.adapter import MANDATED_ENDPOINTS
from chronos_evaluator.outcomes import NeedsReview, Outcome, Partial, ParticipantFailure, proportion
from chronos_evaluator.results import (
    Attribution,
    CheckResult,
    EvidenceRef,
    Status,
    SuiteResult,
    SuiteState,
)
from chronos_evaluator.rubric import Suite

MAX_FILE_BYTES = 2 * 1024 * 1024
MAX_FILES = 20_000
IGNORED_DIRECTORIES = {".git", "node_modules", "vendor", "dist", "build", "coverage", ".cache"}

REQUIRED_DOCUMENTS = (
    "README.md",
    "docs/architecture.md",
    "docs/simulation-engine.md",
    "docs/api.md",
    "docs/deployment.md",
    "docs/testing.md",
    "docs/security.md",
    "docs/limitations.md",
)
PROHIBITED_DEPENDENCIES = re.compile(
    r"redis|kafka|sarama|mongo|rabbitmq|amqp|nats-io|elasticsearch|openai|anthropic|"
    r"generative-ai|cohere|mistral|langchain",
    re.I,
)
PROHIBITED_IMAGES = re.compile(r"redis|valkey|kafka|zookeeper|mongo|rabbitmq|nats|elastic", re.I)
HTTP_OR_DATABASE_IMPORT = re.compile(
    r'"(net/http|database/sql|github\.com/gin-gonic/[^"]+|github\.com/jackc/pgx[^"]*)"'
)
ENGINE_DIRECTORY = re.compile(r"^(sim|simulation|simulator|engine|simengine|simulationengine)$")
PASSWORD_HASHING = re.compile(r"golang\.org/x/crypto/(argon2|bcrypt|scrypt)|alexedwards/argon2id")
SECRET_PATTERNS = {
    "private key": re.compile(r"-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----"),
    "cloud access key": re.compile(r"\bAKIA[0-9A-Z]{16}\b"),
    "GitHub token": re.compile(r"\bgh[pousr]_[A-Za-z0-9]{36,}\b"),
    "Slack token": re.compile(r"\bxox[abprs]-[A-Za-z0-9-]{10,}"),
    "API key": re.compile(r"\bsk-[A-Za-z0-9_-]{32,}\b"),
}
SQL_KEYWORDS = r"(?:SELECT\s|INSERT\s+INTO|UPDATE\s+\w+\s+SET|DELETE\s+FROM)"
SQL_STRING_BUILDING = re.compile(
    rf"Sprintf\(\s*[`\"][^`\"]*{SQL_KEYWORDS}|[`\"][^`\"\n]*{SQL_KEYWORDS}[^`\"\n]*[`\"]\s*\+", re.I
)
VARIABLE = re.compile(r"\$\{(\w+)|(?<!\$)\$(\w+)")


class SourceTree:
    """Read-only, bounded view of a participant checkout."""

    def __init__(self, root: Path) -> None:
        self.root = root.resolve()
        if not self.root.is_dir():
            raise ValueError(f"source directory {root} does not exist")

    @cached_property
    def files(self) -> list[Path]:
        found: list[Path] = []
        for directory, directories, names in self.root.walk(follow_symlinks=False):
            directories[:] = sorted(set(directories) - IGNORED_DIRECTORIES)
            for name in sorted(names):
                path = directory / name
                if path.is_symlink() or not path.is_file():
                    continue
                found.append(path.relative_to(self.root))
                if len(found) > MAX_FILES:
                    raise ValueError(f"more than {MAX_FILES} source files")
        return found

    def read(self, path: Path | str) -> str:
        target = self.root / path
        if target.is_symlink() or not target.is_file() or target.stat().st_size > MAX_FILE_BYTES:
            return ""
        return target.read_text(encoding="utf-8", errors="replace")

    def exists(self, path: str) -> bool:
        return Path(path) in self.files

    def matching(self, pattern: str) -> list[Path]:
        return [path for path in self.files if path.full_match(pattern)]

    def grep(self, paths: Iterable[Path], pattern: re.Pattern[str]) -> Iterator[tuple[Path, int]]:
        for path in paths:
            text = self.read(path)
            for match in pattern.finditer(text):
                yield path, text.count("\n", 0, match.start()) + 1

    # --- Parsed project files --------------------------------------------------------------

    @cached_property
    def go_modules(self) -> str:
        modules = self.matching("**/go.mod")
        if not modules:
            raise ParticipantFailure("no go.mod found")
        return "\n".join(self.read(path) for path in modules)

    @cached_property
    def node_dependencies(self) -> dict[str, str]:
        manifests = self.matching("**/package.json")
        if not manifests:
            raise ParticipantFailure("no package.json found")
        merged: dict[str, str] = {}
        for path in manifests:
            try:
                document = json.loads(self.read(path))
            except ValueError as error:
                raise ParticipantFailure(f"{path} is not valid JSON") from error
            for section in ("dependencies", "devDependencies"):
                merged.update(document.get(section) or {})
        return merged

    @cached_property
    def compose(self) -> dict[str, Any]:
        if not self.exists("compose.yaml"):
            raise ParticipantFailure("no root-level compose.yaml found")
        try:
            document = yaml.safe_load(self.read("compose.yaml"))
        except yaml.YAMLError as error:
            raise ParticipantFailure("compose.yaml is not valid YAML") from error
        if not isinstance(document, dict) or not isinstance(document.get("services"), dict):
            raise ParticipantFailure("compose.yaml defines no services")
        return document

    @property
    def services(self) -> dict[str, dict[str, Any]]:
        return {name: value or {} for name, value in self.compose["services"].items()}

    @property
    def database_services(self) -> dict[str, dict[str, Any]]:
        return {k: v for k, v in self.services.items() if "postgres" in str(v.get("image", ""))}

    @property
    def dockerfiles(self) -> list[Path]:
        return [path for path in self.files if re.match(r"(.+\.)?Dockerfile(\..+)?$", path.name)]

    @cached_property
    def migrations(self) -> list[Path]:
        versioned = re.compile(r"^(?:V|v)?\d+.*\.sql$")
        return [path for path in self.files if versioned.match(path.name)]

    @cached_property
    def openapi(self) -> tuple[Path, dict[str, Any]]:
        candidates = [
            path
            for path in self.files
            if path.suffix in (".yaml", ".yml", ".json")
            and re.search(r"openapi|swagger", path.as_posix(), re.I)
        ]
        for path in candidates:
            try:
                document = yaml.safe_load(self.read(path))
            except yaml.YAMLError:
                continue
            if isinstance(document, dict) and "openapi" in document and document.get("paths"):
                return path, document
        raise ParticipantFailure("no parseable OpenAPI 3 document found")


Finding = tuple[str, list[str]]
CheckFunction = Callable[[SourceTree], Finding]
CHECKS: dict[str, CheckFunction] = {}


def static_check(check_id: str) -> Callable[[CheckFunction], CheckFunction]:
    def register(function: CheckFunction) -> CheckFunction:
        CHECKS[check_id] = function
        return function

    return register


# --- Technology stack -------------------------------------------------------------------------


@static_check("ARCH-01.backend-stack")
def backend_stack(tree: SourceTree) -> Finding:
    modules = {
        "Go module": "module ",
        "Gin": "github.com/gin-gonic/gin ",
        "pgx": "github.com/jackc/pgx/",
    }
    proportion({name: key in tree.go_modules for name, key in modules.items()}, "technologies")
    return "Go, Gin and pgx are declared", [str(p) for p in tree.matching("**/go.mod")]


@static_check("ARCH-01.go-version")
def go_version(tree: SourceTree) -> Finding:
    versions = re.findall(r"^go (\d+\.\d+)", tree.go_modules, re.M)
    if not versions or any(version != "1.26" for version in versions):
        raise ParticipantFailure(f"go.mod targets Go {versions or 'nothing'} instead of 1.26")
    return "go.mod targets Go 1.26", [str(p) for p in tree.matching("**/go.mod")]


@static_check("ARCH-01.frontend-stack")
def frontend_stack(tree: SourceTree) -> Finding:
    names = tree.node_dependencies
    required = {
        "React": ("react",),
        "TypeScript": ("typescript",),
        "Vite": ("vite",),
        "Tailwind CSS": ("tailwindcss",),
        "React Flow": ("@xyflow/react", "reactflow"),
        "Recharts": ("recharts",),
        "Vitest": ("vitest",),
        "Playwright": ("@playwright/test", "playwright"),
    }
    present = {name: any(item in names for item in options) for name, options in required.items()}
    proportion(present, "technologies")
    return "all frontend technologies are declared", [
        str(path) for path in tree.matching("**/package.json")
    ]


@static_check("ARCH-01.postgres-version")
def postgres_version(tree: SourceTree) -> Finding:
    images = [str(service["image"]) for service in tree.database_services.values()]
    if not images:
        raise ParticipantFailure("compose.yaml defines no PostgreSQL image")
    if not all(re.search(r"postgres:17(\D|$)", image) for image in images):
        raise ParticipantFailure(f"PostgreSQL 17 is required, found {', '.join(images)}")
    return f"database image {', '.join(images)}", ["compose.yaml"]


@static_check("ARCH-01.no-prohibited-infrastructure")
def no_prohibited_infrastructure(tree: SourceTree) -> Finding:
    direct = [line for line in tree.go_modules.splitlines() if "// indirect" not in line]
    found = [line.strip() for line in direct if PROHIBITED_DEPENDENCIES.search(line)]
    found += [name for name in tree.node_dependencies if PROHIBITED_DEPENDENCIES.search(name)]
    images = (str(service.get("image", "")) for service in tree.services.values())
    found += [image for image in images if PROHIBITED_IMAGES.search(image)]
    if found:
        raise ParticipantFailure(f"prohibited dependencies: {', '.join(found)}")
    return "no prohibited dependency declared", ["compose.yaml"]


# --- Architecture -----------------------------------------------------------------------------


@static_check("ARCH-02.engine-isolation")
def engine_isolation(tree: SourceTree) -> Finding:
    engine = [
        path
        for path in tree.matching("**/*.go")
        if not path.name.endswith("_test.go")
        and any(ENGINE_DIRECTORY.match(part.lower()) for part in path.parent.parts)
    ]
    if not engine:
        raise NeedsReview("no package is recognisable as the simulation engine by its name")
    violations = [f"{p}:{line}" for p, line in tree.grep(engine, HTTP_OR_DATABASE_IMPORT)]
    if violations:
        # The directory may also contain job orchestration, so a reviewer must confirm.
        raise NeedsReview(f"engine packages import HTTP or database code: {violations[:10]}")
    return f"{len(engine)} engine files are free of HTTP and database imports", [
        str(path) for path in engine[:20]
    ]


@static_check("ARCH-05.versioned-migrations")
def versioned_migrations(tree: SourceTree) -> Finding:
    if not tree.migrations:
        raise ParticipantFailure("no versioned SQL migration files found")
    return f"{len(tree.migrations)} versioned migration files", [str(p) for p in tree.migrations]


@static_check("ARCH-05.schema-constraints")
def schema_constraints(tree: SourceTree) -> Finding:
    sql = "\n".join(tree.read(path) for path in tree.migrations).upper()
    if not sql:
        raise ParticipantFailure("no migrations to inspect")
    present = {
        "foreign keys": "REFERENCES" in sql,
        "unique constraints": "UNIQUE" in sql,
        "indexes": "CREATE INDEX" in sql or "CREATE UNIQUE INDEX" in sql,
        "check constraints": bool(re.search(r"\bCHECK\s*\(", sql)),
    }
    proportion(present, "constraint kinds")
    return "all constraint kinds are used", [str(path) for path in tree.migrations]


def _json_with_comments(text: str) -> Any:
    # Strings are matched first so that comment markers inside them are preserved.
    pattern = re.compile(r'("(?:\\.|[^"\\])*")|//[^\n]*|/\*.*?\*/', re.S)
    stripped = pattern.sub(lambda match: match[1] or "", text)
    return json.loads(re.sub(r",(\s*[}\]])", r"\1", stripped))


@static_check("ARCH-07.typescript-strict")
def typescript_strict(tree: SourceTree) -> Finding:
    strict, disabled = [], []
    for path in tree.matching("**/tsconfig*.json"):
        try:
            options = _json_with_comments(tree.read(path)).get("compilerOptions") or {}
        except (ValueError, AttributeError):
            continue
        if options.get("strict") is True:
            strict.append(str(path))
        if options.get("strict") is False:
            disabled.append(str(path))
    if disabled or not strict:
        raise ParticipantFailure(f"strict mode is not enabled ({disabled or 'no strict option'})")
    return "TypeScript strict mode is enabled", strict


@static_check("ARCH-07.lockfiles")
def lockfiles(tree: SourceTree) -> Finding:
    node = ("package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock")
    names = {path.name for path in tree.files}
    present = {"Go (go.sum)": "go.sum" in names, "Node": any(name in names for name in node)}
    proportion(present, "lock files")
    return "Go and Node lock files are committed", sorted(names & {"go.sum", *node})


@static_check("ARCH-08.openapi-present")
def openapi_present(tree: SourceTree) -> Finding:
    path, document = tree.openapi
    return f"OpenAPI {document['openapi']} with {len(document['paths'])} paths", [str(path)]


@static_check("ARCH-08.openapi-coverage")
def openapi_coverage(tree: SourceTree) -> Finding:
    path, document = tree.openapi

    def normalise(value: str) -> str:
        return re.sub(r"\{[^}]+\}", "{}", value).rstrip("/")

    prefixes = [""]
    for server in document.get("servers") or []:
        url = str(server.get("url", "")) if isinstance(server, dict) else ""
        prefixes.append(re.sub(r"^https?://[^/]+", "", url).rstrip("/"))
    documented = {
        (method.upper(), normalise(prefix + str(route)))
        for route, operations in document["paths"].items()
        if isinstance(operations, dict)
        for method in operations
        for prefix in prefixes
    }
    present = {
        f"{method} {route}": (method, normalise(route)) in documented
        for method, route in MANDATED_ENDPOINTS.values()
    }
    proportion(present, "mandated operations")
    return f"all {len(present)} mandated operations are documented", [str(path)]


# --- Security practices -----------------------------------------------------------------------


@static_check("SEC-06.password-hashing")
def password_hashing(tree: SourceTree) -> Finding:
    sources = [p for p in tree.matching("**/*.go") if not p.name.endswith("_test.go")]
    found = [f"{path}:{line}" for path, line in tree.grep(sources, PASSWORD_HASHING)]
    if not found:
        raise NeedsReview("no well-known password hashing library is imported")
    return "a dedicated password hashing algorithm is imported", found


@static_check("SEC-06.no-committed-secrets")
def no_committed_secrets(tree: SourceTree) -> Finding:
    environment = [
        str(path)
        for path in tree.files
        if re.match(r"\.env(\..+)?$", path.name)
        and not re.search(r"example|sample|template", path.name)
    ]
    # Locations only: values must never reach a report.
    found = [
        f"{name} at {path}:{line}"
        for name, pattern in SECRET_PATTERNS.items()
        for path, line in tree.grep(tree.files, pattern)
    ]
    if environment or found:
        raise NeedsReview(f"possible committed secrets: {', '.join([*environment, *found][:20])}")
    return f"{len(tree.files)} files contain no recognised secret", []


@static_check("SEC-06.sql-construction")
def sql_construction(tree: SourceTree) -> Finding:
    sources = [p for p in tree.matching("**/*.go") if not p.name.endswith("_test.go")]
    if not sources:
        raise ParticipantFailure("no Go sources found")
    found = [f"{path}:{line}" for path, line in tree.grep(sources, SQL_STRING_BUILDING)]
    if found:
        raise NeedsReview(f"SQL is assembled from strings at {', '.join(found[:20])}")
    return f"{len(sources)} Go files contain no SQL string construction", []


# --- Continuous integration -------------------------------------------------------------------


@static_check("TEST-05.ci-workflow")
def ci_workflow(tree: SourceTree) -> Finding:
    workflows = [p for p in tree.matching(".github/workflows/*") if p.suffix in (".yml", ".yaml")]
    if not workflows:
        raise ParticipantFailure("no GitHub Actions workflow found")
    text = "\n".join(tree.read(path) for path in workflows)
    present = {
        "backend tests": bool(re.search(r"go test", text)),
        "frontend tests": bool(re.search(r"vitest|npm (run )?test|pnpm (run )?test", text)),
        "type check or build": bool(re.search(r"tsc|typecheck|run build", text)),
    }
    proportion(present, "commands in workflows")
    return "workflows run backend and frontend checks", [str(path) for path in workflows]


# --- Deployment contract ----------------------------------------------------------------------


@static_check("DEP-01.compose-file")
def compose_file(tree: SourceTree) -> Finding:
    if not tree.database_services or len(tree.services) < 2:
        raise ParticipantFailure("compose.yaml does not define an application with PostgreSQL")
    return f"services: {', '.join(tree.services)}", ["compose.yaml"]


def _published(service: dict[str, Any]) -> list[tuple[str, str, str]]:
    """(host address, host port, container port) of every published port."""
    ports = []
    for entry in service.get("ports") or []:
        if isinstance(entry, dict):
            address = str(entry.get("host_ip", ""))
            ports.append((address, str(entry.get("published", "")), str(entry.get("target", ""))))
            continue
        # Colons inside interpolations such as ${CHRONOS_PORT:-8080} are not separators.
        parts = re.split(r":(?![^{]*\})", str(entry).split("/")[0])
        address, host, container = ["", "", *parts][-3:]
        ports.append((address, host, container))
    return ports


@static_check("DEP-01.published-port")
def published_port(tree: SourceTree) -> Finding:
    published = [port for service in tree.services.values() for port in _published(service)]
    if len(published) != 1:
        raise ParticipantFailure(f"expected one published port, found {len(published)}")
    address, host, container = published[0]
    problems = []
    if address != "127.0.0.1":
        problems.append(f"bound to {address or 'all interfaces'} instead of 127.0.0.1")
    if "CHRONOS_PORT" not in host:
        problems.append("the host port is not configured through CHRONOS_PORT")
    if container != "8080":
        problems.append(f"internal port {container} instead of 8080")
    if problems:
        raise ParticipantFailure("; ".join(problems))
    return "127.0.0.1:${CHRONOS_PORT} is published to port 8080", ["compose.yaml"]


@static_check("DEP-01.database-private")
def database_private(tree: SourceTree) -> Finding:
    if not tree.database_services:
        raise ParticipantFailure("compose.yaml defines no PostgreSQL service")
    exposed = [name for name, service in tree.database_services.items() if service.get("ports")]
    if exposed:
        raise ParticipantFailure(f"database ports are published by {', '.join(exposed)}")
    return "the database is only reachable inside the Compose network", ["compose.yaml"]


@static_check("DEP-01.forbidden-options")
def forbidden_options(tree: SourceTree) -> Finding:
    problems = []
    for name, service in tree.services.items():
        for option in ("container_name", "privileged"):
            if service.get(option):
                problems.append(f"{name}: {option}")
        if service.get("network_mode") == "host":
            problems.append(f"{name}: host networking")
        for volume in service.get("volumes") or []:
            source = volume.get("source") if isinstance(volume, dict) else str(volume).split(":")[0]
            if "docker.sock" in str(volume):
                problems.append(f"{name}: Docker socket")
            elif str(source).startswith(("/", "~", "..")):
                problems.append(f"{name}: host directory {source}")
    for kind in ("networks", "volumes"):
        for name, value in (tree.compose.get(kind) or {}).items():
            if isinstance(value, dict) and value.get("external"):
                problems.append(f"external {kind[:-1]} {name}")
    if problems:
        raise ParticipantFailure(", ".join(problems))
    return "no forbidden container option is used", ["compose.yaml"]


def _long_running(tree: SourceTree) -> dict[str, dict[str, Any]]:
    """Services excluding one-shot jobs such as migrations."""
    completed = {
        name
        for service in tree.services.values()
        if isinstance(service.get("depends_on"), dict)
        for name, condition in service["depends_on"].items()
        if (condition or {}).get("condition") == "service_completed_successfully"
    }
    return {name: value for name, value in tree.services.items() if name not in completed}


@static_check("DEP-01.health-checks")
def health_checks(tree: SourceTree) -> Finding:
    dockerfiles = {str(path.parent): tree.read(path) for path in tree.dockerfiles}

    def covered(service: dict[str, Any]) -> bool:
        if service.get("healthcheck"):
            return not (service["healthcheck"] or {}).get("disable")
        build = service.get("build")
        context = build.get("context", ".") if isinstance(build, dict) else build
        text = dockerfiles.get(str(Path(str(context)))) if context else None
        return bool(text and re.search(r"^HEALTHCHECK (?!NONE)", text, re.M))

    proportion({n: covered(s) for n, s in _long_running(tree).items()}, "services checked")
    return "every long-running service has a health check", ["compose.yaml"]


def _raw_limits(service: dict[str, Any]) -> tuple[Any, str]:
    limits = ((service.get("deploy") or {}).get("resources") or {}).get("limits") or {}
    memory = limits.get("memory", service.get("mem_limit", "")) or ""
    return limits.get("cpus", service.get("cpus")), str(memory)


def _limits(service: dict[str, Any]) -> tuple[float | None, float | None]:
    cpu, memory = _raw_limits(service)
    match = re.fullmatch(r"(\d+(?:\.\d+)?)\s*([kmg])i?b?", memory.lower())
    mebibytes = float(match[1]) * {"k": 1 / 1024, "m": 1, "g": 1024}[match[2]] if match else None
    try:
        return (float(cpu) if cpu is not None else None), mebibytes
    except ValueError:
        return None, mebibytes


@static_check("DEP-01.resource-limits")
def resource_limits(tree: SourceTree) -> Finding:
    """Compared as a multiset because service names are not specified."""
    configured = [_limits(service) for service in tree.services.values()]
    mandated = {"backend": (1.0, 512.0), "frontend": (0.25, 128.0), "PostgreSQL": (0.5, 512.0)}
    present = {}
    for name, limits in mandated.items():
        present[name] = limits in configured
        if present[name]:
            configured.remove(limits)
    interpolated = any("$" in str(_raw_limits(service)) for service in tree.services.values())
    if not all(present.values()) and interpolated:
        raise NeedsReview(f"limits are interpolated; literal matches: {present}")
    proportion(present, "mandated limits")
    return "all mandated CPU and memory limits are configured", ["compose.yaml"]


def _stages(text: str) -> list[str]:
    return re.findall(r"^FROM\s+(?:--\S+\s+)*(\S+)", text, re.M | re.I)


@static_check("DEP-02.multi-stage")
def multi_stage(tree: SourceTree) -> Finding:
    if not tree.dockerfiles:
        raise ParticipantFailure("no Dockerfile found")
    stages = {str(path): len(_stages(tree.read(path))) > 1 for path in tree.dockerfiles}
    proportion(stages, "Dockerfiles")
    return "every Dockerfile uses several stages", list(stages)


@static_check("DEP-02.non-root")
def non_root(tree: SourceTree) -> Finding:
    if not tree.dockerfiles:
        raise ParticipantFailure("no Dockerfile found")

    def runs_unprivileged(path: Path) -> bool:
        text = tree.read(path)
        base = _stages(text)[-1] if _stages(text) else ""
        final = re.split(r"^FROM\s", text, flags=re.M | re.I)[-1]
        users = re.findall(r"^USER\s+(\S+)", final, re.M | re.I)
        if users:
            return users[-1].split(":")[0] not in ("root", "0")
        return "nonroot" in base or "unprivileged" in base

    proportion({str(p): runs_unprivileged(p) for p in tree.dockerfiles}, "Dockerfiles")
    return "every final stage runs as a non-root user", [str(p) for p in tree.dockerfiles]


@static_check("DEP-04.required-documents")
def required_documents(tree: SourceTree) -> Finding:
    present = {name: len(tree.read(name).split()) >= 50 for name in REQUIRED_DOCUMENTS}
    try:
        present["OpenAPI specification"] = bool(tree.openapi)
    except ParticipantFailure:
        present["OpenAPI specification"] = False
    proportion(present, "required documents")
    return "all required documents are present", list(REQUIRED_DOCUMENTS)


@static_check("DEP-04.environment-template")
def environment_template(tree: SourceTree) -> Finding:
    if not tree.exists(".env.example"):
        raise ParticipantFailure("no .env.example found")
    documented = set(re.findall(r"^\s*#?\s*(\w+)=", tree.read(".env.example"), re.M))
    _ = tree.compose
    used = {first or second for first, second in VARIABLE.findall(tree.read("compose.yaml"))}
    proportion({name: name in documented for name in sorted(used | {"CHRONOS_PORT"})}, "variables")
    return f"all {len(used)} Compose variables are documented", [".env.example", "compose.yaml"]


# --- Runner -----------------------------------------------------------------------------------


def run_static_analysis(source: Path, selected: Iterable[str]) -> SuiteResult:
    tree = SourceTree(source)
    chosen = set(selected)
    results = []
    for check_id, function in CHECKS.items():
        if check_id not in chosen:
            continue
        status, fraction, attribution = Status.PASSED, 1.0, None
        references: list[str] = []
        try:
            message, references = function(tree)
        except Outcome as error:
            status, attribution, message = error.status, error.attribution, str(error)
            fraction = error.fraction if isinstance(error, Partial) else None  # type: ignore[assignment]
            if status is Status.FAILED:
                fraction = 0.0
        except Exception as error:  # defects here must never count against a participant
            status, attribution = Status.INFRASTRUCTURE_ERROR, Attribution.EVALUATOR
            fraction, message = None, f"evaluator error {type(error).__name__}: {error}"  # type: ignore[assignment]
        results.append(
            CheckResult(
                check_id=check_id,
                suite=Suite.STATIC,
                status=status,
                fraction=fraction,
                attribution=attribution,
                message=message,
                evidence=[
                    EvidenceRef(kind="source_reference", description=reference)
                    for reference in references[:50]
                ],
            )
        )
    return SuiteResult(suite=Suite.STATIC, state=SuiteState.COMPLETED, results=results)
