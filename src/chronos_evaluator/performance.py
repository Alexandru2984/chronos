"""Bounded, sequential performance measurements with a frozen workload."""

from __future__ import annotations

import json
import math
import statistics
import threading
import time
from collections.abc import Callable, Iterable, Iterator
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from pathlib import Path
from typing import Annotated, Any

import httpx
from pydantic import Field

from chronos_evaluator.environment import host_load
from chronos_evaluator.evidence import file_digest
from chronos_evaluator.lab import Lab, Universe
from chronos_evaluator.lifecycle import Deployment, ResourceSample
from chronos_evaluator.oracle import Definition, Faction
from chronos_evaluator.oracle.model import OracleModel
from chronos_evaluator.outcomes import Blocked, NotTested, Outcome, ParticipantFailure
from chronos_evaluator.results import (
    Attribution,
    CheckResult,
    EvidenceRef,
    HostLoad,
    Measurement,
    PerformanceResult,
    Status,
    SuiteState,
)
from chronos_evaluator.rubric import Rubric, Suite, ThresholdBands

MAX_CONCURRENCY = 8


class Workload(OracleModel):
    workload_version: str
    description: str
    repetitions: Annotated[int, Field(ge=1, le=10)]
    warmup_seconds: Annotated[float, Field(ge=0, le=30)]
    measurement_seconds: Annotated[float, Field(gt=0, le=60)]
    cooldown_seconds: Annotated[float, Field(ge=0, le=30)]
    read_concurrency: Annotated[int, Field(ge=1, le=MAX_CONCURRENCY)]
    simulation_factions: Annotated[int, Field(ge=1, le=50)]
    simulation_ticks: Annotated[int, Field(ge=1, le=1000)]
    snapshot_samples: Annotated[int, Field(ge=1, le=1000)]
    fork_samples: Annotated[int, Field(ge=1, le=100)]
    comparison_samples: Annotated[int, Field(ge=1, le=100)]
    exchange_samples: Annotated[int, Field(ge=1, le=20)]
    resource_sample_seconds: Annotated[float, Field(gt=0, le=30)]
    maximum_load_per_cpu: Annotated[float, Field(gt=0, le=64)]


def load_workload(path: Path) -> Workload:
    return Workload.model_validate_json(path.read_text(encoding="utf-8"))


def percentile(samples: Iterable[float], rank: float) -> float:
    """Nearest-rank percentile: always an observed value, never an interpolation."""
    ordered = sorted(samples)
    if not ordered:
        raise ValueError("percentile of an empty sample")
    return ordered[max(0, math.ceil(rank / 100 * len(ordered)) - 1)]


def summarise(metric: str, unit: str, repetitions: list[float], samples: int) -> Measurement:
    """Median across repetitions together with its spread."""
    mean = statistics.fmean(repetitions)
    deviation = statistics.stdev(repetitions) if len(repetitions) > 1 else None
    return Measurement(
        metric=metric,
        unit=unit,
        value=round(statistics.median(repetitions), 4),
        repetitions=[round(value, 4) for value in repetitions],
        minimum=round(min(repetitions), 4),
        maximum=round(max(repetitions), 4),
        coefficient_of_variation=(
            round(deviation / mean, 4) if deviation is not None and mean else None
        ),
        sample_count=samples,
    )


def missing(metric: str, unit: str, reason: str) -> Measurement:
    return Measurement(metric=metric, unit=unit, value=None, repetitions=[], missing_reason=reason)


class _ResourceSampler:
    """Samples container resources in the background while a workload runs."""

    def __init__(self, deployment: Deployment, interval: float) -> None:
        self._deployment = deployment
        self._interval = interval
        self.samples: list[ResourceSample] = []
        self.error: str | None = None

    @contextmanager
    def running(self) -> Iterator[None]:
        if self.error is not None:
            yield
            return
        stop = threading.Event()

        def sample() -> None:
            while not stop.is_set():
                try:
                    self.samples.extend(self._deployment.resources())
                except Outcome as error:
                    self.error = str(error)
                    return
                stop.wait(self._interval)

        thread = threading.Thread(target=sample, name="resource-sampler")
        thread.start()
        try:
            yield
        finally:
            stop.set()
            thread.join()


class Benchmark:
    def __init__(self, lab: Lab, workload: Workload, deployment: Deployment) -> None:
        self.lab = lab
        self.workload = workload
        self.deployment = deployment
        self.sampler = _ResourceSampler(deployment, workload.resource_sample_seconds)
        self.measurements: list[Measurement] = []

    def _record(self, metric: str, unit: str, repetitions: list[float], samples: int) -> None:
        self.measurements.append(summarise(metric, unit, repetitions, samples))

    def _definition(self) -> Definition:
        return Definition(
            factions=[
                Faction(
                    key=f"Faction {index:02d}",
                    population=1000 + index,
                    food=1000,
                    energy=1000,
                    materials=1000,
                    technology=10,
                    stability=500,
                )
                for index in range(self.workload.simulation_factions)
            ]
        )

    # --- Closed-loop read workload ---------------------------------------------------------

    def _client(self) -> httpx.Client:
        """A plain client without evidence recording, which would distort the latency."""
        api = self.lab.api
        headers = {"User-Agent": "chronos-evaluator", "Accept": "application/json"}
        if api.token:
            headers["Authorization"] = f"Bearer {api.token}"
        return httpx.Client(
            base_url=api.base_url,
            timeout=api.timeout,
            trust_env=False,
            headers=headers,
            cookies=api.cookies,
        )

    def _read_window(self, paths: list[str], seconds: float) -> tuple[list[float], int, float]:
        """Latencies in milliseconds, error count and elapsed seconds of one window."""
        started = time.perf_counter()
        deadline = started + seconds

        def worker(offset: int) -> tuple[list[float], int]:
            latencies: list[float] = []
            errors, index = 0, offset
            with self._client() as client:
                while time.perf_counter() < deadline:
                    before = time.perf_counter()
                    try:
                        response = client.get(paths[index % len(paths)])
                        succeeded = response.is_success
                        if response.status_code == 429:
                            # Protection against overload is neither an error nor comparable.
                            raise Blocked("the target rate limits the read workload")
                    except httpx.TransportError:
                        succeeded = False
                    latencies.append((time.perf_counter() - before) * 1000)
                    errors += not succeeded
                    index += 1
            return latencies, errors

        with ThreadPoolExecutor(self.workload.read_concurrency) as pool:
            results = list(pool.map(worker, range(self.workload.read_concurrency)))
        elapsed = time.perf_counter() - started
        return [v for values, _ in results for v in values], sum(e for _, e in results), elapsed

    def reads(self, universe: Universe) -> None:
        api, workload = self.lab.api, self.workload
        paths = [
            api.path("get_universe", universe_id=universe.id),
            api.path("list_timelines", universe_id=universe.id),
            api.path("get_timeline", timeline_id=universe.root_id),
        ]
        baseline, windows = [], []
        for _ in range(workload.repetitions):
            self._read_window(paths, workload.warmup_seconds)
            baseline.append(self._baseline())
            windows.append(self._read_window(paths, workload.measurement_seconds))
            time.sleep(workload.cooldown_seconds)
        total = sum(len(latencies) for latencies, _, _ in windows)
        for rank in (50, 95, 99):
            values = [percentile(latencies, rank) for latencies, _, _ in windows]
            self._record(f"read_latency_p{rank}_ms", "ms", values, total)
        throughput = [len(latencies) / elapsed for latencies, _, elapsed in windows]
        self._record("read_throughput_rps", "requests/s", throughput, total)
        rates = [errors / len(latencies) for latencies, errors, _ in windows]
        self._record("read_error_rate", "ratio", rates, total)
        self._record("health_latency_p50_ms", "ms", baseline, 20 * workload.repetitions)

    def _baseline(self) -> float:
        """Latency floor of client, loopback and proxy, reported to put results in context."""
        with self._client() as client:
            samples = []
            for _ in range(20):
                before = time.perf_counter()
                client.get("/healthz")
                samples.append((time.perf_counter() - before) * 1000)
        return percentile(samples, 50)

    # --- Domain operations -----------------------------------------------------------------

    def simulations(self) -> Universe:
        """Submit-to-completion time of maximum length jobs on fresh universes."""
        rates = []
        universe: Universe | None = None
        for _ in range(self.workload.repetitions):
            universe = self.lab.create_universe(self._definition(), "Throughput")
            result = self.lab.advance(universe.root_id, self.workload.simulation_ticks)
            rates.append(self.workload.simulation_ticks / result.elapsed_seconds)
        ticks = self.workload.simulation_ticks * self.workload.repetitions
        self._record("simulation_ticks_per_second", "ticks/s", rates, ticks)
        assert universe is not None
        return universe

    def _timed(self, count: int, action: Callable[[int], Any]) -> list[list[float]]:
        """Sequential latencies per repetition; one unmeasured call warms up each series."""
        action(0)
        repetitions = []
        for repetition in range(self.workload.repetitions):
            samples = []
            for index in range(count):
                before = time.perf_counter()
                action(repetition * count + index)
                samples.append((time.perf_counter() - before) * 1000)
            repetitions.append(samples)
        return repetitions

    def _latencies(self, name: str, series: list[list[float]], ranks: tuple[int, ...]) -> None:
        count = sum(len(samples) for samples in series)
        for rank in ranks:
            values = [percentile(samples, rank) for samples in series]
            self._record(f"{name}_p{rank}_ms", "ms", values, count)

    def operations(self, universe: Universe) -> None:
        api, root, workload = self.lab.api, universe.root_id, self.workload
        ticks = workload.simulation_ticks

        def snapshot(index: int) -> None:
            # A fixed stride spreads reads over the history without a random generator.
            api.expect("get_snapshot", timeline_id=root, tick=1 + index * 37 % ticks)

        series = self._timed(workload.snapshot_samples, snapshot)
        self._latencies("snapshot_latency", series, (50, 95, 99))

        series = self._timed(
            workload.fork_samples, lambda _: self.lab.fork(root, max(1, ticks // 2), "Fork")
        )
        self._latencies("fork_latency", series, (50, 95))

        branch = str(self.lab.fork(root, max(1, ticks // 2), "Comparison")["id"])
        self.lab.advance(branch, min(100, ticks))
        series = self._timed(
            workload.comparison_samples,
            lambda _: api.expect("compare", timeline_ids=[root, branch]),
        )
        self._latencies("comparison_latency", series, (50, 95))

    def exchange(self) -> None:
        """Export and import of a dedicated universe with 100 ticks of history."""
        universe = self.lab.create_universe(self._definition(), "Exchange")
        self.lab.advance(universe.root_id, min(100, self.workload.simulation_ticks))
        durations: dict[str, list[float]] = {"export": [], "import": [], "both": []}

        def cycle(_: int) -> None:
            before = time.perf_counter()
            document = self.lab.api.expect("export_universe", universe_id=universe.id).data
            middle = time.perf_counter()
            self.lab.api.expect("import_universe", document=document)
            after = time.perf_counter()
            durations["export"].append((middle - before) * 1000)
            durations["import"].append((after - middle) * 1000)

        series = self._timed(self.workload.exchange_samples, cycle)
        self._latencies("export_import", series, (50,))
        for name in ("export", "import"):
            values = durations[name][1:]
            self._record(f"{name}_duration_ms", "ms", values, len(values))

    def resources(self) -> None:
        application = [sample for sample in self.sampler.samples if not sample.database]
        if not application:
            reason = self.sampler.error or "no container samples were collected"
            self.measurements += [
                missing("backend_memory_peak_mib", "MiB", reason),
                missing("application_cpu_mean_percent", "%", reason),
            ]
            return
        heaviest = max(sample.memory_mib for sample in application)
        self._record("backend_memory_peak_mib", "MiB", [heaviest], len(application))
        cpu = statistics.fmean(sample.cpu_percent for sample in application)
        self._record("application_cpu_mean_percent", "%", [cpu], len(application))

    def startup(self) -> None:
        try:
            seconds = self.deployment.restart()
        except NotTested as error:
            self.measurements.append(missing("startup_time_s", "s", str(error)))
            return
        self._record("startup_time_s", "s", [seconds], 1)


def _score(
    rubric: Rubric,
    selected: set[str],
    measurements: list[Measurement],
    failures: dict[str, Outcome],
) -> list[CheckResult]:
    index = {item.metric: item for item in measurements}
    results = []
    for check in rubric.checks():
        if check.suite is not Suite.PERFORMANCE or check.id not in selected:
            continue
        assert isinstance(check.rule, ThresholdBands)
        measurement = index.get(check.rule.metric)
        if measurement is None or measurement.value is None:
            failure = failures.get(check.rule.metric)
            reason = measurement.missing_reason if measurement else str(failure or "not measured")
            blocked = failure is not None
            results.append(
                CheckResult(
                    check_id=check.id,
                    suite=Suite.PERFORMANCE,
                    status=Status.BLOCKED if blocked else Status.NOT_TESTED,
                    attribution=failure.attribution if failure else Attribution.EVALUATOR,
                    message=f"{check.rule.metric} is unavailable: {reason}",
                )
            )
            continue
        fraction = check.rule.fraction_for(measurement.value)
        spread = {check.rule.fraction_for(value) for value in measurement.repetitions}
        status = {1.0: Status.PASSED, 0.0: Status.FAILED}.get(fraction, Status.PARTIALLY_PASSED)
        results.append(
            CheckResult(
                check_id=check.id,
                suite=Suite.PERFORMANCE,
                status=status,
                fraction=fraction,
                attribution=None if status is Status.PASSED else Attribution.PARTICIPANT,
                message=f"{check.rule.metric} = {measurement.value} {check.rule.unit}",
                details={
                    "repetitions": measurement.repetitions,
                    "coefficient_of_variation": measurement.coefficient_of_variation,
                    # False when repetitions fall into different bands: treat with caution.
                    "band_stable": len(spread) == 1,
                },
            )
        )
    return results


def run_performance(
    rubric: Rubric,
    selected: Iterable[str],
    open_account: Callable[[], Lab],
    deployment: Deployment,
    workload_path: Path,
    run_directory: Path,
    cpu_count: int,
) -> PerformanceResult:
    workload = load_workload(workload_path)
    chosen = set(selected)
    started = time.monotonic()
    before = host_load()
    warnings: list[str] = []
    failures: dict[str, Outcome] = {}
    measurements: list[Measurement] = []

    if before.load_1m > workload.maximum_load_per_cpu * cpu_count:
        error = Blocked(
            f"host load {before.load_1m} exceeds the limit of "
            f"{workload.maximum_load_per_cpu} per CPU; repeat on an idle host",
            Attribution.ENVIRONMENT,
        )
        warnings.append(str(error))
        for check in rubric.checks():
            if isinstance(check.rule, ThresholdBands):
                failures[check.rule.metric] = error
    else:
        measurements = _measure(workload, open_account, deployment, failures)
        _warn(warnings, before, host_load(), cpu_count, workload)

    raw = run_directory / "raw" / "performance.json"
    raw.parent.mkdir(parents=True, exist_ok=True)
    document = {
        "workload": workload.model_dump(),
        "measurements": [item.model_dump() for item in measurements],
        "failures": {metric: str(error) for metric, error in failures.items()},
    }
    raw.write_text(json.dumps(document, indent=2) + "\n", encoding="utf-8")
    evidence = EvidenceRef(
        kind="measurement",
        path=raw.relative_to(run_directory).as_posix(),
        sha256=file_digest(raw),
        description="Measurements of every repetition",
    )
    return PerformanceResult(
        state=SuiteState.COMPLETED if not failures else SuiteState.PARTIAL,
        message=None if not failures else f"{len(failures)} metrics could not be measured",
        duration_seconds=round(time.monotonic() - started, 3),
        results=[
            result.model_copy(update={"evidence": [evidence]})
            for result in _score(rubric, chosen, measurements, failures)
        ],
        workload_version=workload.workload_version,
        workload_sha256=file_digest(workload_path),
        measurements=measurements,
        environment_warnings=warnings,
    )


def _outcome(error: Outcome | AssertionError) -> Outcome:
    """Assertions of the shared client describe wrong behaviour of the application."""
    return error if isinstance(error, Outcome) else ParticipantFailure(str(error))


def _measure(
    workload: Workload,
    open_account: Callable[[], Lab],
    deployment: Deployment,
    failures: dict[str, Outcome],
) -> list[Measurement]:
    """Run every stage; a failing stage only invalidates the metrics it produces."""
    domain = ("snapshot_latency_p95_ms", "fork_latency_p50_ms", "comparison_latency_p50_ms")
    metrics = {
        "simulations": ("simulation_ticks_per_second", *domain),
        "operations": domain,
        "exchange": ("export_import_p50_ms",),
        "reads": ("read_latency_p95_ms", "read_error_rate"),
        "startup": ("startup_time_s",),
    }
    try:
        benchmark = Benchmark(open_account(), workload, deployment)
    except (Outcome, AssertionError) as error:
        for names in metrics.values():
            failures.update(dict.fromkeys(names, _outcome(error)))
        return []

    def stage(name: str, action: Callable[[], Any]) -> Any:
        try:
            return action()
        except (Outcome, AssertionError) as error:
            recorded = {item.metric for item in benchmark.measurements}
            outcome = _outcome(error)
            failures.update({key: outcome for key in metrics[name] if key not in recorded})
            return None

    with benchmark.sampler.running():
        universe = stage("simulations", benchmark.simulations)
    if universe is not None:
        stage("operations", lambda: benchmark.operations(universe))
    stage("exchange", benchmark.exchange)

    def reads() -> None:
        target = benchmark.lab.create_universe(benchmark._definition(), "Reads")
        with benchmark.sampler.running():
            benchmark.reads(target)

    stage("reads", reads)
    benchmark.resources()
    stage("startup", benchmark.startup)
    return benchmark.measurements


def _warn(
    warnings: list[str], before: HostLoad, after: HostLoad, cpu_count: int, workload: Workload
) -> None:
    if after.load_1m > max(workload.maximum_load_per_cpu * cpu_count, 2 * before.load_1m + 2):
        warnings.append(
            f"host load rose from {before.load_1m} to {after.load_1m} during the measurement"
        )
