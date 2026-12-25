# Manual review checklist

`chronos-eval review-template` creates an entry for each pending manual check. Complete `status`,
`fraction` (only for `partially_passed`), `justification` and `evidence`. For code, see
[Code quality review](code-quality-review.md).

## Interface

Use the stored screenshots, then confirm interactively in the running application.

`UI-04.states-review`, 0.25 each:

- [ ] Loading states show that work is in progress.
- [ ] Empty lists explain what to do next.
- [ ] Errors state what failed in understandable words.
- [ ] Destructive actions ask for confirmation.

`UI-05.responsive-review`, one third for each viewport on which every captured page is usable:

- [ ] 1440x900
- [ ] 1280x800
- [ ] 390x844

`UI-07.visual-review`, 0.2 each:

- [ ] Spacing, typography and colours are consistent between pages.
- [ ] Text and controls are readable in the light theme.
- [ ] Text and controls are readable in the dark theme.
- [ ] The most important action and information of each page are recognizable at a glance.
- [ ] Charts and the timeline graph have readable labels and legends.

Judge only these statements. Personal taste is not a criterion.

## Tests

`TEST-02.backend-topics`, 1/18 for each topic of specification section 21 with a test that would
fail if the behaviour were broken. Record the test name.

- [ ] Reference simulation scenario
- [ ] Deterministic execution
- [ ] Resource shortage behavior
- [ ] Population changes
- [ ] Numerical boundaries
- [ ] Invalid rule rejection
- [ ] Scheduled event execution
- [ ] Conditional event execution
- [ ] Event execution idempotency
- [ ] Timeline branching
- [ ] Historical snapshot integrity
- [ ] Parent and child isolation
- [ ] Replay consistency
- [ ] Concurrent simulation job rejection
- [ ] Job cancellation
- [ ] Authentication
- [ ] Authorization
- [ ] Import validation

`TEST-04.e2e-workflows`, 1/6 for each workflow tested end to end without mocked API responses:

- [ ] Registration and login
- [ ] Universe creation
- [ ] Faction creation
- [ ] Simulation execution
- [ ] Timeline branching
- [ ] Timeline comparison
