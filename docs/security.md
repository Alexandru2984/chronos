# Security considerations

## Authentication and sessions

- Passwords are hashed with Argon2id (m=64 MiB, t=3, p=4, 32-byte key) and
  verified in constant time. Plaintext passwords are never stored or logged.
- Session tokens are 256-bit random values; only SHA-256 digests are persisted.
  Cookies are HTTP-only, `SameSite=Lax`, path-scoped and optionally `Secure`.
- Login attempts are rate-limited per account/IP in a process-local limiter.

## CSRF and CORS

- State-changing requests require an `X-CSRF-Token` header matching the session
  token (double-submit pattern), so cross-site forms cannot mutate data even if
  cookies are sent.
- CORS is disabled by default. Deployments may list explicit origins through
  `CORS_ORIGINS`; credentials are only exposed to those exact origins.

## Authorization

- Every protected endpoint resolves the caller server-side. Universe reads
  require ownership or an explicit read-only share; mutations require
  ownership. Shared users receive `403` for mutations and `404` for universes
  they cannot see, avoiding resource enumeration.
- Jobs, timelines, snapshots and events are always accessed through their
  parent universe authorization check.

## Input handling and injection

- All SQL uses parameterized pgx queries (`$1`, `$2`, ...). No string-built
  SQL.
- Request bodies are decoded with unknown-field rejection and bounded by
  `MAX_REQUEST_BYTES_MB`.
- Domain validation enforces identifier syntax, uniqueness, numeric ranges,
  relationship bounds and effect references before persistence.
- Imported documents are validated field-by-field, checked for cycles, and
  their snapshot hashes are recomputed before anything is written inside one
  transaction.
- The rule engine is declarative data; there is no JavaScript, shell, SQL or Go
  code execution from user input.

## Transport and headers

- Baseline headers: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: strict-origin-when-cross-origin`, a restrictive CSP and
  `Permissions-Policy`.
- The published port binds only to `127.0.0.1`. External TLS termination is the
  deployment team's responsibility; set `COOKIE_SECURE=true` behind HTTPS.
- PostgreSQL is not published and lives on an internal Compose network.

## Operational

- Containers run as non-root users; no privileged mode, host networking or
  Docker socket mounts.
- Secrets come from environment variables / `.env`; `.env.example` contains
  placeholders only and `.env` is git-ignored.
- SSE subscribers are bounded per topic and publishers never block on slow
  clients.

## Known trade-offs

- The login rate limiter is in-memory, so it is effective per backend instance
  rather than cluster-wide.
- Session invalidation relies on database revocation; a stolen raw cookie
  remains valid until expiry or revocation, which is why cookies are HTTP-only
  and CSRF is enforced.
- Exported documents contain no credentials, but they do contain simulation
  content and share emails; treat them as sensitive to the owner.
