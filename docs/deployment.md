# Deployment

```bash
cp .env.example .env
docker compose -p PROJECT_NAME up -d --build
```

- Published port is bound to 127.0.0.1 via CHRONOS_PORT.
- PostgreSQL is not published to host.
- Migrations run automatically on backend startup.
- Health checks: /healthz, /readyz.
