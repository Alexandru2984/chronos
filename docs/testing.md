# Testing

Backend:
```bash
cd backend && go test ./...
```

Frontend:
```bash
cd frontend && npm run test && npx tsc --noEmit
```

Playwright (requires running app):
```bash
cd frontend && npx playwright test
```
