CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX sessions_user_id_idx ON sessions(user_id);
CREATE INDEX sessions_expires_at_idx ON sessions(expires_at);

CREATE TABLE universes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL,
    schema_version INT NOT NULL DEFAULT 1,
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX universes_owner_id_idx ON universes(owner_id);

CREATE TABLE universe_shares (
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('read')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);

CREATE TABLE factions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    population BIGINT NOT NULL CHECK (population >= 0),
    food BIGINT NOT NULL CHECK (food >= 0),
    energy BIGINT NOT NULL CHECK (energy >= 0),
    materials BIGINT NOT NULL CHECK (materials >= 0),
    technology INT NOT NULL CHECK (technology >= 0 AND technology <= 1000),
    stability INT NOT NULL CHECK (stability >= 0 AND stability <= 1000),
    production_modifiers JSONB NOT NULL DEFAULT '{}'::jsonb,
    consumption_modifiers JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (universe_id, key)
);
CREATE INDEX factions_universe_id_idx ON factions(universe_id);

CREATE TABLE relationships (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    source_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    target_faction_id UUID NOT NULL REFERENCES factions(id) ON DELETE CASCADE,
    score INT NOT NULL CHECK (score >= -100 AND score <= 100),
    status TEXT NOT NULL CHECK (status IN ('cooperation', 'hostility', 'neutral')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (universe_id, source_faction_id, target_faction_id),
    CHECK (source_faction_id <> target_faction_id)
);
CREATE INDEX relationships_universe_id_idx ON relationships(universe_id);

CREATE TABLE timelines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id UUID REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick BIGINT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    current_tick BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((parent_timeline_id IS NULL AND fork_tick IS NULL) OR (parent_timeline_id IS NOT NULL AND fork_tick IS NOT NULL))
);
CREATE INDEX timelines_universe_id_idx ON timelines(universe_id);
CREATE INDEX timelines_parent_id_idx ON timelines(parent_timeline_id);

CREATE TABLE rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    priority INT NOT NULL DEFAULT 100,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    condition JSONB NOT NULL DEFAULT '{}'::jsonb,
    effect JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, key)
);
CREATE INDEX rules_timeline_id_idx ON rules(timeline_id);

CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL CHECK (kind IN ('scheduled', 'conditional')),
    trigger JSONB NOT NULL,
    effect JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'cancelled')),
    scheduled_tick BIGINT,
    executed_tick BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, key)
);
CREATE INDEX events_timeline_id_idx ON events(timeline_id);
CREATE INDEX events_status_idx ON events(status);

CREATE TABLE event_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL,
    state_hash TEXT NOT NULL,
    result JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, tick)
);
CREATE INDEX event_executions_timeline_id_idx ON event_executions(timeline_id);

CREATE TABLE snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    state JSONB NOT NULL,
    state_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, tick)
);
CREATE INDEX snapshots_timeline_tick_idx ON snapshots(timeline_id, tick);

CREATE TABLE simulation_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    requested_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    target_ticks BIGINT NOT NULL CHECK (target_ticks > 0),
    completed_ticks BIGINT NOT NULL DEFAULT 0,
    start_tick BIGINT NOT NULL,
    final_tick BIGINT,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX simulation_jobs_timeline_id_idx ON simulation_jobs(timeline_id);
CREATE INDEX simulation_jobs_status_idx ON simulation_jobs(status);
