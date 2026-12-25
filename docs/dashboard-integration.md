# Dashboard integration contract

The dashboard (chronos.micutu.com) reads result documents. It never writes to this repository,
starts evaluations or contacts participants. This repository does not contain the dashboard.

## Input

Copy these files to the dashboard's own storage. They do not depend on participant workspaces.

| File | Use |
|---|---|
| `benchmark.json` | Leaderboard and comparison; `benchmark-report` schema |
| `<run>/evaluation.json` | Details of a run; `evaluation-report` schema |
| `<run>/screenshots/**` | Images referenced by `screenshots[].path` |

`<run>/evidence/`, `<run>/raw/` and `evaluator.log.jsonl` are for auditors. Credentials are removed
from them, but they contain complete API responses. Do not publish them without a review.

`examples/` contains synthetic documents for development, all marked with `"synthetic": true`.

## Rules for the display

1. Validate every document against `schemas/v1/` and refuse other `schema_version` values.
2. Show ranks only if `leaderboard.ranking_status` is `definitive`. Otherwise show the entries in
   the given order without positions, and show `provisional_reasons`.
3. If `score.definitive` is false, show the range from `minimum` to `maximum`, not only
   `points_awarded`. Do not present unresolved points as lost.
4. Show `null` as "unknown". Never replace it with zero or an average.
5. Show implementation time and provider waiting time separately.
6. Label synthetic documents clearly and never mix them with real results.
7. Do not compute scores. If a value seems wrong, correct it in the evaluator.
8. Treat all strings as untrusted text. Messages can quote responses of a participant, so escape
   them and do not render them as HTML or Markdown.

## Main fields

- `leaderboard.entries[]`: `rank`, `model_id`, `score`, `score_minimum`, `score_maximum`,
  `category_scores`, `run_count`, `definitive`
- `participants[].runs[]`: score, categories, timing, tokens and missing data of each run
- `checks[]` in an evaluation report: `status`, `fraction`, `attribution`, `message`, `evidence[]`
- `suites[].measurements[]` of the performance suite: value, repetitions and variation

Replace files atomically (write to a temporary name, then rename), as the evaluator does.
