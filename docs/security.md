# Security Considerations

## Authentication & Sessions

- Passwords are hashed with `bcrypt` (cost 12); plaintext passwords are never logged, stored, or exported.
- Session tokens are 32-byte cryptographically random values (`crypto/rand`). Only the `SHA-256` hash (`token_hash`) is persisted in PostgreSQL (`sessions` table).
- Raw session tokens are stored exclusively in `HttpOnly`, `SameSite=Lax` cookies (`chronos_session`). Set `COOKIE_SECURE=true` behind HTTPS in production.

## CSRF, CORS & HTTP Security

- Mutating API requests (`POST`, `PUT`, `PATCH`, `DELETE`) on authenticated routes require `X-CSRF-Token` matching the session's `csrf_token` via constant-time comparison (`subtle.ConstantTimeCompare`).
- CORS is restricted to origins configured in `CORS_ALLOWED_ORIGINS` (plus same-origin `Host`).
- Security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`, `Content-Security-Policy`) are attached to all backend responses.
- Request bodies are bounded by `REQUEST_MAX_BYTES` (default 10 MiB for universe imports).

## Database & Code Execution Safety

- All SQL queries use parameterized `$1, $2, ...` bindings via `pgx/v5`.
- Rule and event conditions use a strictly validated declarative AST (`AND`/`OR`, allowlisted field names, allowlisted comparison operators, bounded nesting depth and numerical ranges). No arbitrary code, shell commands, JavaScript, or dynamic SQL is ever executed.
- Exports exclude user credentials, password hashes, session tokens, and share metadata.

## Operational Limits

- Maximum ticks per simulation job are enforced server-side via `MAX_JOB_TICKS` (default `1000`).
- Database unique partial index `idx_sim_jobs_active_timeline` prevents concurrent conflicting jobs on the same timeline.
