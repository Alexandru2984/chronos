# Limitations

- Job recovery after restart: interrupted jobs are not automatically resumed; their status remains running/failed. Manual retry required.
- Timeline graph uses basic layout; advanced auto-layout not implemented.
- Conditional rules evaluation is basic; complex nested modifiers may not be fully exercised.
- No email verification or password reset.
- Frontend bundle is large due to React Flow/Recharts.
