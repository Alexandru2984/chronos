# Known Limitations & Engineering Trade-offs

1. **Full Snapshot Persistence Per Tick**:
   - Chronos persists a complete canonical JSONB snapshot for every committed tick (`snapshots` table) and copies `0..fork_tick` snapshots into branched child timelines so every timeline is self-contained, queryable in $O(1)$ at any historical tick, and immune to cross-timeline mutation.
   - For universes with dozens of factions over thousands of ticks and many deep branches, storage grows linearly with `(total committed ticks across timelines * faction count)`. Delta compression or copy-on-write segmented snapshot pages could reduce disk usage for multi-million-tick simulations.

2. **Single-Node Worker Pool & In-Process SSE Pub/Sub**:
   - In accordance with the architecture constraint prohibiting Redis, Kafka, or external message brokers, the bounded simulation worker pool and SSE progress broadcaster run inside the Go backend instance, coordinated through PostgreSQL row locks and partial unique indexes.
   - Horizontal multi-replica backend scaling would require `LISTEN/NOTIFY` in PostgreSQL so SSE subscribers connected to replica B receive live progress frames from jobs executing on replica A.

3. **Timeline Rule History Granularity**:
   - Simulation rules (`simulation_rules`) are stored per timeline. If a user advances a timeline to Tick #50 under RuleSet A, mutates that same timeline's rules in-place to RuleSet B (rather than branching a child timeline at Tick #50), and advances to Tick #100, deterministic replay from Tick #0 verifies against the timeline's current RuleSet B. Branching a new timeline when changing laws preserves exact per-era rule immutability and full replayability across every branch.

4. **Maximum Per-Job Tick Limit**:
   - Individual simulation jobs default to a configurable maximum of `1,000` ticks (`MAX_JOB_TICKS=1000`) and `100` factions per universe to ensure predictable memory and CPU behavior within the `1 CPU / 512 MiB RAM` backend container budget. Longer histories can be simulated by running consecutive jobs.
