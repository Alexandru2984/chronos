# Security findings

Preliminary, defensive, static review of the eleven submissions at the commits listed in the [comparative report](preliminary-analysis.md#participant-overview). No application was run and nothing was actively tested. This document names weaknesses and remediation categories; it deliberately contains no credential values and no exploitation steps.

The review was targeted, not exhaustive. A participant with fewer entries here has fewer *identified* issues, which is not a proof of security.

## Confidence classes

| Class | Meaning |
|---|---|
| Confirmed (static) | Directly visible in the source or configuration |
| Potential weakness | Depends on deployment, browser behaviour or timing |
| Configuration default | A built-in value that an operator is expected to override |
| Private verification | Cannot and should not be resolved in a public report |

## Severity rationale

- **High:** broad unauthorized access to other users' data or credentials. **None was identified.**
- **Medium:** limited cross-account exposure, a missing protection with a realistic impact, or an unbounded resource.
- **Low:** defence in depth, or a weakness with strong preconditions.

Integrity and reliability defects that are not security issues (for example non-transactional writes or branching defects) are covered in the participant reports.

## Findings

### Medium

| Participant | Finding | Class | Remediation category |
|---|---|---|---|
| beam-contributor | The job progress stream does not check ownership; it requires a signed-in user and a job identifier | Confirmed | Apply the same object-level authorization as the other job endpoints |
| beam-contributor | Session cookie `Secure` hard-coded off; `SameSite` not set | Confirmed | Configurable secure cookie attributes |
| iceman-contributor-free | Session cookie `Secure` hard-coded off | Confirmed | Configurable secure cookie attributes |
| iceman-contributor-free | Credentialed CORS allow-list matches origin prefixes | Potential | Exact origin matching |
| big-pickle, iceman-contributor-free, beam-contributor | No CSRF token or origin verification; reliance on cookie defaults | Potential | CSRF token or strict origin checks |
| big-pickle, iceman-contributor-free, beam-contributor | No request body size limit found | Confirmed | Body and import size limits |
| big-pickle | Each simulation job starts its own goroutine without a global cap | Confirmed | Bounded worker pool |

### Low

| Participant | Finding | Class | Remediation category |
|---|---|---|---|
| big-pickle, iceman-contributor-free, beam-contributor, muse-ember-1.1, gemini-4-neon-high, gemini-4-hydrogen-high, gemini-4-carbon-high | No authentication rate limiting found | Confirmed | Throttle login and registration |
| iceman-contributor-free | Session token also returned in a response body | Confirmed | Deliver session tokens only in protected cookies |
| beam-contributor | Wildcard CORS origin combined with the credentials flag | Confirmed | Explicit origin allow-list |
| big-pickle | Frontend container runs as root | Confirmed | Unprivileged runtime user |
| gemini-4-carbon-high | Compose supplies a built-in CSRF secret; the token also depends on the session | Configuration default | Require or generate a per-deployment secret |
| All except claude-sonnet-5.5-high | Compose supplies a default database password (literal and not overridable in beam-contributor); the database is not published | Configuration default | Require or generate a per-deployment password |

### Design choices to confirm against requirements

| Participant | Choice |
|---|---|
| deepseek-v4.1-flash, gemini-4-neon-high | Read-only sharing by revocable bearer link: anyone holding the link can read |
| gemini-4-carbon-high | An owner can make a universe readable by every authenticated user |

## Control coverage

✔ located, ✘ not located, ◐ partial. Presence is not proof of effectiveness.

| Participant | Password hashing | Stored session token | `SameSite` | CSRF / origin control | Rate limit | Body limit | Container hardening options |
|---|---|---|---|---|---|---|---|
| big-pickle | bcrypt | hashed | Lax | ✘ | ✘ | ✘ | ✘ |
| iceman-contributor-free | bcrypt | hashed | Lax | ✘ | ✘ | ✘ | ✘ |
| deepseek-v4.1-flash | bcrypt | hashed | Lax | origin | ✔ | ✔ | ◐ `no-new-privileges` |
| beam-contributor | bcrypt | hashed | unset | ✘ | ✘ | ✘ | ✘ |
| longcat-2.5 | Argon2id | hashed | Lax | token | ✔ | ✔ | ✘ |
| muse-ember-1.1 | bcrypt | hashed | Lax | origin host name | ✘ | ✔ | ✘ |
| hy4-flash | bcrypt | hashed | Strict | header and origin | ✔ | ✔ | ✘ |
| gemini-4-neon-high | Argon2id | hashed | Lax | token | ✘ | ✔ | ✔ read-only, `no-new-privileges` |
| gemini-4-hydrogen-high | bcrypt | hashed | Lax | token | ✘ | ✔ | ✘ |
| gemini-4-carbon-high | bcrypt | hashed | Lax | token | ✘ | ✔ | ✘ |
| claude-sonnet-5.5-high | Argon2id | hashed | Strict | origin and token | ✔ | ✔ | ✔ read-only, capabilities dropped, `no-new-privileges` |

The origin checks in deepseek-v4.1-flash and hy4-flash appear to conflict with their own proxy configuration, which is a functional problem (legitimate writes rejected), described in their participant reports. Weakening the check is not the appropriate fix; the proxy should forward the original host and port.

SQL statements are parameterized in the code inspected. Where the static suite flagged string concatenation for review, the inspected instances joined constant column lists.

## Secret exposure

GitGuardian raised alerts after the submissions were published. **The alert contents were not available to this analysis**, so no alert is confirmed or dismissed here.

What was checked, on the analyzed commits:

- The frozen evaluator's committed-secrets check passed for all eleven.
- A search of tracked files for private key blocks and common provider key formats, and of commit history for a subset of those formats, returned no match.
- No `.env` file is tracked.
- Password-like strings that were found are of these categories: Compose default values, CI service database passwords, test fixtures, documentation examples and constant names.

These categories commonly trigger secret scanners. Pattern searches cannot prove that no real credential was committed.

**Requires private verification:** the repository owner should reconcile every GitGuardian alert in private and, for any value that is or was ever real, revoke or rotate it. Removing it from the latest commit would not be sufficient, and submissions should stay unmodified for the benchmark record.
