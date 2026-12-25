# API

Base prefix: `/api/v1`. See `docs/openapi.yaml` for full schema.

Key endpoints:
- Auth: register, login, logout, me
- Universes: CRUD, duplicate, archive, restore, export, import
- Timelines: get, patch, delete, fork, simulate, snapshots, events
- Jobs: get, cancel, stream (SSE)
- Compare: POST /compare
