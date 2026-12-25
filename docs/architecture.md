# Architecture

```text
specification/   Original prompt, baseline commit and model matrix (unmodified input)
scoring/         Rubric and freeze manifest
fixtures/        Simulation fixtures and the ambiguity register
adapters/        Declarative mapping between the evaluator's domain and an API's payloads
functional/      Live checks of mandatory workflows        (pytest)
integration/     Persistence, recovery and consistency     (pytest)
security/        Bounded access control and hardening      (pytest)
e2e/             Browser workflows                         (TypeScript, Playwright)
performance/     Workload definitions
src/chronos_evaluator/
  rubric, scoring, results        Contracts and the scoring engine
  oracle/, fixtures               Reference simulation and its fixtures
  adapter, client, lab            Access to a target in terms of the domain
  target, lifecycle               Authorization of targets and restarts
  suites, pytest_plugin, browser, performance, static_analysis, test_evidence   Suite runners
  evaluation                      Orchestration of one evaluation
  aggregation, reporting          Benchmark reports and Markdown
  synthetic/                      Self-test target with injectable defects
schemas/, examples/               Generated public contracts and synthetic documents
tests/                            Self-tests of the evaluator
reports/                          Output, ignored by Git
```

## Flow of an evaluation

1. The CLI authorizes the target and checks that all assets match the freeze manifest.
2. Static analysis and test report parsing run if a source tree or reports were supplied. They only
   read files; participant code is never executed by the evaluator.
3. The live suites run sequentially: performance first, so that every participant is measured on an
   empty database, then functional, security, browser and integration. Reachability is checked
   before each suite.
4. Every suite returns results in one contract (`CheckResult`). Selected checks without a result are
   added as unresolved.
5. The scoring engine derives criteria, categories, coverage and the score. The report contains the
   raw suite results, so every derived value can be recomputed and is verified before aggregation.

## Design decisions

- **Adapters instead of guesses.** The specification mandates endpoints but not payloads. Tests are
  written against domain operations, and a declarative adapter maps them. See
  [Adapters](adapters.md).
- **Oracle and tests are separate.** Expected values come from fixtures derived by hand. The oracle
  is verified against the fixtures, not the other way round.
- **Process isolation.** The pytest and Playwright suites run in subprocesses with a time limit and
  stream their results, so a crash or a timeout preserves what was already measured.
- **The synthetic target is not an application.** It is an in-memory HTTP stub around the oracle
  with 13 injectable defects. It exists only to test the evaluator and has no persistence, frontend
  design or production code paths.
