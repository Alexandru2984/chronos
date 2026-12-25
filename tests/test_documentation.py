import re
import shlex

import pytest

from chronos_evaluator.cli import build_parser
from chronos_evaluator.paths import DOCS, ROOT

PAGES = [ROOT / "README.md", *sorted(DOCS.glob("*.md"))]


def anchors(text):
    titles = re.findall(r"^#+ (.+)$", text, re.M)
    return {re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-") for title in titles}


@pytest.mark.parametrize("page", PAGES, ids=lambda path: path.name)
def test_links_resolve(page):
    for link in re.findall(r"\]\(([^)]+)\)", page.read_text(encoding="utf-8")):
        name, _, anchor = link.partition("#")
        target = (page.parent / name).resolve() if name else page
        assert target.is_file(), link
        if anchor:
            assert anchor in anchors(target.read_text(encoding="utf-8")), link


def test_documented_commands_are_accepted_by_the_parser():
    commands = []
    for page in PAGES:
        text = page.read_text(encoding="utf-8").replace("\\\n", " ")
        for block in re.findall(r"```bash\n(.*?)```", text, re.S):
            lines = (line.strip() for line in block.splitlines())
            commands += [line for line in lines if line.startswith("chronos-eval ")]
    assert len(commands) > 10
    for command in commands:
        build_parser().parse_args(shlex.split(command, comments=True)[1:])


def test_every_page_is_reachable_from_the_readme():
    text = (ROOT / "README.md").read_text(encoding="utf-8")
    assert {page.name for page in DOCS.glob("*.md")} == set(re.findall(r"docs/([\w-]+\.md)", text))
