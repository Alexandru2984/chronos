# Security

## Authentication and sessions

- Passwords hashed with bcrypt (cost 12 by default; `CHRONOS_BCRYPT_COST`), never stored or logged in plaintext. Passwords limited to 8–72 bytes.
- Sessions: 32 random bytes (`crypto/rand`), only SHA-256 hash stored in `sessions`; cookie `chronos_session` is `HttpOnly`, `SameSite=Strict`, `Secure` when `CHRONOS_COOKIE_SECURE=true`, `Path=/`.
- Login throttling: 10 failed attempts per IP+email per 15 minutes (`CHRONOS_LOGIN_RATE_LIMIT`); expired sessions are deleted.
- Changing a password invalidates all existing sessions for that account.

## Authorization

- Every protected REST endpoint resolves the universe and enforces ownership (`owner`) or explicit read-only share (`read`) on the backend.
- Shared users can read universes, timelines, snapshots, executions, exports and comparisons; mutations and simulation jobs require ownership.
- Shares are granted only by the owner via email or user ID and can be revoked.
- `User.PasswordHash` is excluded from all JSON responses.

## CSRF, CORS and headers

- Combined same-site cookie + custom request header: state-changing requests must send `X-Chronos-Request: chronos` and, when Origin/Referer is present, match the request host or an explicitly allowed origin.
- CORS allows only origins listed in `CHRONOS_CORS_ORIGINS` (empty by default → same-origin only), with credentials allowed and explicit methods/headers.
- Security headers: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`, `Content-Security-Policy`, `Cache-Control: no-store` on API responses.

## Input, data and execution safety

- All SQL uses pgx parameterized queries; no string-interpolated user input in SQL.
- Request bodies are size-limited (2 MiB default, 4 MiB at nginx) and strictly decoded with `DisallowUnknownFields` and trailing-data rejection.
- Declarative rules and predicates only: no JavaScript, shell, SQL, Go source or dynamic code execution. Condition depth, group size, entity counts, effects and numeric ranges are validated at API and engine boundaries.
- Simulation job length and concurrency are bounded; the engine uses saturating big-integer arithmetic to prevent overflow.
- Import validates format/version, canonical hash of every snapshot, acyclic timeline graph, entity references and execution tick ranges before committing a single transaction.
- Secrets are supplied via environment/`.env` (gitignored); `.env.example` contains placeholders only; PostgreSQL is never published to the host.
