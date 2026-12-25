# Chronos Security Architecture

## Authentication & Session Security

- **Password Hashing**: Passwords are hashed using Argon2id (`time=2, memory=32 MiB, threads=2, keyLen=32`) with a 16-byte cryptographically random salt (`crypto/rand`). Plaintext passwords are never stored or logged.
- **Session Storage**: Session tokens are 256-bit random values issued in `HttpOnly`, `SameSite=Lax` cookies (`Secure` when `COOKIE_SECURE=true`). Only their SHA-256 hex digest (`token_hash`) is stored in PostgreSQL; raw tokens are never persisted.
- **CSRF Protection**: Each session generates a 256-bit CSRF token stored in PostgreSQL as `csrf_token_hash` (SHA-256). All cookie-authenticated mutating requests (`POST`, `PUT`, `PATCH`, `DELETE`) require an `X-CSRF-Token` header verified against `csrf_token_hash` using `crypto/subtle.ConstantTimeCompare`.
- **Password Rotation**: Changing a password revokes all other active sessions for the user.

## Authorization & Account Isolation

- Every protected `/api/v1/*` endpoint enforces authentication via `AuthMiddleware` and ownership/share authorization via `ChronosService.RequireUniverseAccess` and `RequireTimelineAccess` on the backend.
- Universes are private to their owner by default.
- Read-only shares (`universe_shares`) grant read access only (`permission = 'read'`); any mutation attempt returns `403 Forbidden`.
- Capability share links store only `SHA-256(token)` in `universe_shares.share_token_hash` and can be revoked at any time.

## Injection, Validation & Execution Safety

- **Parameterized SQL**: All database queries use `pgx` positional parameters (`$1`, `$2`, ...); zero string-interpolated SQL.
- **No Arbitrary Code Execution**: Rules and conditional events use a strictly whitelisted declarative AST (`Condition` struct with bounded depth `8`, bounded nodes `64`, whitelisted fields/operators/effects). No JavaScript, SQL, Go, or shell execution exists.
- **Input & Resource Limits**:
  - HTTP request bodies capped via `http.MaxBytesReader` (`MAX_REQUEST_BODY_BYTES`, default 5 MiB) and Nginx `client_max_body_size 6m`.
  - Simulation jobs capped at `MAX_JOB_TICKS` (default `1000`).
  - Integer simulation values clamped safely to `[0, 10^15]` with 128-bit intermediate multiplication to eliminate overflow/wraparound.
- **HTTP Security Headers & CORS**: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy`, `Content-Security-Policy`, and explicit origin allowlist (`ALLOWED_ORIGINS`).
- **Safe Exports**: Universe JSON exports strictly exclude user credentials, password hashes, session tokens, and share tokens.

## Container Hardening

- Non-root runtime users for both backend (`10001:10001`) and frontend (`101:101`).
- `no-new-privileges:true` on application containers and read-only root filesystem on backend.
- PostgreSQL is isolated on the internal Compose bridge network and never bound to host ports.
- Entry point port is bound strictly to `127.0.0.1`.
