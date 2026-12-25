# Security

- Passwords hashed with bcrypt.
- Session tokens stored as SHA-256 hashes in DB; cookie is HttpOnly.
- Parameterized SQL via pgx.
- Authorization enforced on every protected endpoint.
- Input validation on request bodies and simulation values.
- Security headers set by middleware.
- CORS configured (default * in dev; restrict in production via CORS_ORIGIN).
- Request/job execution limits enforced.
