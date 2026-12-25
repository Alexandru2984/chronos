"""Evaluations of the built-in synthetic target, shared by the self-tests."""

from chronos_evaluator.cli import SYNTHETIC_ADAPTER, SYNTHETIC_WORKLOAD
from chronos_evaluator.evaluation import EvaluationRequest, Evaluator
from chronos_evaluator.results import RunMetadata
from chronos_evaluator.session import LifecycleConfig
from chronos_evaluator.synthetic.server import serve
from chronos_evaluator.target import Target


def evaluate(output, selected, *, port=None, faults=(), **options):
    request = {
        "run": RunMetadata(run_id="self-test", model_id="synthetic/target", synthetic=True),
        "output": output,
        "selected": frozenset(selected),
        "adapter_path": SYNTHETIC_ADAPTER,
        "workload": SYNTHETIC_WORKLOAD,
        "lifecycle": LifecycleConfig(mode="synthetic"),
        "request_timeout": 2,
        "job_timeout": 20,
        "suite_timeout": 60,
        **options,
    }
    if port:
        return Evaluator(EvaluationRequest(target=Target("127.0.0.1", port), **request)).run()
    with serve(frozenset(faults), hang_seconds=3) as server:
        target = Target("127.0.0.1", server.port)
        return Evaluator(EvaluationRequest(target=target, **request)).run()


def statuses(report):
    return {item.check_id: item.status for item in report.checks}
