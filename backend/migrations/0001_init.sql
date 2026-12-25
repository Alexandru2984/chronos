CREATE TABLE users (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower_uidx ON users (lower(email));

CREATE TABLE sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE universes (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    seed BIGINT NOT NULL,
    schema_version INT NOT NULL DEFAULT 1,
    initial_config JSONB NOT NULL,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX universes_owner_id_idx ON universes (owner_id);

CREATE TABLE factions (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    stable_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    population BIGINT NOT NULL CHECK (population >= 0),
    food BIGINT NOT NULL CHECK (food >= 0),
    energy BIGINT NOT NULL CHECK (energy >= 0),
    materials BIGINT NOT NULL CHECK (materials >= 0),
    technology BIGINT NOT NULL CHECK (technology >= 0 AND technology <= 1000),
    stability BIGINT NOT NULL CHECK (stability >= 0 AND stability <= 1000),
    production_modifiers JSONB NOT NULL DEFAULT '{}'::jsonb,
    consumption_modifiers JSONB NOT NULL DEFAULT '{}'::jsonb,
    position INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (universe_id, stable_id)
);
CREATE INDEX factions_universe_id_idx ON factions (universe_id);

CREATE TABLE relationships (
    id UUID PRIMARY KEY,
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
CREATE INDEX relationships_universe_id_idx ON relationships (universe_id);

CREATE TABLE timelines (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id UUID REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick BIGINT NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    base_tick BIGINT NOT NULL DEFAULT 0 CHECK (base_tick >= 0),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    current_tick BIGINT NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    config JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX timelines_universe_id_idx ON timelines (universe_id);
CREATE INDEX timelines_parent_id_idx ON timelines (parent_timeline_id);
CREATE UNIQUE INDEX timelines_root_uidx ON timelines (universe_id) WHERE parent_timeline_id IS NULL;

CREATE TABLE snapshots (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    state JSONB NOT NULL,
    state_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, tick)
);
CREATE INDEX snapshots_timeline_tick_idx ON snapshots (timeline_id, tick);

CREATE TABLE events (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    stable_id TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    target_faction_id TEXT NOT NULL DEFAULT '',
    trigger_type TEXT NOT NULL CHECK (trigger_type IN ('scheduled', 'conditional')),
    scheduled_tick BIGINT NOT NULL DEFAULT 0 CHECK (scheduled_tick >= 0),
    repeat_every BIGINT NOT NULL DEFAULT 0 CHECK (repeat_every >= 0),
    one_time BOOLEAN NOT NULL DEFAULT true,
    condition JSONB,
    chance_basis_points INT NOT NULL DEFAULT 10000 CHECK (chance_basis_points >= 0 AND chance_basis_points <= 10000),
    effects JSONB NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at_tick BIGINT NOT NULL DEFAULT 0 CHECK (created_at_tick >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, stable_id)
);
CREATE INDEX events_timeline_id_idx ON events (timeline_id);

CREATE TABLE event_executions (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    event_stable_id TEXT NOT NULL,
    tick BIGINT NOT NULL CHECK (tick >= 0),
    executed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, event_stable_id, tick)
);
CREATE INDEX event_executions_timeline_tick_idx ON event_executions (timeline_id, tick);
CREATE INDEX event_executions_event_id_idx ON event_executions (event_id);

CREATE TABLE simulation_jobs (
    id UUID PRIMARY KEY,
    timeline_id UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'cancelled', 'failed', 'interrupted')),
    start_tick BIGINT NOT NULL,
    end_tick BIGINT NOT NULL,
    ticks_requested INT NOT NULL CHECK (ticks_requested > 0),
    ticks_completed INT NOT NULL DEFAULT 0 CHECK (ticks_completed >= 0),
    error_message TEXT NOT NULL DEFAULT '',
    cancel_requested BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX simulation_jobs_active_timeline_uidx
    ON simulation_jobs (timeline_id) WHERE status IN ('queued', 'running');
CREATE INDEX simulation_jobs_timeline_id_idx ON simulation_jobs (timeline_id);
CREATE INDEX simulation_jobs_owner_id_idx ON simulation_jobs (owner_id);
CREATE INDEX simulation_jobs_status_idx ON simulation_jobs (status);

CREATE TABLE universe_shares (
    id UUID PRIMARY KEY,
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ
);
CREATE INDEX universe_shares_universe_id_idx ON universe_shares (universe_id);
