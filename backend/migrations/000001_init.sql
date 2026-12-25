-- Chronos initial schema
CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL UNIQUE,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_len CHECK (char_length(email) BETWEEN 3 AND 254),
    CONSTRAINT users_display_len CHECK (char_length(display_name) BETWEEN 1 AND 120)
);

CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expires_idx ON sessions(expires_at);

CREATE TABLE universes (
    id uuid PRIMARY KEY,
    owner_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    seed bigint NOT NULL DEFAULT 1,
    schema_version integer NOT NULL DEFAULT 1,
    initial_config jsonb NOT NULL,
    archived boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT universes_name_len CHECK (char_length(name) BETWEEN 1 AND 160),
    CONSTRAINT universes_desc_len CHECK (char_length(description) <= 4000)
);
CREATE INDEX universes_owner_idx ON universes(owner_id, updated_at DESC);

CREATE TABLE universe_shares (
    universe_id uuid NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission text NOT NULL DEFAULT 'read' CHECK (permission = 'read'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);
CREATE INDEX universe_shares_user_idx ON universe_shares(user_id);

CREATE TABLE factions (
    universe_id uuid NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    id text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    population bigint NOT NULL CHECK (population >= 0),
    food bigint NOT NULL CHECK (food >= 0),
    energy bigint NOT NULL CHECK (energy >= 0),
    materials bigint NOT NULL CHECK (materials >= 0),
    technology bigint NOT NULL CHECK (technology BETWEEN 0 AND 1000),
    stability bigint NOT NULL CHECK (stability BETWEEN 0 AND 1000),
    production_modifiers jsonb NOT NULL DEFAULT '{"food":0,"energy":0,"materials":0}'::jsonb,
    consumption_modifiers jsonb NOT NULL DEFAULT '{"food":0,"energy":0,"materials":0}'::jsonb,
    PRIMARY KEY (universe_id, id)
);

CREATE TABLE relationships (
    universe_id uuid NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    source_faction_id text NOT NULL,
    target_faction_id text NOT NULL,
    score bigint NOT NULL CHECK (score BETWEEN -100 AND 100),
    status text NOT NULL CHECK (status IN ('cooperation', 'hostility', 'neutral')),
    PRIMARY KEY (universe_id, source_faction_id, target_faction_id),
    FOREIGN KEY (universe_id, source_faction_id) REFERENCES factions(universe_id, id) ON DELETE CASCADE,
    FOREIGN KEY (universe_id, target_faction_id) REFERENCES factions(universe_id, id) ON DELETE CASCADE,
    CONSTRAINT relationships_no_self CHECK (source_faction_id <> target_faction_id)
);

CREATE TABLE rules (
    universe_id uuid PRIMARY KEY REFERENCES universes(id) ON DELETE CASCADE,
    rules jsonb NOT NULL
);

CREATE TABLE timelines (
    id uuid PRIMARY KEY,
    universe_id uuid NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    parent_timeline_id uuid REFERENCES timelines(id) ON DELETE RESTRICT,
    fork_tick bigint NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    current_tick bigint NOT NULL DEFAULT 0 CHECK (current_tick >= 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    rules jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT timelines_no_self_parent CHECK (parent_timeline_id IS NULL OR parent_timeline_id <> id),
    CONSTRAINT timelines_root_fork CHECK ((parent_timeline_id IS NULL AND fork_tick = 0) OR parent_timeline_id IS NOT NULL)
);
CREATE INDEX timelines_universe_idx ON timelines(universe_id, created_at);
CREATE INDEX timelines_parent_idx ON timelines(parent_timeline_id);

CREATE TABLE timeline_events (
    timeline_id uuid NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    id text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    trigger jsonb NOT NULL,
    effects jsonb NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed')),
    execution_tick bigint,
    PRIMARY KEY (timeline_id, id)
);
CREATE INDEX timeline_events_status_idx ON timeline_events(timeline_id, status);

CREATE TABLE event_executions (
    id bigserial PRIMARY KEY,
    timeline_id uuid NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick bigint NOT NULL CHECK (tick >= 0),
    event_id text NOT NULL,
    event_name text NOT NULL,
    source text NOT NULL,
    effects jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (timeline_id, tick, event_id)
);
CREATE INDEX event_executions_timeline_idx ON event_executions(timeline_id, tick);

CREATE TABLE snapshots (
    timeline_id uuid NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    tick bigint NOT NULL CHECK (tick >= 0),
    state jsonb NOT NULL,
    state_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (timeline_id, tick)
);

CREATE TABLE simulation_jobs (
    id uuid PRIMARY KEY,
    timeline_id uuid NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    from_tick bigint NOT NULL,
    target_tick bigint NOT NULL,
    status text NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    progressed_ticks integer NOT NULL DEFAULT 0,
    last_hash text NOT NULL DEFAULT '',
    error_message text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz,
    CONSTRAINT simulation_jobs_range CHECK (target_tick >= from_tick)
);
CREATE UNIQUE INDEX simulation_jobs_one_active_idx ON simulation_jobs(timeline_id) WHERE status IN ('queued', 'running');
CREATE INDEX simulation_jobs_user_idx ON simulation_jobs(user_id, created_at DESC);
