# Reproducibility

## Frozen assets

`scoring/freeze.v1.json` contains the SHA-256 digests of the specification, rubric, fixtures,
workload, default adapter and UI map, all suites, the scoring code and the dependency locks.

- `evaluate` refuses to evaluate a participant if any of these files differ. With
  `--allow-unfrozen` it continues, but the score can never be definitive.
- Every report contains the digests of the manifest, rubric, adapter, UI map and workload.
- Participant adapters, UI maps, documentation and the synthetic target are not frozen, because
  they cannot change what a check requires. Adapters and UI maps are identified by their own digest.

Any change to a frozen asset needs a new version (`rubric_version`, `workload_version` or
`EVALUATOR_VERSION`), `chronos-eval generate`, `chronos-eval freeze`, a commit, and a new evaluation
of every participant. Reports of different versions cannot be aggregated.

## Repeating an evaluation

1. Check out the evaluator commit and install from `requirements.lock` and `package-lock.json`.
2. `chronos-eval freeze --check` must succeed.
3. Deploy the participant commit from the report on an empty database.
4. Run the same command with the same adapter and UI map, whose digests must match.

Functional, integration, security and static results are deterministic for a deterministic target.
Performance values vary; the report contains the load, all repetitions and their variation.

## Recomputing a score

A report contains its raw results. Aggregation recomputes every criterion, category and total from
them and rejects reports whose derived values differ. This detects manual edits of scores, but it is
not a signature: whoever can edit the raw results can also recompute them. Keep reports in a
location with controlled write access.
