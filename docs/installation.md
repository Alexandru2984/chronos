# Installation

Everything is installed inside the repository. No global packages are needed.

## Requirements

- Linux with Python 3.13 or later
- Node.js 24 with npm, for the browser suite
- Docker with Compose, only to deploy participants and to measure or restart them

## Python

```bash
python3 -m venv .venv
. .venv/bin/activate
pip install -r requirements.lock
pip install --no-deps -e .
```

`requirements.lock` pins every package, including the development tools. The evaluator runs from the
checkout because its rubric, fixtures and suites are repository files; a wheel is not supported.

## Browser suite

```bash
cd e2e
npm ci
npx playwright install chromium
```

`npm ci` installs the versions in `e2e/package-lock.json`. The last command downloads the matching
Chromium into the user's Playwright cache and does nothing if it already exists. Without this step,
browser checks are reported as `not_tested`.

## Verification

```bash
chronos-eval self-test                # about one minute, at most two processes and one browser
chronos-eval self-test --no-browser   # without Node.js
ruff check . && ruff format --check . && mypy
(cd e2e && npm run typecheck)
```
