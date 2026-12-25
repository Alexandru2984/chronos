-- 001_init.sql: Initial Chronos schema

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    csrf_token TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

CREATE TABLE universes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL DEFAULT 1,
    schema_version INT NOT NULL DEFAULT 1,
    initial_config JSONB NOT NULL,
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_universes_owner_id ON universes (owner_id);

CREATE TABLE universe_shares (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    shared_with_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('read')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (universe_id, shared_with_user_id)
);

CREATE INDEX idx_universe_shares_user_id ON universe_shares (shared_with_user_id);

CREATE TABLE timelines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id UUID REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick BIGINT NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_root BOOLEAN NOT NULL DEFAULT FALSE,
    current_tick BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    simulation_config JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_timelines_universe_id ON timelines (universe_id);
CREATE INDEX idx_timelines_parent_id ON timelines (parent_timeline_id);
CREATE UNIQUE INDEX idx_timelines_single_root ON timelines (universe_id) WHERE is_root = TRUE;

CREATE TABLE factions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    stable_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    population BIGINT NOT NULL CHECK (population >= 0),
    food BIGINT NOT NULL CHECK (food >= 0),
    energy BIGINT NOT NULL CHECK (energy >= 0),
    materials BIGINT NOT NULL CHECK (materials >= 0),
    technology BIGINT NOT NULL CHECK (technology >= 0 AND technology <= 1000),
    stability BIGINT NOT NULL CHECK (stability >= 0 AND stability <= 1000),
    production_modifiers JSONB NOT NULL DEFAULT '{"food_bp":10000,"energy_bp":10000,"materials_bp":10000}'::jsonb,
    consumption_modifiers JSONB NOT NULL DEFAULT '{"food_bp":10000,"energy_bp":10000}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, stable_key)
);

CREATE INDEX idx_factions_timeline_id ON factions (timeline_id);

CREATE TABLE relationships (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    source_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    target_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    score BIGINT NOT NULL DEFAULT 0 CHECK (score >= -100 AND score <= 100),
    status TEXT NOT NULL DEFAULT 'neutral' CHECK (status IN ('allied', 'cooperative', 'neutral', 'tense', 'hostile')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (source_faction_id <> target_faction_id),
    UNIQUE (timeline_id, source_faction_id, target_faction_id)
);

CREATE INDEX idx_relationships_timeline_id ON relationships (timeline_id);

CREATE TABLE simulation_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    stable_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    priority INT NOT NULL DEFAULT 100,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    condition JSONB,
    effects JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, stable_key)
);

CREATE INDEX idx_simulation_rules_timeline_id ON simulation_rules (timeline_id);

CREATE TABLE scheduled_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    stable_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    trigger_tick BIGINT NOT NULL CHECK (trigger_tick >= 0),
    effects JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    execution_tick BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, stable_key)
);

CREATE INDEX idx_scheduled_events_timeline_tick ON scheduled_events (timeline_id, trigger_tick);

CREATE TABLE conditional_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    stable_key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    condition JSONB NOT NULL,
    effects JSONB NOT NULL,
    one_time BOOLEAN NOT NULL DEFAULT TRUE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    execution_tick BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, stable_key)
);

CREATE INDEX idx_conditional_events_timeline ON conditional_events (timeline_id);

CREATE TABLE event_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_kind TEXT NOT NULL CHECK (event_kind IN ('scheduled', 'conditional')),
    event_id UUID NOT NULL,
    event_stable_key TEXT NOT NULL,
    event_name TEXT NOT NULL,
    execution_tick BIGINT NOT NULL CHECK (execution_tick >= 0),
    applied_effects JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, event_kind, event_stable_key, execution_tick)
);

CREATE INDEX idx_event_executions_timeline_tick ON event_executions (timeline_id, execution_tick);

CREATE TABLE snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    state_hash TEXT NOT NULL,
    rng_state BIGINT NOT NULL,
    state_data JSONB NOT NULL,
    summary JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, tick)
);

CREATE INDEX idx_snapshots_timeline_tick ON snapshots (timeline_id, tick);

CREATE TABLE simulation_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    requested_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_tick BIGINT NOT NULL CHECK (start_tick >= 0),
    target_ticks BIGINT NOT NULL CHECK (target_ticks > 0),
    completed_ticks BIGINT NOT NULL DEFAULT 0 CHECK (completed_ticks >= 0),
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'cancelled', 'failed')),
    error_message TEXT,
    cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_sim_jobs_active_timeline ON simulation_jobs (timeline_id) WHERE status IN ('queued', 'running');
CREATE INDEX idx_sim_jobs_timeline ON simulation_jobs (timeline_id);
