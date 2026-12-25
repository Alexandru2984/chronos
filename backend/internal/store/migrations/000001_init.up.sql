-- 000001_init.up.sql
-- Chronos Authoritative PostgreSQL 17 Schema

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    theme TEXT NOT NULL DEFAULT 'dark' CHECK (theme IN ('dark', 'light')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS universes (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL DEFAULT 1,
    schema_version INTEGER NOT NULL DEFAULT 1,
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    is_shared_public BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_universes_owner_id ON universes(owner_id);

CREATE TABLE IF NOT EXISTS universe_shares (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    shared_with_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission TEXT NOT NULL DEFAULT 'readonly' CHECK (permission IN ('readonly')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (universe_id, shared_with_user_id)
);
CREATE INDEX IF NOT EXISTS idx_universe_shares_user ON universe_shares(shared_with_user_id);

CREATE TABLE IF NOT EXISTS factions (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    faction_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    population BIGINT NOT NULL CHECK (population >= 0),
    food BIGINT NOT NULL CHECK (food >= 0),
    energy BIGINT NOT NULL CHECK (energy >= 0),
    materials BIGINT NOT NULL CHECK (materials >= 0),
    technology BIGINT NOT NULL CHECK (technology BETWEEN 0 AND 1000),
    stability BIGINT NOT NULL CHECK (stability BETWEEN 0 AND 1000),
    prod_food_bps BIGINT NOT NULL DEFAULT 0,
    prod_energy_bps BIGINT NOT NULL DEFAULT 0,
    prod_materials_bps BIGINT NOT NULL DEFAULT 0,
    cons_food_bps BIGINT NOT NULL DEFAULT 0,
    cons_energy_bps BIGINT NOT NULL DEFAULT 0,
    cons_materials_bps BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (universe_id, faction_key)
);
CREATE INDEX IF NOT EXISTS idx_factions_universe_id ON factions(universe_id);

CREATE TABLE IF NOT EXISTS relationships (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    source_faction_key TEXT NOT NULL,
    target_faction_key TEXT NOT NULL,
    score BIGINT NOT NULL CHECK (score BETWEEN -100 AND 100),
    status TEXT NOT NULL CHECK (status IN ('cooperative', 'neutral', 'hostile')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (source_faction_key <> target_faction_key),
    UNIQUE (universe_id, source_faction_key, target_faction_key)
);
CREATE INDEX IF NOT EXISTS idx_relationships_universe_id ON relationships(universe_id);

CREATE TABLE IF NOT EXISTS timelines (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id UUID NULL REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick BIGINT NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    current_tick BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (current_tick >= fork_tick)
);
CREATE INDEX IF NOT EXISTS idx_timelines_universe_id ON timelines(universe_id);
CREATE INDEX IF NOT EXISTS idx_timelines_parent_id ON timelines(parent_timeline_id);

CREATE TABLE IF NOT EXISTS simulation_rules (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    timeline_id UUID NULL REFERENCES timelines(id) ON DELETE CASCADE,
    base_rules_json JSONB NOT NULL,
    conditional_rules_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_simulation_rules_universe_default
    ON simulation_rules(universe_id) WHERE timeline_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_simulation_rules_timeline
    ON simulation_rules(timeline_id) WHERE timeline_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS scheduled_events (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    target_tick BIGINT NOT NULL CHECK (target_tick >= 1),
    effects_json JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    executed_tick BIGINT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, event_key)
);
CREATE INDEX IF NOT EXISTS idx_scheduled_events_timeline_tick ON scheduled_events(timeline_id, target_tick);

CREATE TABLE IF NOT EXISTS conditional_events (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    min_tick BIGINT NOT NULL DEFAULT 0 CHECK (min_tick >= 0),
    one_time BOOLEAN NOT NULL DEFAULT TRUE,
    condition_json JSONB NOT NULL,
    effects_json JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    executed_tick BIGINT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, event_key)
);
CREATE INDEX IF NOT EXISTS idx_conditional_events_timeline ON conditional_events(timeline_id);

CREATE TABLE IF NOT EXISTS event_executions (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_key TEXT NOT NULL,
    event_name TEXT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('scheduled', 'conditional')),
    executed_tick BIGINT NOT NULL CHECK (executed_tick >= 1),
    effects_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, event_key, executed_tick)
);
CREATE INDEX IF NOT EXISTS idx_event_executions_timeline_tick ON event_executions(timeline_id, executed_tick);

CREATE TABLE IF NOT EXISTS snapshots (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    state_json JSONB NOT NULL,
    state_hash TEXT NOT NULL CHECK (char_length(state_hash) = 64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, tick)
);
CREATE INDEX IF NOT EXISTS idx_snapshots_timeline_tick ON snapshots(timeline_id, tick);

CREATE TABLE IF NOT EXISTS simulation_jobs (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_tick BIGINT NOT NULL CHECK (start_tick >= 0),
    target_tick BIGINT NOT NULL CHECK (target_tick >= start_tick),
    current_tick BIGINT NOT NULL CHECK (current_tick >= start_tick),
    requested_ticks BIGINT NOT NULL CHECK (requested_ticks >= 1),
    completed_ticks BIGINT NOT NULL DEFAULT 0 CHECK (completed_ticks >= 0),
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'cancelled', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NULL,
    finished_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_simulation_jobs_timeline ON simulation_jobs(timeline_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_simulation_jobs_active_timeline
    ON simulation_jobs(timeline_id) WHERE status IN ('queued', 'running');
