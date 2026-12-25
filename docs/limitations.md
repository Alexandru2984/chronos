# Limitations

- **Frontend scope**: The UI covers core workflows (auth, universe create/list/edit, timeline simulate/fork/events/snapshots graph, comparison). Some advanced editors (full faction/relationship/rule visual editors, drag-drop timeline management, rich import UI) are API-capable but presented in a simplified form.
- **Rule engine UI**: Rules are supported in the simulation engine/config model; a dedicated visual rule builder UI is not fully implemented.
- **Sharing UI**: Read-only sharing is supported by schema/API primitives but there is no full management screen.
- **Playwright E2E**: Not executed in this environment due to browser/runtime setup constraints; Vitest smoke test and backend tests are provided.
- **Job worker scaling**: Jobs run in-process goroutines with per-timeline locking. This is safe for a single backend instance but not distributed across multiple replicas.
- **Import/export fidelity**: Export includes universe/factions/timelines/snapshots/events. Import creates a new universe with factions and root timeline (does not fully reconstruct every timeline snapshot/event graph).
- **Real-time updates**: SSE endpoint exists; the UI uses polling for job status.
- **Simulation rules customization**: Default rules and per-tick engine are deterministic and tested; advanced per-faction modifiers are stored but not fully applied in the tick formula beyond base rules.
- **No public TLS termination**: Compose exposes HTTP on localhost only; production should place TLS/reverse proxy in front.
