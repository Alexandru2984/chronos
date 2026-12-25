# Limitations

## Coverage

- Payload shapes are not specified. Without a verified adapter, many checks of a correct target
  remain `blocked` or `not_tested`. The same applies to the UI map.
- The rubric needs manual reviews for 13 checks, so no evaluation is definitive without a reviewer.
- Not checked automatically: relationships beyond their effect in simulations, simulation progress
  in the interface, user settings, the theme switch, and screen reader behaviour. They are covered
  only as far as the manual checks mention them.
- Keyboard accessibility is tested for the login. Labels are tested for presence, not for quality.
- Only Chromium is used.

## Accuracy

- Static checks use patterns. Suspicious findings lead to a manual review, not to a failure, but
  unusual project layouts may still be missed.
- The secret scan recognizes common formats only.
- The browser heuristics may press a wrong control with a similar name. Inspect the failure
  screenshot before accepting a browser failure.
- The security suite detects missing basic protections. It is not a penetration test.
- Reports of a participant's tests are supplied by the operator. The evaluator parses them but does
  not run the tests.

## Performance

- The host is shared and the client runs on it. Results are indicative and use wide bands.
- Container memory is sampled every two seconds, so short peaks can be missed.
- Startup time is measured with one authorized restart.

## Verification status

All suites were exercised against the synthetic target, which was written together with the
evaluator. No independent implementation of the specification has been evaluated yet. The Docker
code paths (container discovery, restart, resource usage) were tested with simulated Docker output
only. Verify both with a disposable deployment before the first real evaluation; see
[Evaluating participants](evaluating-participants.md#before-the-first-evaluation).
