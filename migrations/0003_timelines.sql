-- Chronos migration 0003: timelines, snapshots and events.

CREATE TABLE timelines (
    id           UUID PRIMARY KEY,
    universe_id  UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_id    UUID REFERENCES timelines(id) ON DELETE CASCADE,
    fork_tick    BIGINT NOT NULL DEFAULT 0,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    seed         BIGINT NOT NULL,
    config       JSONB NOT NULL,
    current_tick BIGINT NOT NULL DEFAULT 0,
    state_hash   TEXT,
    status       TEXT NOT NULL DEFAULT 'active',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT timelines_status_check CHECK (status IN ('active', 'archived')),
    CONSTRAINT timelines_root_check CHECK (parent_id IS NOT NULL OR fork_tick = 0)
);

CREATE INDEX timelines_universe_idx ON timelines(universe_id);
CREATE INDEX timelines_parent_idx ON timelines(parent_id);

CREATE TABLE snapshots (
    id          UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick        BIGINT NOT NULL,
    state       JSONB NOT NULL,
    state_hash  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT snapshots_tick_check CHECK (tick >= 0),
    CONSTRAINT snapshots_timeline_tick_unique UNIQUE (timeline_id, tick)
);

CREATE INDEX snapshots_timeline_tick_idx ON snapshots(timeline_id, tick DESC);

CREATE TABLE events (
    id             UUID PRIMARY KEY,
    timeline_id    UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_id       TEXT NOT NULL,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    trigger        JSONB NOT NULL,
    effects        JSONB NOT NULL,
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    status         TEXT NOT NULL DEFAULT 'pending',
    execution_tick BIGINT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT events_status_check CHECK (status IN ('pending', 'executed', 'skipped_before_fork', 'expired')),
    CONSTRAINT events_timeline_event_unique UNIQUE (timeline_id, event_id)
);

CREATE INDEX events_timeline_idx ON events(timeline_id);

CREATE TABLE event_executions (
    id          UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_id    TEXT NOT NULL,
    tick        BIGINT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT event_executions_tick_check CHECK (tick >= 1),
    CONSTRAINT event_executions_unique UNIQUE (timeline_id, event_id, tick)
);

CREATE INDEX event_executions_timeline_tick_idx ON event_executions(timeline_id, tick);
