import pytest

from chronos_evaluator import performance
from chronos_evaluator.paths import WORKLOAD
from chronos_evaluator.performance import (
    load_workload,
    missing,
    percentile,
    run_performance,
    summarise,
)
from chronos_evaluator.results import Attribution, HostLoad, Status, SuiteState
from chronos_evaluator.rubric import ThresholdBands


def test_nearest_rank_percentiles():
    samples = [float(value) for value in range(1, 101)]
    assert [percentile(samples, rank) for rank in (50, 95, 99, 100)] == [50, 95, 99, 100]
    assert percentile([7.0], 99) == 7
    assert percentile([3.0, 1.0, 2.0], 50) == 2


def test_repetitions_are_summarised_by_their_median():
    result = summarise("latency", "ms", [10.0, 30.0, 11.0], 300)
    assert (result.value, result.minimum, result.maximum) == (11, 10, 30)
    assert result.repetitions == [10, 30, 11]
    assert result.sample_count == 300
    # Sample standard deviation 11.2694 divided by the mean of 17.
    assert result.coefficient_of_variation == pytest.approx(0.6629, abs=1e-3)


def test_threshold_bands(rubric):
    rule = rubric.check_index()["PERF-01.read-latency"].rule
    assert isinstance(rule, ThresholdBands)
    assert [rule.fraction_for(value) for value in (50, 50.01, 150, 500, 501)] == [
        1,
        0.5,
        0.5,
        0.25,
        0,
    ]
    rate = rubric.check_index()["PERF-02.ticks-per-second"].rule
    assert [rate.fraction_for(value) for value in (200, 199.9, 20, 19)] == [1, 0.75, 0.25, 0]


def test_missing_measurements_carry_a_reason():
    result = missing("memory", "MiB", "no container access")
    assert (result.value, result.missing_reason) == (None, "no container access")


def test_the_frozen_workload_is_valid_and_bounded():
    workload = load_workload(WORKLOAD)
    assert workload.repetitions >= 3
    assert workload.read_concurrency <= performance.MAX_CONCURRENCY


def test_a_busy_host_blocks_the_measurement(rubric, tmp_path, monkeypatch):
    busy = HostLoad(load_1m=50, load_5m=50, load_15m=50)
    monkeypatch.setattr(performance, "host_load", lambda: busy)

    def never():
        raise AssertionError("no request may be sent")

    checks = ["PERF-01.read-latency", "PERF-04.memory-peak"]
    result = run_performance(rubric, checks, never, None, WORKLOAD, tmp_path, 10)
    assert result.state == SuiteState.PARTIAL
    assert {item.status for item in result.results} == {Status.BLOCKED}
    assert {item.attribution for item in result.results} == {Attribution.ENVIRONMENT}
    assert result.environment_warnings


def test_failures_of_the_target_block_but_never_invent_values(rubric, tmp_path, monkeypatch):
    idle = HostLoad(load_1m=0, load_5m=0, load_15m=0)
    monkeypatch.setattr(performance, "host_load", lambda: idle)

    def broken():
        raise AssertionError("registration returned 500")

    checks = ["PERF-01.read-latency"]
    result = run_performance(rubric, checks, broken, None, WORKLOAD, tmp_path, 10)
    assert result.measurements == []
    assert result.results[0].status == Status.BLOCKED
    assert result.results[0].attribution == Attribution.PARTICIPANT
