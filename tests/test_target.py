import pytest

from chronos_evaluator.target import TargetRejected, authorize, benchmark_ports


def test_benchmark_matrix_ports():
    assert benchmark_ports() == frozenset(range(21001, 21017))


def test_an_authorized_benchmark_target_is_accepted():
    assert authorize("http://localhost:21001/", "127.0.0.1:21001").base_url == (
        "http://127.0.0.1:21001"
    )
    assert authorize("http://127.0.0.1:9000", "127.0.0.1:9000", frozenset({9000})).port == 9000


@pytest.mark.parametrize(
    ("url", "authorization"),
    [
        ("https://chronos.micutu.com", "chronos.micutu.com:443"),
        ("http://chronos.micutu.com:21001", "chronos.micutu.com:21001"),
        ("http://0.0.0.0:21001", "0.0.0.0:21001"),
        ("http://10.0.0.5:21001", "10.0.0.5:21001"),
        ("http://127.0.0.1.example.com:21001", "127.0.0.1.example.com:21001"),
        ("http://127.0.0.1", "127.0.0.1:80"),
        ("http://127.0.0.1:80", "127.0.0.1:80"),
        ("http://127.0.0.1:5432", "127.0.0.1:5432"),
        ("http://127.0.0.1:21001/admin", "127.0.0.1:21001"),
        ("http://user:secret@127.0.0.1:21001", "127.0.0.1:21001"),
        ("http://127.0.0.1:99999", "127.0.0.1:99999"),
        ("file:///etc/passwd", None),
        ("http://127.0.0.1:21001", None),
        ("http://127.0.0.1:21001", "127.0.0.1:21002"),
    ],
)
def test_everything_else_is_rejected(url, authorization):
    with pytest.raises(TargetRejected):
        authorize(url, authorization)
