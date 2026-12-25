-- Chronos initial schema.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE universes (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    seed           BIGINT NOT NULL DEFAULT 1,
    schema_version INTEGER NOT NULL DEFAULT 1,
    archived_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_universes_owner ON universes(owner_id);

CREATE TABLE factions (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id               UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    name                      TEXT NOT NULL,
    description               TEXT NOT NULL DEFAULT '',
    population                BIGINT NOT NULL CHECK (population >= 0),
    food                      BIGINT NOT NULL CHECK (food >= 0),
    energy                    BIGINT NOT NULL CHECK (energy >= 0),
    materials                 BIGINT NOT NULL CHECK (materials >= 0),
    technology                BIGINT NOT NULL CHECK (technology BETWEEN 0 AND 1000),
    stability                 BIGINT NOT NULL CHECK (stability BETWEEN 0 AND 1000),
    production_modifier_bps   BIGINT NOT NULL DEFAULT 10000 CHECK (production_modifier_bps BETWEEN 0 AND 1000000),
    consumption_modifier_bps  BIGINT NOT NULL DEFAULT 10000 CHECK (consumption_modifier_bps BETWEEN 0 AND 1000000),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_factions_universe ON factions(universe_id);

CREATE TABLE relationships (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id      UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    source_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    target_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    score            BIGINT NOT NULL CHECK (score BETWEEN -100 AND 100),
    UNIQUE (universe_id, source_faction_id, target_faction_id),
    CHECK (source_faction_id <> target_faction_id)
);
CREATE INDEX idx_relationships_universe ON relationships(universe_id);

CREATE TABLE timelines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id     UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_id       UUID REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick       BIGINT NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    current_tick    BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
    rules           JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_timelines_universe ON timelines(universe_id);
CREATE INDEX idx_timelines_parent ON timelines(parent_id);

CREATE TABLE events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    kind        TEXT NOT NULL CHECK (kind IN ('scheduled','conditional')),
    priority    BIGINT NOT NULL DEFAULT 0,
    enabled     BOOLEAN NOT NULL DEFAULT true,
    definition  JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_events_timeline ON events(timeline_id);

CREATE TABLE event_executions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id    UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick        BIGINT NOT NULL,
    executed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, timeline_id)
);
CREATE INDEX idx_executions_timeline ON event_executions(timeline_id);

CREATE TABLE snapshots (
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick        BIGINT NOT NULL CHECK (tick >= 0),
    state       JSONB NOT NULL,
    state_hash  TEXT NOT NULL,
    PRIMARY KEY (timeline_id, tick)
);

CREATE TABLE jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id     UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','completed','cancelled','failed')),
    cancel_requested BOOLEAN NOT NULL DEFAULT false,
    from_tick       BIGINT NOT NULL,
    requested_ticks BIGINT NOT NULL,
    completed_ticks BIGINT NOT NULL DEFAULT 0,
    error           TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_jobs_timeline ON jobs(timeline_id);
CREATE INDEX idx_jobs_status ON jobs(status);

CREATE TABLE shares (
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission  TEXT NOT NULL DEFAULT 'read' CHECK (permission = 'read'),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);
