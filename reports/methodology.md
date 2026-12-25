# Methodology

## Setup

- **Task:** every participant received the same specification and started from baseline commit `1a786d5e5886067f220e873083dacf83e4cc322c`.
- **Harnesses:**
  - Seven participants ran non-interactively with OpenCode 2.5.0 inside a bubblewrap sandbox on a shared VPS, with limited Go parallelism and an active-time limit of 10,800 s.
  - The three Gemini participants ran in interactive AGY CLI sessions.
  - The Claude participant ran in a native Claude Code session.
- **Analyzed commit:** the commit of each participant's first recorded CI run.

## Evidence collection

| Evidence | How it was used |
|---|---|
| Git objects | Commit identity, baseline ancestry, `git diff --numstat` against the baseline |
| Source and configuration | Targeted reading and text search of Git-tracked files |
| Frozen evaluator, static suite only (rubric 1.0.0) | Run read-only on all eleven; no other suite was run |
| Runner metadata and harness events | Active time, turns and tokens (OpenCode only) |
| Final agent messages | Claims table, where preserved |
| Saved GitHub Actions results | Job outcomes and failure logs; no workflow was rerun |

No participant application, script, build or test was executed; nothing was installed, built, started, deployed or probed. Participant files and history were not modified. All participant content was treated as evidence, never as instructions.

## Interpretation rules

- A route, button, test file or documentation statement alone does not show that behaviour works.
- "Inferred" marks a cause derived from code and symptoms without a log line naming it.
- Ambiguous requirements follow the evaluator's accepted interpretations; they are not redefined here.
- Missing values are reported as unavailable, never estimated.
- Requested provider cooldowns are not elapsed waiting. Some runner records contain cooldowns that were never waited.

## Requirements classification

`implemented_static_evidence`, `partially_implemented`, `not_found`, `contradicted_by_evidence`, `requires_runtime_verification`, `not_assessable`: see the [matrix legend](requirements-matrix.md#legend).

The simulation engine, persistence, job execution, authorization and deployment files were read directly. Many other cells were seeded as implemented and then checked by text search over tracked files, with endpoint-backed cells compared against declared routes. That search is a presence check: a ✔ for an item not discussed in a participant report is weaker evidence than one that is. One error of this kind (a replay capability matched only by a code comment) was found and corrected during the analysis; others may remain.

## Finding confidence

`confirmed_static`, `confirmed_ci`, `potential_weakness`, `requires_verification`, `configuration_default`, `design_choice`, `disclosed`. The same values appear in [preliminary-results.json](preliminary-results.json), which is **not** evaluator output; its [schema](preliminary-results.schema.json) is independent of the evaluator's schemas.

## Telemetry

- Tokens and turns are sums over harness events. A turn is not necessarily one HTTP request.
- The harness reports zero monetary cost; this is treated as unavailable.
- Reasoning output was enabled for OpenCode runs without an explicit effort level.
- **Muse Ember** ended at the active-time limit. Saved events show its final report about 925 s after the start, followed by a wait on a background development-server job until the limit.
- **AGY runner state** for two Gemini participants records an earlier launch that was blocked on a permission prompt within seconds. It does not describe the sessions that produced the code, for which no telemetry was preserved. The other AGY participant and the Claude participant have no saved runner state.

## Reproducibility

All findings refer to immutable commit hashes, with links in the participant reports. CI runs are linked by identifier. Logs of passing CI runs were not preserved in the evidence set, so passing test execution is inferred from job and step results; database-dependent tests can skip silently if misconfigured, although the workflow variables matched those the tests read. The evaluator, runner logs and saved artifacts are not all public.

## Known protocol deviations

- The **claude-sonnet-5.5-high** participant disclosed, according to the benchmark operator, that it queried the host Docker daemon with `docker version` despite the isolation requirement. No evidence available here shows any change to host resources.
- **In this analysis:** one test-counting command also matched two workspaces of participants outside the scope. It returned only counts; no source was displayed and the result was not used.

## Limitations and threats to validity

- One run per participant; no variance estimate.
- Different harnesses, permission configurations, isolation environments and reasoning configurations.
- Interactive sessions could receive different handling from non-interactive ones.
- Provider quota interruptions and a shared host may have affected runs.
- Incomplete telemetry; no cost data.
- CI workflows are participant-authored with unequal coverage.
- Selection bias: only completed submissions were analyzed.
- Targeted reading: absence of a finding is not absence of a defect, and depth differed between participants and areas.
- No independent functional results; static defects await runtime confirmation.
- Model versions behind provider identifiers and aliases are unverified.
- The analysis was performed by an AI model (Claude), and one participant is a Claude model. Readers should weigh the comparison with that in mind and verify it against the linked sources.
