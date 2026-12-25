# Chronos evaluator

Independent evaluation framework for implementations of the Chronos specification
(`specification/PROMPT.md`). It scores a running deployment, its source tree and the reports of its
own tests against a versioned 100-point rubric, and writes self-contained JSON and Markdown reports.

The rubric, fixtures, reference oracle and suites were derived only from the specification. No
participant implementation was inspected, and no participant has been evaluated.

## Quick start

```bash
python3 -m venv .venv && . .venv/bin/activate
pip install -r requirements.lock && pip install --no-deps -e .
(cd e2e && npm ci && npx playwright install chromium)

chronos-eval self-test     # validates all assets and evaluates a built-in synthetic target
chronos-eval evaluate      # the synthetic evaluation alone; never contacts another target
```

Participants are only evaluated when the target, its port and any restart are authorized
explicitly. See [Evaluating participants](docs/evaluating-participants.md).

## Commands

| Command | Purpose |
|---|---|
| `validate-rubric` | Check weights, rules and identifiers |
| `validate-fixtures` | Compare hand-derived fixtures with the reference oracle |
| `validate-result FILE` | Validate a document against its published JSON Schema |
| `list-tests` | List checks, optionally by category or suite |
| `self-test` | Verify the evaluator itself with synthetic targets |
| `evaluate` | Evaluate one run |
| `review-template`, `review` | Create and apply manual reviews |
| `aggregate` | Combine the reports of several runs and models |
| `report` | Render a report as Markdown |
| `generate`, `freeze` | Maintain generated files and the integrity manifest |

`chronos-eval COMMAND --help` describes all options, `chronos-eval --help` the exit codes.

## Documentation

- [Installation](docs/installation.md)
- [Architecture](docs/architecture.md)
- [Rubric and scoring](docs/rubric.md), [all criteria](docs/rubric-criteria.md)
- [Reference oracle](docs/reference-oracle.md), [specification ambiguities](docs/ambiguities.md)
- [Test methodology](docs/test-methodology.md), [adapters and UI maps](docs/adapters.md)
- [Performance methodology](docs/performance-methodology.md)
- [Code quality review](docs/code-quality-review.md),
  [manual review checklist](docs/manual-review-checklist.md)
- [Result schemas](docs/result-schemas.md), [dashboard contract](docs/dashboard-integration.md)
- [Evaluating participants](docs/evaluating-participants.md)
- [Reproducibility](docs/reproducibility.md), [limitations](docs/limitations.md)
