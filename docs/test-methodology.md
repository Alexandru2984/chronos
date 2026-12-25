# Test methodology

## Principles

- **Requirements come from the specification.** Each criterion cites its sections. Where the text is
  ambiguous, the [register](ambiguities.md) defines what is accepted.
- **Every negative check has a positive control.** A test that expects a rejection first proves that
  the valid form of the same request works. Otherwise a wrong payload would look like validation.
- **Prerequisites do not count twice.** If a universe cannot be created, creation fails and checks
  that need a universe are `blocked`.
- **Errors are attributed.** After a transport error the evaluator probes `/healthz`. If the target
  still answers, the failure belongs to the participant; otherwise it is an infrastructure error.
  Any unexpected exception in the evaluator is an evaluator error.
- **Rate limits are respected.** After HTTP 429 the evaluator waits as requested, within limits, and
  repeats the request. A persistent limit blocks the check instead of failing it.
- **Only synthetic data.** Each suite registers its own accounts at the reserved domain
  `example.com` with generated passwords. No existing account or data is used.

## Suites

| Suite | Scope |
|---|---|
| `functional` | Simulation against fixtures, accounts, universes, rules, events, timelines, jobs, comparison, import and export including malformed and cyclic documents, health endpoints |
| `integration` | State, sessions, jobs and event idempotency across a restart; migrations; concurrent advances; branch isolation |
| `security` | Ownership isolation, anonymous access, session cookies, CSRF, CORS, headers, error format, malformed input, size and simulation limits |
| `browser` | 16 checks of mandatory workflows, forms, console errors, overflow, labels and keyboard login |
| `performance` | See [Performance methodology](performance-methodology.md) |
| `static` | 26 read-only checks of stack, structure, migrations, OpenAPI coverage, secrets, Compose contract and documentation |
| `test_evidence` | Results of the participant's own tests, supplied as machine-readable reports |
| `manual` | 13 checks decided by a reviewer |

Security checks are bounded. They send a small number of requests to the authorized target, use
only accounts they created and contain no exploitation, credential guessing or load.

Restart checks need `--authorize-restart PROJECT`. The evaluator asks Docker for the containers of
that Compose project, verifies that one of them publishes the evaluated port on 127.0.0.1, and
restarts only those container ids. Otherwise these checks are `not_tested`.

## Browser checks

One Chromium instance runs all workflows sequentially without retries. A persisted effect, such as
a new faction, is confirmed through the API. Core pages are visited once, at 1440x900, 1280x800 and
390x844. Screenshots are stored as `screenshots/<viewport>/<page>.png`, together with their digest.
Console errors, page errors and failed same-origin requests are recorded with every check.

There is no automatic score for visual quality; see the
[manual review checklist](manual-review-checklist.md).

## Evidence

Every live check stores its HTTP exchanges in `evidence/http/<check>.jsonl`. Passwords, tokens and
cookie values are removed by field name and by value before writing. Bodies are limited to 32 KiB
and carry a digest if they were truncated.

## Self-tests

`chronos-eval self-test` validates all assets and runs, in at most two processes and with at most
one browser:

- unit tests of the rubric, scoring, oracle, adapters, target policy, schemas, reports and CLI,
- a complete evaluation of the correct synthetic target, in which every live check must pass,
- one evaluation per injected defect, in which selected checks must have the expected status.
