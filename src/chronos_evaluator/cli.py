"""Command line interface."""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from collections.abc import Callable, Sequence
from concurrent.futures import ThreadPoolExecutor
from contextlib import nullcontext
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

import jsonschema
from pydantic import ValidationError

from chronos_evaluator import EVALUATOR_VERSION
from chronos_evaluator.adapter import DEFAULT_ADAPTER
from chronos_evaluator.aggregation import AggregationError, aggregate
from chronos_evaluator.browser import DEFAULT_UI_MAP
from chronos_evaluator.evaluation import (
    REPORT_NAME,
    EvaluationError,
    EvaluationRequest,
    Evaluator,
    load_report,
    rescore,
    write_document,
)
from chronos_evaluator.fixtures import validate_fixtures
from chronos_evaluator.freeze import compare_manifest, frozen_digest, write_manifest
from chronos_evaluator.generate import INTERNAL_SCHEMAS, outdated_files, schema, write_generated
from chronos_evaluator.logs import configure_logging
from chronos_evaluator.paths import ADAPTERS, REPORTS, ROOT, RUBRIC, WORKLOAD
from chronos_evaluator.reporting import render_benchmark, render_evaluation
from chronos_evaluator.results import (
    SCHEMA_DOCUMENTS,
    UNRESOLVED,
    BenchmarkReport,
    EvaluationReport,
    ManualReview,
    RunMetadata,
    Status,
)
from chronos_evaluator.rubric import CATEGORY_POINTS, Rubric, Suite, load_rubric
from chronos_evaluator.scoring import ScoringError
from chronos_evaluator.session import LifecycleConfig
from chronos_evaluator.synthetic.server import FAULTS, serve
from chronos_evaluator.target import TargetRejected, authorize

EXIT_OK = 0
EXIT_USAGE = 2
EXIT_TARGET_REJECTED = 3
EXIT_INVALID = 4
EXIT_INFRASTRUCTURE = 5
EXIT_SELF_TEST_FAILED = 6

EPILOG = f"""exit codes:
  {EXIT_OK}  success; failed participant checks do not change the exit code
  {EXIT_USAGE}  invalid arguments
  {EXIT_TARGET_REJECTED}  the target was not authorized
  {EXIT_INVALID}  a rubric, fixture, report or generated file is invalid
  {EXIT_INFRASTRUCTURE}  the evaluation finished with infrastructure errors
  {EXIT_SELF_TEST_FAILED}  a self-test failed
"""

SYNTHETIC_ADAPTER = ADAPTERS / "synthetic.v1.json"
SYNTHETIC_WORKLOAD = ROOT / "performance" / "workload.synthetic.json"


class UsageError(ValueError):
    """A combination of arguments that argparse cannot reject."""


def _problems(title: str, problems: Sequence[str]) -> int:
    for problem in problems:
        print(f"{title}: {problem}", file=sys.stderr)
    return EXIT_INVALID if problems else EXIT_OK


# --- Validation ----------------------------------------------------------------------------


def validate_rubric(arguments: argparse.Namespace) -> int:
    rubric = load_rubric(arguments.rubric)
    checks = list(rubric.checks())
    print(
        f"rubric {rubric.rubric_version} is valid: {rubric.total_points} points, "
        f"{len(list(rubric.criteria()))} criteria, {len(checks)} checks"
    )
    return EXIT_OK


def validate_fixture_files(_: argparse.Namespace) -> int:
    outcome = validate_fixtures(load_rubric())
    problems = [f"{key}: {text}" for key, found in outcome.items() for text in found]
    if not problems:
        print(f"{len(outcome)} fixtures match the reference oracle")
    return _problems("invalid fixture", problems)


def validate_result(arguments: argparse.Namespace) -> int:
    document = json.loads(arguments.file.read_text(encoding="utf-8"))
    validator = jsonschema.Draft202012Validator(
        schema(arguments.schema), format_checker=jsonschema.Draft202012Validator.FORMAT_CHECKER
    )
    problems = [f"{error.json_path}: {error.message}" for error in validator.iter_errors(document)]
    if not problems:
        # The models also check relations between fields, which JSON Schema cannot express.
        {**SCHEMA_DOCUMENTS, **INTERNAL_SCHEMAS}[arguments.schema].model_validate_json(
            arguments.file.read_text(encoding="utf-8")
        )
        print(f"{arguments.file} is a valid {arguments.schema}")
    return _problems("invalid document", problems)


# --- Selection -----------------------------------------------------------------------------


def _select(rubric: Rubric, arguments: argparse.Namespace) -> frozenset[str]:
    known = rubric.check_index()
    if unknown := [check for check in arguments.check if check not in known]:
        raise UsageError(f"unknown checks: {', '.join(unknown)}")
    return frozenset(
        check.id
        for category in rubric.categories
        if not arguments.category or category.id in arguments.category
        for criterion in category.criteria
        for check in criterion.checks
        if not arguments.suite or check.suite.value in arguments.suite
        if not arguments.check or check.id in arguments.check
    )


def list_tests(arguments: argparse.Namespace) -> int:
    rubric = load_rubric()
    selected = _select(rubric, arguments)
    checks = [check for check in rubric.checks() if check.id in selected]
    if arguments.json:
        print(json.dumps([check.model_dump(mode="json") for check in checks], indent=2))
        return EXIT_OK
    for check in checks:
        print(f"{check.id:<34}{check.suite.value:<15}{check.title}")
    print(f"{len(checks)} checks")
    return EXIT_OK


# --- Evaluation ----------------------------------------------------------------------------


def _run_metadata(arguments: argparse.Namespace, *, synthetic: bool) -> RunMetadata:
    if synthetic:
        run_id = arguments.run_id or f"synthetic-{datetime.now(UTC):%Y%m%dT%H%M%SZ}"
        return RunMetadata(run_id=run_id, model_id="synthetic/reference-target", synthetic=True)
    if arguments.run_metadata:
        path: Path = arguments.run_metadata
        run = RunMetadata.model_validate_json(path.read_text(encoding="utf-8"))
        if arguments.run_id not in (None, run.run_id):
            raise UsageError(f"--run-id does not match {run.run_id} in {path}")
        if run.synthetic:
            raise UsageError("only the built-in target may be marked as synthetic")
        return run
    if not arguments.run_id or not arguments.model_id:
        raise UsageError("pass --run-metadata FILE, or both --run-id and --model-id")
    return RunMetadata(run_id=arguments.run_id, model_id=arguments.model_id)


def evaluate(arguments: argparse.Namespace) -> int:
    rubric = load_rubric()
    inputs = (arguments.target, arguments.source, arguments.test_evidence)
    synthetic = not any(inputs)
    if arguments.fault and not synthetic:
        raise UsageError("--fault only applies to the built-in synthetic target")
    target = None
    if arguments.target:
        ports = frozenset(arguments.allow_port)
        target = authorize(arguments.target, arguments.authorize_target, ports)
    for directory in (arguments.source, arguments.test_evidence):
        if directory and not directory.is_dir():
            raise UsageError(f"{directory} is not a directory")
    run = _run_metadata(arguments, synthetic=synthetic)
    if not synthetic and not arguments.allow_unfrozen and frozen_digest() is None:
        changed = ", ".join(compare_manifest()[:5])
        raise UsageError(
            f"evaluation assets differ from the frozen manifest ({changed}); restore them, or "
            "pass --allow-unfrozen to obtain a result that can never be definitive"
        )
    lifecycle = LifecycleConfig()
    if arguments.authorize_restart:
        lifecycle = LifecycleConfig(mode="compose", project=arguments.authorize_restart)
    adapter, workload = arguments.adapter, WORKLOAD
    if synthetic:
        adapter, workload = adapter or SYNTHETIC_ADAPTER, SYNTHETIC_WORKLOAD
        lifecycle = LifecycleConfig(mode="synthetic")
    stub = serve(frozenset(arguments.fault)) if synthetic else nullcontext()
    with stub as server:
        if server is not None:
            url = f"http://127.0.0.1:{server.port}"
            target = authorize(url, url.removeprefix("http://"), frozenset({server.port}))
        report = Evaluator(
            EvaluationRequest(
                run=run,
                output=arguments.output or REPORTS / run.run_id,
                selected=_select(rubric, arguments),
                target=target,
                adapter_path=adapter or DEFAULT_ADAPTER,
                ui_map=arguments.ui_map,
                workload=workload,
                source=arguments.source,
                test_evidence=arguments.test_evidence,
                lifecycle=lifecycle,
                request_timeout=arguments.request_timeout,
                job_timeout=arguments.job_timeout,
                suite_timeout=arguments.suite_timeout,
            )
        ).run()
    output = arguments.output or REPORTS / run.run_id
    (output / "report.md").write_text(render_evaluation(report), encoding="utf-8")
    _print_summary(report, output)
    failed = report.coverage.checks_by_status[Status.INFRASTRUCTURE_ERROR]
    return EXIT_INFRASTRUCTURE if failed else EXIT_OK


def _print_summary(report: EvaluationReport, output: Path) -> None:
    score = report.score
    kind = "definitive" if score.definitive else "provisional"
    print(
        f"{report.run.run_id}: {score.points_awarded:g} points awarded, {score.points_lost:g} "
        f"lost, {score.points_unresolved:g} unresolved ({kind})"
    )
    counts = {s.value: n for s, n in report.coverage.checks_by_status.items() if n}
    print("checks: " + ", ".join(f"{count} {status}" for status, count in counts.items()))
    print(f"written to {output}")


# --- Manual review -------------------------------------------------------------------------


def review_template(arguments: argparse.Namespace) -> int:
    report = load_report(arguments.report)
    index = load_rubric().check_index()
    entries: list[dict[str, Any]] = [
        {
            "check_id": item.check_id,
            "status": None,
            "fraction": None,
            "justification": "",
            "evidence": [],
            "overrides_automated": False,
        }
        for item in report.checks
        if item.status in UNRESOLVED
        and (arguments.all_unresolved or index[item.check_id].suite is Suite.MANUAL)
    ]
    template = {
        "run_id": report.run.run_id,
        "reviewer": "",
        "reviewed_at": None,
        "rubric_version": report.rubric_version,
        "entries": entries,
    }
    _write_new(arguments.output, json.dumps(template, indent=2) + "\n")
    print(f"{len(entries)} pending checks written to {arguments.output}")
    return EXIT_OK


def review(arguments: argparse.Namespace) -> int:
    report = load_report(arguments.report)
    added = [
        ManualReview.model_validate_json(path.read_text(encoding="utf-8"))
        for path in arguments.review
    ]
    reviewed = rescore(report, load_rubric(), [*report.manual_reviews, *added])
    output: Path = arguments.output
    if output.exists():
        raise UsageError(f"{output} already exists; reviewed reports never replace the original")
    write_document(output, reviewed)
    _print_summary(reviewed, output)
    return EXIT_OK


# --- Reports -------------------------------------------------------------------------------


def _write_new(path: Path, text: str) -> None:
    if path.exists():
        raise UsageError(f"{path} already exists")
    path.write_text(text, encoding="utf-8")


def aggregate_reports(arguments: argparse.Namespace) -> int:
    reports = [load_report(path) for path in arguments.reports]
    benchmark = aggregate(reports, load_rubric(), datetime.now(UTC))
    output: Path = arguments.output
    output.mkdir(parents=True, exist_ok=True)
    write_document(output / "benchmark.json", benchmark)
    (output / "benchmark.md").write_text(render_benchmark(benchmark), encoding="utf-8")
    print(f"{len(reports)} runs, ranking {benchmark.leaderboard.ranking_status}: {output}")
    return EXIT_OK


def report_markdown(arguments: argparse.Namespace) -> int:
    path: Path = arguments.file / REPORT_NAME if arguments.file.is_dir() else arguments.file
    text = path.read_text(encoding="utf-8")
    if "leaderboard" in json.loads(text):
        rendered = render_benchmark(BenchmarkReport.model_validate_json(text))
    else:
        rendered = render_evaluation(EvaluationReport.model_validate_json(text))
    if arguments.output:
        arguments.output.write_text(rendered, encoding="utf-8")
    else:
        print(rendered, end="")
    return EXIT_OK


# --- Maintenance ---------------------------------------------------------------------------


def generate(arguments: argparse.Namespace) -> int:
    rubric = load_rubric()
    if arguments.check:
        return _problems("outdated generated file", outdated_files(rubric))
    print(f"{len(write_generated(rubric))} files written")
    return EXIT_OK


def freeze(arguments: argparse.Namespace) -> int:
    if arguments.check:
        return _problems("differs from the frozen manifest", compare_manifest())
    print(f"frozen as {write_manifest()}")
    return EXIT_OK


def self_test(arguments: argparse.Namespace) -> int:
    """Validate all assets, then run independent parts in at most two processes."""
    output = REPORTS / f"self-test-{datetime.now(UTC):%Y%m%dT%H%M%SZ}"
    suites = [suite.value for suite in Suite if suite is not Suite.BROWSER or arguments.browser]
    module = [sys.executable, "-m"]
    selection = [item for suite in suites for item in ("--suite", suite)]
    tests = ROOT / "tests"
    separate = [tests / "test_defects.py", tests / "test_browser_defects.py"]
    ignored = [item for path in separate for item in ("--ignore", str(path))]
    synthetic = [*module, "chronos_evaluator", "evaluate", "--output", str(output), *selection]
    pytest_command = [*module, "pytest", "-q"]
    # Everything that starts a browser is in the first lane, so that only one runs at a time.
    lanes = [
        {"synthetic evaluation": synthetic},
        {
            "unit tests": [*pytest_command, str(tests), *ignored],
            "defect detection": [*pytest_command, str(separate[0])],
        },
    ]
    if arguments.browser:
        lanes[0]["browser defect detection"] = [*pytest_command, str(separate[1])]

    def execute(command: list[str]) -> subprocess.CompletedProcess[str]:
        try:
            return subprocess.run(
                command,
                cwd=ROOT,
                capture_output=True,
                text=True,
                timeout=arguments.timeout,
                check=False,
            )
        except subprocess.TimeoutExpired as error:
            return subprocess.CompletedProcess(command, 124, "", str(error))

    def run(lane: dict[str, list[str]]) -> dict[str, subprocess.CompletedProcess[str]]:
        return {name: execute(command) for name, command in lane.items()}

    steps: dict[str, Callable[[], list[str]]] = {
        "rubric": lambda: [] if load_rubric().total_points == 100 else ["weights"],
        "fixtures": lambda: [t for p in validate_fixtures(load_rubric()).values() for t in p],
        "generated files": lambda: outdated_files(load_rubric()),
        "frozen manifest": compare_manifest,
    }
    failed = False
    for name, step in steps.items():
        problems = step()
        failed |= bool(problems)
        print(
            f"{'FAILED' if problems else 'ok':<8}{name}{': ' if problems else ''}"
            f"{', '.join(problems[:5])}"
        )
    with ThreadPoolExecutor(max_workers=2) as pool:
        finished = {name: item for lane in pool.map(run, lanes) for name, item in lane.items()}
    for name, completed in finished.items():
        problems = [] if completed.returncode == 0 else [f"exit code {completed.returncode}"]
        if name == "synthetic evaluation" and not problems:
            problems = _unexpected(load_report(output))
        failed |= bool(problems)
        print(f"{'FAILED' if problems else 'ok':<8}{name}")
        lines = completed.stdout.strip().splitlines()
        shown = [*lines, *completed.stderr.strip().splitlines()] if problems else lines[-3:]
        print("\n".join(f"        {line}" for line in [*problems, *shown[-40:]]))
    return EXIT_SELF_TEST_FAILED if failed else EXIT_OK


def _unexpected(report: EvaluationReport) -> list[str]:
    """The reference target must pass every live check of the selected suites."""
    live = {Suite.FUNCTIONAL, Suite.INTEGRATION, Suite.SECURITY, Suite.BROWSER}
    return [
        f"{item.check_id}: {item.status.value}: {item.message}"
        for item in report.checks
        if item.suite in live
        and item.check_id in report.selected_checks
        and item.status is not Status.PASSED
    ]


# --- Arguments -----------------------------------------------------------------------------


def _seconds(value: str) -> float:
    seconds = float(value)
    if not 0 < seconds <= 7200:
        raise argparse.ArgumentTypeError("expected between 0 and 7200 seconds")
    return seconds


def _selection(parser: argparse.ArgumentParser) -> None:
    group = parser.add_argument_group("selection (repeatable; default: everything)")
    group.add_argument("--category", action="append", default=[], choices=list(CATEGORY_POINTS))
    group.add_argument("--suite", action="append", default=[], choices=[s.value for s in Suite])
    group.add_argument("--check", action="append", default=[], metavar="CHECK_ID")


def _evaluate_arguments(parser: argparse.ArgumentParser) -> None:
    group = parser.add_argument_group("target")
    group.add_argument("--target", metavar="URL", help="loopback URL of an isolated deployment")
    group.add_argument("--authorize-target", metavar="HOST:PORT", help="repeat the exact target")
    group.add_argument(
        "--allow-port",
        type=int,
        action="append",
        default=[],
        metavar="PORT",
        help="accept a port outside specification/models.tsv",
    )
    group.add_argument(
        "--authorize-restart",
        metavar="PROJECT",
        help="Compose project that owns the target and may be inspected and restarted",
    )
    group.add_argument(
        "--fault",
        action="append",
        default=[],
        choices=sorted(FAULTS),
        help="inject a defect into the built-in synthetic target",
    )
    group = parser.add_argument_group("run")
    group.add_argument("--run-id", metavar="ID")
    group.add_argument("--model-id", metavar="ID")
    group.add_argument("--run-metadata", type=Path, metavar="FILE", help="run-metadata document")
    group.add_argument("--source", type=Path, metavar="DIR", help="source for static analysis")
    group.add_argument(
        "--test-evidence", type=Path, metavar="DIR", help="reports of the participant's own tests"
    )
    group.add_argument("--output", type=Path, metavar="DIR", help="default: reports/<run id>")
    group.add_argument("--adapter", type=Path, metavar="FILE", help="API adapter")
    group.add_argument("--ui-map", type=Path, metavar="FILE", default=DEFAULT_UI_MAP)
    group.add_argument(
        "--allow-unfrozen",
        action="store_true",
        help="evaluate with modified assets; the result can never be definitive",
    )
    group = parser.add_argument_group("limits in seconds")
    group.add_argument("--request-timeout", type=_seconds, default=15, metavar="S")
    group.add_argument("--job-timeout", type=_seconds, default=120, metavar="S")
    group.add_argument("--suite-timeout", type=_seconds, default=1800, metavar="S")
    _selection(parser)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="chronos-eval",
        description="Independent evaluator for implementations of the Chronos specification.",
        epilog=EPILOG,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--version", action="version", version=EVALUATOR_VERSION)
    parser.add_argument("--quiet", action="store_true", help="only log warnings to stderr")
    commands = parser.add_subparsers(required=True, metavar="COMMAND")

    def command(name: str, handler: Callable[[argparse.Namespace], int], text: str) -> Any:
        sub = commands.add_parser(name, help=text, description=text)
        sub.set_defaults(handler=handler)
        return sub

    sub = command("validate-rubric", validate_rubric, "Validate weights, rules and identifiers.")
    sub.add_argument("--rubric", type=Path, default=RUBRIC, metavar="FILE")
    command("validate-fixtures", validate_fixture_files, "Compare fixtures with the oracle.")
    sub = command("validate-result", validate_result, "Validate a document against its schema.")
    sub.add_argument("file", type=Path)
    names = sorted({*SCHEMA_DOCUMENTS, *INTERNAL_SCHEMAS})
    sub.add_argument("--schema", choices=names, default="evaluation-report")
    sub = command("list-tests", list_tests, "List rubric checks.")
    sub.add_argument("--json", action="store_true")
    _selection(sub)
    sub = command("self-test", self_test, "Verify the evaluator with synthetic targets only.")
    sub.add_argument("--no-browser", dest="browser", action="store_false")
    sub.add_argument("--timeout", type=_seconds, default=600, metavar="S")
    _evaluate_arguments(
        command(
            "evaluate",
            evaluate,
            "Evaluate one run. Without a target, source or test evidence, the built-in synthetic "
            "target is evaluated.",
        )
    )
    sub = command("review-template", review_template, "Create a manual review document.")
    sub.add_argument("report", type=Path)
    sub.add_argument("--output", type=Path, required=True, metavar="FILE")
    sub.add_argument("--all-unresolved", action="store_true", help="include automated checks")
    sub = command("review", review, "Apply manual reviews to a copy of a report.")
    sub.add_argument("report", type=Path)
    sub.add_argument("--review", type=Path, action="append", required=True, metavar="FILE")
    sub.add_argument("--output", type=Path, required=True, metavar="FILE")
    sub = command("aggregate", aggregate_reports, "Combine evaluation reports of several runs.")
    sub.add_argument("reports", type=Path, nargs="+")
    sub.add_argument("--output", type=Path, required=True, metavar="DIR")
    sub = command("report", report_markdown, "Render a report as Markdown.")
    sub.add_argument("file", type=Path)
    sub.add_argument("--output", type=Path, metavar="FILE")
    sub = command("generate", generate, "Write schemas, examples and reference tables.")
    sub.add_argument("--check", action="store_true", help="only verify that they are current")
    sub = command("freeze", freeze, "Record the digests of all evaluation assets.")
    sub.add_argument("--check", action="store_true", help="only verify the manifest")
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    arguments = build_parser().parse_args(argv)
    configure_logging(verbose=not arguments.quiet)
    handler: Callable[[argparse.Namespace], int] = arguments.handler
    try:
        return handler(arguments)
    except TargetRejected as error:
        print(f"target rejected: {error}", file=sys.stderr)
        return EXIT_TARGET_REJECTED
    except (UsageError, EvaluationError, FileNotFoundError) as error:
        print(f"error: {error}", file=sys.stderr)
        return EXIT_USAGE
    except (ValidationError, ScoringError, AggregationError, json.JSONDecodeError) as error:
        print(f"invalid: {error}", file=sys.stderr)
        return EXIT_INVALID
