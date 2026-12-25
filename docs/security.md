# Security

## Accounts and sessions

- Passwords (10-128 characters) are hashed with Argon2id (19 MiB, t=2, p=1,
  random salt); at most 4 hashes run at once.
- Login takes comparable work for unknown addresses and returns one message.
- Sessions are 256-bit random tokens. Only their SHA-256 is stored. They expire
  after a fixed lifetime, are revoked on logout, and other sessions are revoked
  on password change.
- Cookie: `HttpOnly`, `SameSite=Strict`, `Secure` over HTTPS.

## Request protection

- CSRF: state-changing requests need `X-CSRF-Token`, derived from the session
  token. A request with a foreign `Origin` is rejected, including on login.
- CORS is off unless origins are listed in `CHRONOS_ALLOWED_ORIGINS`; wildcards
  are refused.
- Sign-in and registration are rate limited per address and per email.
- Body, header, field, definition, job, stream and history limits bound resource
  use. Requests time out after 60 s and database statements after 30 s.
- Headers: a strict Content-Security-Policy (no inline scripts; inline styles are
  allowed for the graph and chart libraries), `X-Content-Type-Options`,
  `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and `no-store` on API
  responses.

## Authorization

Every protected operation checks access on the server, resolving timelines,
jobs and events to their universe. Owners can read and write; users a universe
is shared with can only read. Everyone else receives `404`, so ids do not reveal
existence.

## Data and code

- All SQL is parameterized.
- Rules and events are declarative data with an allow-list of fields, operators
  and parameters. There is no expression evaluator, template engine, shell or
  plugin loading.
- Imports are strictly decoded, validated, checked for cycles and re-simulated
  before anything is written, in one transaction.
- Exports contain no ids, accounts, shares or credentials.
- Internal errors are logged and returned as a generic message.
- No secret is committed. The database password is generated on first start.

## Deployment posture

Only nginx is published, on `127.0.0.1`. PostgreSQL is on an internal network.
Containers drop all capabilities, forbid privilege escalation and, except for
PostgreSQL, run with a read-only root filesystem.

## Known gaps

- Registration reports that an email is already taken, and sharing reports that
  an email is not registered, so account existence can be probed. Both are rate
  limited, which slows this down but does not prevent it.
- There is no email verification, password reset, multi-factor authentication or
  account deletion.
- Rate limits are in memory, reset on restart and apply to a single instance.
  nginx trusts `X-Forwarded-For` from private addresses, so a local client that
  connects directly can forge its address and evade the per-address limit (the
  per-email limit still applies).
- Traffic between backend and PostgreSQL is unencrypted on the internal network.
- Image tags and CI actions are pinned to versions, not digests.
