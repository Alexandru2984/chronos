# Security Architecture & Considerations

## Authentication & Credential Protection

- **Password Hashing**: Plaintext passwords are validated (`8..72` bytes) and hashed exclusively with `bcrypt` (`golang.org/x/crypto/bcrypt`, cost 10) prior to persistence. User serialization tags (`json:"-"`) prevent password hashes from ever appearing in JSON responses.
- **Hashed Session Storage**: Session tokens are generated from 32 bytes of `crypto/rand` entropy (`base64url` encoded). Only the lowercase hex `SHA-256` digest (`token_hash`) is stored in PostgreSQL (`sessions.token_hash`). Compromising database read access never exposes usable session cookies.
- **Session Revocation**: Logging out immediately sets `revoked_at = NOW()` on the session row and clears browser cookies. Changing an account password atomically updates the `bcrypt` hash and revokes all other active sessions belonging to that user.

## CSRF, Cookies & CORS

- **Cookie Flags**: `chronos_session` is set with `HttpOnly`, `SameSite=Lax`, and `Path=/` (plus `Secure` when `COOKIE_SECURE=true` behind HTTPS).
- **Session-Bound CSRF Protection**: Every cookie-authenticated mutating HTTP request (`POST`, `PATCH`, `PUT`, `DELETE`) outside `/auth/login` and `/auth/register` must supply `X-CSRF-Token` matching `HMAC-SHA256(CSRF_SECRET, sessionTokenHash)` verified in constant time via `hmac.Equal`.
- **Restricted CORS**: Cross-origin requests with `Origin` headers are denied by default and only permitted for origins explicitly whitelisted in `CORS_ALLOWED_ORIGINS`. Wildcard `*` origins are never combined with credentials.

## Authorization & Account Isolation

- Every protected endpoint resolves the authenticated user in `authMiddleware` and enforces ownership or explicit sharing inside transactional store methods (`checkUniverseAccessTx`, `loadTimelineWithAccessTx`).
- Universes are **private by default**: unauthorized authenticated users receive `403 Forbidden`.
- **Read-Only Sharing**: Users granted `readonly` permission via `universe_shares` (or `is_shared_public`) may inspect universes, timelines, snapshots, comparisons, and exports, but are strictly blocked (`403 Forbidden`) from modifying metadata, factions, rules, events, branching timelines, running or cancelling simulation jobs, or deleting resources.

## Injection & Code Execution Prevention

- **Parameterized SQL**: All PostgreSQL queries in `internal/store/postgres` use strict positional `$1..$N` parameters via `pgx/v5` and validate UUID parameters before querying.
- **Declarative Rule & Event Engines**: Rules and conditional triggers use a strictly whitelisted JSON AST (`ConditionNode`, `RuleModifierAction`, `EventEffect`). Arbitrary JavaScript, SQL, shell commands, or Go code evaluation does not exist anywhere in the codebase.
- **Export Hygiene & Import Validation**: Exported JSON documents contain zero credentials, emails, or session identifiers. Imported JSON documents undergo strict schema, numeric bound, acyclic 3-color DFS lineage, and canonical SHA-256 snapshot hash verification inside a single database transaction.

## Abuse & Resource Controls

- **Request Body Limits**: Enforced at both Nginx (`client_max_body_size 12m`) and Go (`http.MaxBytesReader`: `1 MiB` default, `10 MiB` for `/api/v1/universes/import`), returning `413 Payload Too Large` on violation.
- **Simulation Execution Caps**: Jobs are bounded to `1..MAX_JOB_TICKS` (default `1000` ticks), executed by a fixed worker pool (`SIMULATION_WORKERS`, default `4`), and restricted to one active job per timeline via PostgreSQL partial unique index.
- **HTTP Security Headers**: All responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy`, and `Content-Security-Policy`.
