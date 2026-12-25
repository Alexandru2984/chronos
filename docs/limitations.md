# Limitations

## Verification status

- The Docker images have not been built and the Compose stack has not been
  started by the author: no isolated Docker runtime was available. The Compose
  file was validated with `docker compose config`, the image build steps were
  reproduced outside Docker, and `nginx.conf` was exercised with a local nginx
  (with a changed upstream and paths). The distroless image, volume ownership,
  health checks and resource limits are untested.
- The CI workflow has not been executed.
- Database tests ran against PostgreSQL 17.10 binaries, not the container image.
- Browser tests cover Chromium only. No accessibility audit tool was run.
- No load or performance testing was done. Resource limits are the specified
  values, not measured needs.

## Scale

- One backend instance. Job recovery at startup and rate limiting are not safe
  or shared across instances.
- Every branch copies the history up to its fork tick, and every tick stores a
  full state, so storage grows with ticks × factions × branches.
- Each tick is one transaction, which favors safety over speed.
- Export, import and duplicate handle at most 20000 ticks of history per
  universe (summed over timelines). A larger universe cannot be exported or
  duplicated.
- Replay and import run within the request (60 s timeout).
- Lists of universes and timelines are not paginated (they are bounded by
  quotas; the universe list stops at 500).
- History is sampled for charts. A comparison lists only the latest 200 events
  per timeline, and the event tab the latest 100.

## Behavior

- Parameters, rules and seed of a timeline are fixed once it advances past its
  fork tick. Branch to change them.
- Factions and relationships of an existing timeline cannot be edited; events
  change their values. Editing the universe affects only untouched root
  timelines and new ones.
- Events cannot be edited, only cancelled (before running) and added again.
- A universe's own events and rules are copied into a timeline when it is
  created.
- Comparisons take 2 to 6 timelines of one universe. Charts show at most 8
  factions.
- Sharing is read-only; there is no co-editing and no public link.
- No email verification, password reset or account deletion.
- The interface is in English only and does not save wizard drafts.
