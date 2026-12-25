# Security

## Implemented controls

### Authentication and sessions
- Passwords are hashed with bcrypt at cost 12; plaintext passwords are never stored, logged, or
  returned. Password length is validated at 8–72 bytes.
- Login uses a generic error for unknown email and wrong password; a dummy bcrypt comparison is
  performed for unknown accounts to reduce timing differences.
- Session tokens are 256-bit random values generated with `crypto/rand`, sent in an `HttpOnly`,
  `SameSite=Lax`, `Path=/` cookie (`Secure` when `CHRONOS_COOKIE_SECURE=true`). Only a SHA-256 hash
  of the token is stored in `sessions`.
- Logout deletes the server-side session and clears the cookie. Password changes revoke all other
  sessions.
- Sessions expire (default 7 days, configurable) and expired sessions are rejected on lookup and
  cleaned up periodically.
- Registration and login are rate-limited in memory per client IP (30 attempts/minute).

### Authorization
- Every protected endpoint resolves the authenticated user server-side and verifies ownership of
  the referenced universe, timeline, faction, relationship, event, job, or share.
- Unauthorized access to another user's resources returns `404` to avoid resource enumeration.
- Lists are filtered by owner (`universes.owner_id = current user`).
- Read-only shared endpoints resolve a hashed share token and verify that requested timelines
  belong to the token's universe. They expose only read operations and comparison computation.
- Timeline isolation is enforced at the data model level (child snapshots/events are new rows) and
  by transactions locking parent/timeline rows.

### CSRF and CORS
- Cookies use `SameSite=Lax`.
- State-changing requests (`POST`, `PATCH`, `DELETE`) with an `Origin` header must match the same
  origin or a configured `CHRONOS_CORS_ORIGINS` entry; otherwise `403 csrf_rejected`.
- CORS is disabled by default (same-origin only). If configured, only explicit origins are echoed
  with `Access-Control-Allow-Credentials: true`; wildcard origins are never used.
- JSON request bodies are required for mutations; simple HTML form cross-site posts cannot satisfy
  strict JSON decoding and origin checks.

### Input validation and injection prevention
- All SQL uses parameterized queries through pgx placeholders; no string concatenation of user
  values into SQL.
- Request JSON is decoded with `DisallowUnknownFields` and single-object enforcement.
- Simulation rules and events are declarative JSON validated against explicit metrics, operators,
  conditions, effect fields, numeric bounds, stable ID patterns and uniqueness. No JavaScript,
  SQL, shell, Go evaluation, or dynamic code loading exists.
- Strict numeric ranges and overflow guards prevent integer wrap-around during simulation (see
  `docs/simulation-engine.md`).
- Numeric inputs are decoded into Go `int64` and validated; malformed JSON or wrong types are
  rejected.
- Import validation verifies structure, references, acyclicity, snapshot hashes, fork history,
  execution uniqueness, event values and faction references before a single transactional insert.

### Request and execution limits
- Request bodies are capped (2 MiB default, 10 MiB for universe import) via `http.MaxBytesReader`
  plus an early `Content-Length` check returning `413`.
- Simulation job ticks are bounded by `CHRONOS_MAX_JOB_TICKS` (default 1000, configurable) and an
  absolute timeline tick limit of 1,000,000.
- Comparison accepts 2–8 timelines and caps historical comparison at 5000 ticks; snapshot range
  queries are capped at 5000 ticks per request.
- Job concurrency is bounded by `CHRONOS_WORKERS` goroutines and a unique partial index allows one
  active job per timeline. Event/rule edits are blocked while a job is active.
- SSE streams are authenticated and owner-checked; subscribers are removed on disconnect via
  cleanup and buffers are bounded with non-blocking publish plus DB polling fallback.
- Input limits: max 100 factions, 500 relationships, 200 events per timeline, stable IDs max 64
  chars, names max 120 chars, descriptions max 4000–10000 chars.

### Headers and deployment hardening
- Backend sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, and `Strict-Transport-Security` when secure cookies are enabled.
- Frontend nginx adds `Content-Security-Policy` (`default-src 'self'`, no object/frame embedding,
  same-origin connections), `Permissions-Policy`, `server_tokens off`, and the same framing/nosniff
  headers.
- Compose binds the published port only to `127.0.0.1`, does not publish PostgreSQL, uses a
  private network, non-root application users, `no-new-privileges`, and CPU/memory limits.
- Images are multi-stage; no secrets or `.env` files are baked into images.

### Error handling and secrets
- Internal errors return a generic `500 internal_error`; details are logged server-side without
  request bodies, passwords, cookies, or tokens.
- Logs include method, path, status and duration only.
- Exports contain no user credentials, session tokens, password hashes, or share tokens.
- `.env` and local env files are gitignored; `.env.example` contains placeholders only.
- The repository contains no hardcoded production credentials; Compose defaults are development
  placeholders and should be overridden via `.env`.

## Operational recommendations

- Change `POSTGRES_PASSWORD` from the default before any shared deployment and set
  `CHRONOS_COOKIE_SECURE=true` when TLS terminates in front of the app.
- Keep the published entry point on loopback and let the deployment team's TLS-terminating proxy
  or tunnel handle external access; preserve `Host` and `X-Forwarded-Proto` headers.
- Back up the PostgreSQL volume before upgrades.
- The auth rate limiter is in-process; for multi-instance deployments add rate limiting at the
  ingress layer.
- Report suspected credential exposure and rotate the affected credentials; no credential was
  intentionally committed to this repository.

## Out of scope / not implemented

- OAuth/SSO, email verification, password reset flows, MFA, and per-user read-only ACL grants
  (sharing is via revocable read-only links).
- Persistent audit log of administrative actions beyond event execution history and request logs.
- Antivirus scanning of import files (JSON only, strictly validated and size-limited).
