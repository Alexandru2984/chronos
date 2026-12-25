# Security

## Authentication & sessions

- Passwords are hashed with bcrypt (cost 12); plaintext passwords are never
  stored or logged.
- Sessions use a 256-bit random opaque cookie token; only its SHA-256 hash is
  stored server-side, with a 7-day expiry. Cookies are `HttpOnly`,
  `SameSite=Lax`, and `Secure` when `CHRONOS_COOKIE_SECURE=true` or the
  request arrives via HTTPS forwarding headers.
- Login failures return a generic "invalid email or password" error.

## Authorization

- Every protected handler enforces server-side authorization: the caller must
  own the universe or hold a read-only share. Readers cannot mutate, fork,
  simulate, share, or delete. Resources owned by others return
  `404` (no existence disclosure) for universes, timelines and jobs.

## CSRF & browser protections

- Mutating requests carrying an `Origin` header must originate from the same
  hostname as the request host (same-site semantics, ignoring port so dev
  proxies work); otherwise `403 csrf_rejected`. Combined with `SameSite=Lax`
  session cookies this blocks cross-site request forgery from browsers.
- Security headers on API and frontend responses: `X-Content-Type-Options:
  nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy:
  strict-origin-when-cross-origin`, and a restrictive
  `Content-Security-Policy` on API responses.
- No CORS wildcards: the SPA is served same-origin by the frontend proxy.

## Input & execution safety

- All SQL is parameterized (pgx); no string-built queries with user input.
- Request bodies are capped (10 MiB), simulation jobs are capped
  (`CHRONOS_MAX_JOB_TICKS`, default 1000 ticks), worker concurrency is bounded
  (`CHRONOS_WORKERS`, default 4), and event/rule predicates are size-limited
  declarative data — never executable code (no JS/shell/SQL/Go evaluation).
- Simulation arithmetic uses checked big-integer multiplication with
  saturation and clamping; resources cannot go negative or wrap around.
- Imports are validated (schema version, references, acyclic timelines,
  state hashes) before transactional persistence; exports contain no
  credentials, password hashes or session tokens.
- Destructive endpoints (universe/timeline delete) require explicit
  confirmation (`?confirm=true`) in addition to owner authorization.

## Deployment hardening

- Containers run as non-root users, PostgreSQL is not published to the host,
  the only published port binds to `127.0.0.1`, and resource limits are set
  per service. Database credentials come from environment variables only and
  are never committed (`.env` is git-ignored; `.env.example` has placeholders).
