-- Chronos Initial Schema (PostgreSQL 17+)

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    csrf_token_hash TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS universes (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL,
    schema_version INTEGER NOT NULL DEFAULT 1,
    initial_config JSONB NOT NULL,
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_universes_owner ON universes(owner_id, is_archived, updated_at DESC);

CREATE TABLE IF NOT EXISTS universe_shares (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    shared_with_user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    share_token_hash TEXT UNIQUE,
    label TEXT NOT NULL DEFAULT '',
    permission TEXT NOT NULL DEFAULT 'read' CHECK (permission IN ('read')),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_universe_shares_user_active
    ON universe_shares(universe_id, shared_with_user_id)
    WHERE shared_with_user_id IS NOT NULL AND revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_universe_shares_universe
    ON universe_shares(universe_id)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS factions (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    population BIGINT NOT NULL CHECK (population >= 0),
    food BIGINT NOT NULL CHECK (food >= 0),
    energy BIGINT NOT NULL CHECK (energy >= 0),
    materials BIGINT NOT NULL CHECK (materials >= 0),
    technology BIGINT NOT NULL CHECK (technology >= 0 AND technology <= 1000),
    stability BIGINT NOT NULL CHECK (stability >= 0 AND stability <= 1000),
    production_modifiers JSONB NOT NULL DEFAULT '{"food_bps":0,"energy_bps":0,"materials_bps":0}'::jsonb,
    consumption_modifiers JSONB NOT NULL DEFAULT '{"food_bps":0,"energy_bps":0}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (universe_id, key)
);

CREATE INDEX IF NOT EXISTS idx_factions_universe ON factions(universe_id, key);

CREATE TABLE IF NOT EXISTS relationships (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    source_faction_key TEXT NOT NULL,
    target_faction_key TEXT NOT NULL,
    score BIGINT NOT NULL CHECK (score >= -100 AND score <= 100),
    status TEXT NOT NULL CHECK (status IN ('allied', 'cooperative', 'neutral', 'tense', 'hostile')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (source_faction_key <> target_faction_key),
    UNIQUE (universe_id, source_faction_key, target_faction_key),
    FOREIGN KEY (universe_id, source_faction_key) REFERENCES factions(universe_id, key) ON DELETE CASCADE,
    FOREIGN KEY (universe_id, target_faction_key) REFERENCES factions(universe_id, key) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_relationships_universe ON relationships(universe_id, source_faction_key, target_faction_key);

CREATE TABLE IF NOT EXISTS timelines (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id UUID REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick BIGINT NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    current_tick BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= fork_tick),
    config JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    is_root BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (parent_timeline_id IS NULL OR parent_timeline_id <> id),
    CHECK ((is_root = TRUE AND parent_timeline_id IS NULL AND fork_tick = 0) OR (is_root = FALSE))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_timelines_one_root_per_universe
    ON timelines(universe_id)
    WHERE is_root = TRUE;

CREATE INDEX IF NOT EXISTS idx_timelines_universe ON timelines(universe_id, created_at);
CREATE INDEX IF NOT EXISTS idx_timelines_parent ON timelines(parent_timeline_id);

CREATE TABLE IF NOT EXISTS simulation_rules (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    timeline_id UUID REFERENCES timelines(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 100,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    condition JSONB NOT NULL,
    effect JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sim_rules_universe_key
    ON simulation_rules(universe_id, key)
    WHERE timeline_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_sim_rules_timeline_key
    ON simulation_rules(timeline_id, key)
    WHERE timeline_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_sim_rules_timeline_priority
    ON simulation_rules(timeline_id, priority, key)
    WHERE timeline_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS timeline_events (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    event_type TEXT NOT NULL CHECK (event_type IN ('scheduled', 'conditional')),
    scheduled_tick BIGINT CHECK (scheduled_tick IS NULL OR scheduled_tick >= 1),
    condition JSONB,
    one_time BOOLEAN NOT NULL DEFAULT TRUE,
    priority INTEGER NOT NULL DEFAULT 100,
    effects JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'disabled')),
    executed_tick BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, key),
    CHECK (
        (event_type = 'scheduled' AND scheduled_tick IS NOT NULL) OR
        (event_type = 'conditional' AND condition IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_timeline_events_lookup
    ON timeline_events(timeline_id, event_type, scheduled_tick, priority, key);

CREATE TABLE IF NOT EXISTS event_executions (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_id UUID NOT NULL REFERENCES timeline_events(id) ON DELETE CASCADE,
    event_key TEXT NOT NULL,
    event_name TEXT NOT NULL,
    event_type TEXT NOT NULL,
    tick BIGINT NOT NULL CHECK (tick >= 1),
    effects_applied JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, event_key, tick)
);

CREATE INDEX IF NOT EXISTS idx_event_executions_timeline_tick
    ON event_executions(timeline_id, tick, event_key);

CREATE TABLE IF NOT EXISTS snapshots (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    state_json JSONB NOT NULL,
    state_hash TEXT NOT NULL,
    summary JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (timeline_id, tick)
);

CREATE INDEX IF NOT EXISTS idx_snapshots_timeline_tick ON snapshots(timeline_id, tick ASC);

CREATE TABLE IF NOT EXISTS simulation_jobs (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_tick BIGINT NOT NULL CHECK (start_tick >= 0),
    target_tick BIGINT NOT NULL CHECK (target_tick > start_tick),
    current_tick BIGINT NOT NULL CHECK (current_tick >= start_tick),
    ticks_requested BIGINT NOT NULL CHECK (ticks_requested > 0),
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'cancelled', 'failed')),
    error_message TEXT NOT NULL DEFAULT '',
    cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_simulation_jobs_one_active_per_timeline
    ON simulation_jobs(timeline_id)
    WHERE status IN ('queued', 'running');

CREATE INDEX IF NOT EXISTS idx_simulation_jobs_timeline ON simulation_jobs(timeline_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_simulation_jobs_user ON simulation_jobs(user_id, created_at DESC);
