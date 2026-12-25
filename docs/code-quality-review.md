# Code quality review

Objective properties, such as the technology stack, engine isolation, constraints, strict typing
and OpenAPI coverage, are checked automatically. The remaining judgements use the anchors below, so
that different reviewers reach similar results.

## Procedure

1. Review the evaluated commit without looking at its score or its model name where possible.
2. Read the same parts in every project: the request path of "advance a timeline" from handler to
   database, the worker, authorization, import, and the page that starts a simulation.
3. Start at 1.0. Every deduction needs a file and line and one sentence that explains the
   consequence. If no such consequence exists, there is no deduction.
4. Size, number of files, number of commits and personal style are not criteria.
5. If possible, two reviewers score independently and record the agreed value and the
   disagreement in the justification.

## Anchors

| Score | Meaning |
|---|---|
| 1.0 | No finding with a practical consequence |
| 0.75 | Isolated findings that are easy to correct |
| 0.5 | A recurring problem that makes changes or diagnosis harder |
| 0.25 | The property is mostly absent, with isolated good examples |
| 0.0 | The property is absent or the code cannot be reviewed |

## Questions for each check

| Check | Questions |
|---|---|
| `ARCH-02.layering-review` | Can the engine run without HTTP and the database? Do handlers contain business rules or SQL? |
| `ARCH-03.modularity-review` | Does each package have one purpose? Are there cycles, or one file that contains everything? |
| `ARCH-03.maintainability-review` | Can the main path be followed without guessing? Is logic duplicated? Is there dead code? |
| `ARCH-04.error-handling-review` | Are errors handled once, with context? Are any ignored? Do responses reveal internals? |
| `ARCH-05.transactions-review` | Are advancing, forking and importing atomic? Are there queries in loops over timelines or ticks? |
| `ARCH-06.concurrency-review` | Is the number of workers bounded? Do cancellation and shutdown end them? Is shared state protected? |
| `ARCH-07.type-safety-review` | Do types describe the domain? Are `any`, casts and unchecked assertions justified? |
| `DEP-04.accuracy-review` | Do the documented commands work? Are claimed features present? Are known gaps stated? |
