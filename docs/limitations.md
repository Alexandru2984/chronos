# Known Limitations & Engineering Trade-offs

1. **Snapshot Storage Granularity**:
   - Every committed tick stores a full canonical JSON snapshot in PostgreSQL (`snapshots.state_json`) alongside pre-aggregated `summary` metrics. This guarantees instant O(1) historical tick inspection and branching from any tick, at the cost of linear storage growth for very long timelines with many factions.
   - Future enhancement: periodic full keyframes plus deterministic delta replay between keyframes for multi-million-tick universes.

2. **Branching Snapshot Copy Strategy**:
   - Forking a timeline copies parent snapshots for `0..fork_tick` so each timeline is completely self-contained and isolated even if ancestor metadata changes. For very deep histories (tens of thousands of ticks), copy time scales linearly with `fork_tick`.

3. **In-Process SSE Broker**:
   - Real-time job progress streaming (`GET /api/v1/jobs/:id/stream`) uses an in-process Go pub/sub broker (`internal/jobs/runner.go`), consistent with the single-backend constraint (no Redis/Kafka). Running multiple horizontally scaled backend replicas would require either sticky sessions or PostgreSQL `LISTEN/NOTIFY` fanout.

4. **Rule & Event Editor Scope**:
   - Editing initial factions and relationships on a universe automatically refreshes the tick-0 snapshot only when the root timeline has not yet advanced past tick `0`. Once a timeline has evolved, historical states remain immutable to preserve deterministic replay integrity; post-tick-0 interventions are modeled via scheduled/conditional events or branched timelines.

5. **Playwright E2E Execution Environment**:
   - Playwright browser tests (`frontend/e2e/chronos.spec.ts`) require a running Chronos stack and installed Chromium binaries; they are not run against mocked backends.
