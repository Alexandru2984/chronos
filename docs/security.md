# Security

## Authentication and sessions

- Passwords are hashed with bcrypt (cost default) before storage.
- Plaintext passwords are never stored.
- Sessions are random 256-bit tokens; only SHA-256 token hashes are stored in the database.
- Session cookie is `HttpOnly`, `SameSite=Lax`, and scoped to `/`.
- Logout deletes the server-side session record.

## Authorization

- Protected API endpoints require authentication.
- Universe access is enforced server-side: owner or explicit read share.
- Write operations (update/delete/simulate/fork/event creation/sharing) require owner permission.
- Timeline and job operations resolve authorization through the owning universe.

## Input validation

- JSON request bodies are validated.
- Simulation rules are validated (ranges, non-negative values, valid operators/fields).
- Events are validated (kind, trigger, condition, effects).
- Initial state is validated (non-negative resources, technology/stability ranges, relationship bounds).
- Imported documents are validated before persistence (structure, references, cycles, numeric ranges).

## Database safety

- SQL uses parameterized queries (pgx).
- Foreign keys and constraints enforce referential integrity.
- Transactional writes are used for tick persistence and imports/forks.

## Runtime protections

- Request body size limit at reverse proxy (`client_max_body_size 2m`).
- Simulation job length limited by `MAX_SIM_TICKS` (default 1000).
- Bounded worker pool for simulation jobs.
- Concurrent active simulation jobs for the same timeline are rejected.
- No arbitrary code execution; rules/events are declarative data.

## HTTP security headers

The backend and frontend set defensive headers including:

- `X-Content-Type-Options: nosniff`
- `X-Frame-Options: SAMEORIGIN`
- `Referrer-Policy: strict-origin-when-cross-origin`
- `Permissions-Policy: geolocation=(), microphone=(), camera=()`

## Secrets and configuration

- Database credentials are supplied via environment variables.
- `.env.example` contains placeholders only.
- No secrets are committed.

## Known security limitations

- CSRF token middleware is not implemented; cookie auth relies on SameSite=Lax and JSON API usage.
- Session cookie `Secure` flag is not forced by the backend (suitable behind local HTTP; should be enabled when behind HTTPS termination).
- Rate limiting is not implemented.
- Password reset/email verification is not implemented.
