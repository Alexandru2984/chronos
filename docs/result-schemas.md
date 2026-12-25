# Result schemas

`schemas/v1/` contains JSON Schemas (draft 2020-12) generated from the models in
`src/chronos_evaluator/results.py`. `examples/` contains a synthetic document for each type.

| Schema | Content | Example |
|---|---|---|
| `evaluation-report` | Complete, self-contained result of one run | `evaluation-definitive.json`, `evaluation-provisional.json` |
| `benchmark-report` | Participants and leaderboard | `benchmark-definitive.json`, `benchmark-provisional.json` |
| `participant-aggregate` | All runs of one model and harness | `participant-aggregate.json` |
| `leaderboard-entry` | One row of the leaderboard | `leaderboard-entry.json` |
| `run-metadata` | Model, provider, harness, commits, timing, tokens (input) | `run-metadata.json` |
| `environment-metadata` | Host, versions and load | `environment-metadata.json` |
| `check-result`, `criterion-result` | Results of a check and a criterion | embedded in reports |
| `functional-result`, `integration-result`, `security-result` | Raw suite results | same names |
| `browser-result`, `screenshot-metadata` | Browser results, issues and screenshots | `browser-result.json` |
| `performance-result` | Measurements with all repetitions | `performance-result.json` |
| `manual-review` | Reviewer decisions (input) | `manual-review.json` |
| `coverage` | Resolved and unresolved points and checks | `coverage.json` |
| `rubric`, `adapter`, `simulation-fixture`, `ambiguity-register` | Versioned assets | the assets themselves |

```bash
chronos-eval validate-result examples/evaluation-definitive.json
chronos-eval validate-result run.json --schema run-metadata
```

## Conventions

- `schema_version` is the version of the contract. Within version 1, fields may be added but not
  removed or reinterpreted. Schemas reject unknown fields, so validate with the schemas of the same
  evaluator version.
- `null` means unknown. Unknown run metadata is also listed in `missing_data`. No value is estimated.
- Times are ISO 8601 with a time zone; durations are in seconds unless the name ends in `_ms`.
- Evidence paths are relative to the run directory and cannot leave it.

## Timing

`timing` separates `implementation_seconds` from `provider_waiting_seconds`, which contains rate
limits and outages listed in `interruptions`. `attempt` numbers the runs of a model;
`attempt_count` counts the agent sessions needed within a run.
