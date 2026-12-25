import json

import pytest

from chronos_evaluator.lifecycle import Deployment, parse_memory
from chronos_evaluator.outcomes import InfrastructureProblem, NotTested
from chronos_evaluator.session import LifecycleConfig

URL = "http://127.0.0.1:21001"


class FakeDocker:
    def __init__(self, *containers, project="chronos-alpha"):
        self.commands = []
        self.rows = [
            {
                "ID": identifier,
                "Image": image,
                "Ports": ports,
                "Labels": f"com.docker.compose.project={project},"
                f"com.docker.compose.service={service}",
            }
            for identifier, service, image, ports in containers
        ]

    def __call__(self, arguments, timeout):
        self.commands.append(list(arguments))
        if arguments[1] == "ps":
            return "\n".join(json.dumps(row) for row in self.rows)
        if arguments[1] == "stats":
            return "\n".join(
                json.dumps({"ID": r["ID"], "CPUPerc": "12.5%", "MemUsage": "64MiB / 512MiB"})
                for r in self.rows
            )
        return ""


APP = ("a" * 64, "backend", "chronos-backend", "127.0.0.1:21001->8080/tcp")
DATABASE = ("b" * 64, "db", "postgres:17", "5432/tcp")


def deployment(docker, project="chronos-alpha"):
    return Deployment(LifecycleConfig(mode="compose", project=project), URL, docker)


def test_without_authorization_docker_is_never_called():
    docker = FakeDocker(APP)
    target = Deployment(LifecycleConfig(), URL, docker)
    for action in (target.restart, target.resources):
        with pytest.raises(NotTested):
            action()
    assert docker.commands == []


def test_only_verified_containers_are_restarted(monkeypatch):
    docker = FakeDocker(APP, DATABASE)
    target = deployment(docker)
    monkeypatch.setattr(target, "wait_ready", lambda: None)
    target.restart()
    assert docker.commands[-1] == ["docker", "restart", "--time", "15", "a" * 64, "b" * 64]


@pytest.mark.parametrize(
    "docker",
    [
        FakeDocker(),
        FakeDocker(DATABASE),
        FakeDocker((APP[0], "web", "nginx", "127.0.0.1:210011->80/tcp")),
        FakeDocker((APP[0], "web", "nginx", "0.0.0.0:21001->8080/tcp")),
        FakeDocker(APP, project="production"),
    ],
)
def test_projects_that_do_not_own_the_port_are_refused(docker):
    with pytest.raises(InfrastructureProblem):
        deployment(docker).restart()
    assert [command[1] for command in docker.commands] == ["ps"]


def test_resources_distinguish_the_database():
    samples = deployment(FakeDocker(APP, DATABASE)).resources()
    assert [(s.service, s.database, s.memory_mib) for s in samples] == [
        ("backend", False, 64),
        ("db", True, 64),
    ]


def test_memory_units():
    assert parse_memory("1.5GiB") == 1536
    assert parse_memory("512KiB") == 0.5
    with pytest.raises(InfrastructureProblem):
        parse_memory("lots")
