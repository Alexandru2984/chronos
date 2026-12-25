# Rubric and scoring

`scoring/rubric.v1.json` defines 100 points in 8 categories, 53 criteria and 176 checks.
[All criteria](rubric-criteria.md) are listed in a generated table.

| Category | Points |
|---|---|
| SIM: Simulation correctness | 25 |
| FUNC: Functional completeness | 20 |
| ARCH: Architecture and code quality | 15 |
| SEC: Security and data integrity | 10 |
| UI: UI and UX | 10 |
| TEST: Automated testing | 10 |
| PERF: Performance | 5 |
| DEP: Deployment and documentation | 5 |

Lines of code, commit counts, model names, reputation and the participant's own claims are not
inputs. Test reports count only as evidence supplied by the operator.

## Structure

A criterion has points, specification references, an applicability statement and checks. Each check
has a weight within its criterion, a suite, required evidence and a rule:

- `binary`: 1 or 0.
- `proportional`: the satisfied fraction of enumerated items.
- `threshold_bands`: a measured metric mapped to fixed bands.

## Statuses

| Status | Meaning | Points |
|---|---|---|
| `passed`, `partially_passed`, `failed` | Observed behaviour | Awarded and lost by fraction |
| `not_applicable` | The requirement does not apply; needs a justification | Reported separately |
| `not_tested` | No evidence, for example no control found or no source supplied | Unresolved |
| `blocked` | A prerequisite failed, so this behaviour could not be observed | Unresolved |
| `infrastructure_error` | The environment or the evaluator failed | Unresolved |
| `requires_manual_review` | A person must decide | Unresolved |

Each result that did not pass also names who caused it: `participant`, `evaluator`, `environment`
or `undetermined`. Missing evidence is never a failure.

## Score

- Awarded, lost, unresolved and not applicable points always add up to 100. Points of unresolved or
  inapplicable checks are never redistributed to other checks.
- The report states the minimum (unresolved points lost) and maximum (unresolved points awarded).
- A score is `definitive` only if no required criterion is unresolved, the assets matched the freeze
  manifest and the standard workload was used. Otherwise the reasons are listed.
- Arithmetic uses exact fractions; values are rounded to four decimals only for output. The same
  results always give the same score.

## Manual reviews

Of 176 checks, 13 are always manual. Automated checks can also ask for a review, for example if the
specification allows several readings. A review entry needs a status, a justification and evidence.
Replacing a scored automated result additionally needs `"overrides_automated": true`; the original
result stays in the report under `overrides`.

## Leaderboard

Runs of the same model and harness are averaged. If any participant is not definitive, or a run has
an unknown or different baseline commit or prompt, the ranking is `provisional`: all ranks are null
and entries are sorted by model name. Equal scores share a rank.
