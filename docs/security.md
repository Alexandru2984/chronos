# Security

## Implemented controls

- **Password hashing**: bcrypt (`bcrypt.DefaultCost`), no plaintext storage.
- **Session auth**: random 256-bit tokens, only SHA-256 token hash stored in DB; HttpOnly SameSite=Lax cookie.
- **Authorization**: backend checks universe ownership/read access on protected endpoints (`CanReadUniverse` / `IsUniverseOwner`). Timeline/job operations resolve owning universe.
- **Input validation**: email/password validation, required fields, UUID parsing, simulation bounds checks, rule validation, event shape validation.
- **SQL safety**: parameterized pgx queries throughout.
- **Simulation safety**: max tick limit (`MAX_SIM_TICKS`, default 1000), per-timeline lock/conflict on concurrent jobs, no arbitrary code execution.
- **HTTP headers**: basic `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy` set by API middleware.
- **Secrets**: no secrets committed; `.env.example` provided; DB not published.
- **Containers**: non-root backend user, no privileged mode, no host mounts, no Docker socket mount.

## CSRF

Session cookies use `SameSite=Lax` which mitigates common cross-site POST CSRF in modern browsers. For production deployments with cross-origin frontends, add explicit CSRF tokens/origin checks.

## Known gaps / recommendations

- No rate limiting on auth endpoints (add reverse-proxy or middleware rate limits).
- No email verification / password reset flow.
- CORS is not broadly opened (same-origin via nginx proxy) but should be explicitly configured for separate origins.
- Cookie `Secure` defaults to false for local HTTP; enable in TLS deployments.
- Import endpoint accepts JSON payloads; enforce request body size limits at proxy and add stricter schema validation for full-fidelity imports.
- Sharing UI is minimal; sharing is enforced at DB/API layer for read access.
- No audit logging beyond standard logs.
