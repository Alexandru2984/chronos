CREATE TABLE users (
    id            uuid        PRIMARY KEY,
    email         text        NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
    display_name  text        NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 80),
    password_hash text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

-- Only the SHA-256 of a session token is stored.
CREATE TABLE sessions (
    token_hash bytea       PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expiry_idx ON sessions (expires_at);

CREATE TABLE universes (
    id             uuid        PRIMARY KEY,
    owner_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description    text        NOT NULL DEFAULT '',
    seed           bigint      NOT NULL,
    schema_version integer     NOT NULL CHECK (schema_version > 0),
    rule_params    jsonb       NOT NULL,
    revision       bigint      NOT NULL DEFAULT 1,
    archived_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX universes_owner_idx ON universes (owner_id, updated_at DESC);

CREATE TABLE universe_shares (
    universe_id uuid        NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    permission  text        NOT NULL DEFAULT 'read' CHECK (permission = 'read'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);
CREATE INDEX universe_shares_user_idx ON universe_shares (user_id);

-- Initial definition of a universe.
CREATE TABLE factions (
    universe_id             uuid    NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    key                     text    NOT NULL CHECK (key ~ '^[a-z0-9][a-z0-9_-]{0,47}$'),
    name                    text    NOT NULL,
    description             text    NOT NULL DEFAULT '',
    population              bigint  NOT NULL CHECK (population >= 0),
    food                    bigint  NOT NULL CHECK (food >= 0),
    energy                  bigint  NOT NULL CHECK (energy >= 0),
    materials               bigint  NOT NULL CHECK (materials >= 0),
    technology              integer NOT NULL CHECK (technology BETWEEN 0 AND 1000),
    stability               integer NOT NULL CHECK (stability BETWEEN 0 AND 1000),
    production_food_bp      integer NOT NULL CHECK (production_food_bp >= 0),
    production_energy_bp    integer NOT NULL CHECK (production_energy_bp >= 0),
    production_materials_bp integer NOT NULL CHECK (production_materials_bp >= 0),
    consumption_food_bp     integer NOT NULL CHECK (consumption_food_bp >= 0),
    consumption_energy_bp   integer NOT NULL CHECK (consumption_energy_bp >= 0),
    consumption_materials_bp integer NOT NULL CHECK (consumption_materials_bp >= 0),
    PRIMARY KEY (universe_id, key)
);

CREATE TABLE relationships (
    universe_id uuid    NOT NULL,
    source_key  text    NOT NULL,
    target_key  text    NOT NULL,
    score       integer NOT NULL CHECK (score BETWEEN -100 AND 100),
    status      text    NOT NULL CHECK (status IN ('cooperative', 'neutral', 'hostile')),
    PRIMARY KEY (universe_id, source_key, target_key),
    CHECK (source_key <> target_key),
    FOREIGN KEY (universe_id, source_key) REFERENCES factions (universe_id, key) ON DELETE CASCADE,
    FOREIGN KEY (universe_id, target_key) REFERENCES factions (universe_id, key) ON DELETE CASCADE
);

CREATE TABLE universe_rules (
    universe_id uuid    NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    key         text    NOT NULL,
    priority    integer NOT NULL,
    definition  jsonb   NOT NULL,
    PRIMARY KEY (universe_id, key)
);

CREATE TABLE universe_events (
    universe_id uuid  NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    key         text  NOT NULL,
    kind        text  NOT NULL CHECK (kind IN ('scheduled', 'conditional')),
    definition  jsonb NOT NULL,
    PRIMARY KEY (universe_id, key)
);

CREATE TABLE timelines (
    id           uuid        PRIMARY KEY,
    universe_id  uuid        NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    parent_id    uuid,
    fork_tick    bigint      NOT NULL DEFAULT 0 CHECK (fork_tick >= 0),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description  text        NOT NULL DEFAULT '',
    seed         bigint      NOT NULL,
    rule_params  jsonb       NOT NULL,
    faction_meta jsonb       NOT NULL,
    current_tick bigint      NOT NULL,
    status       text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    customized   boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, universe_id),
    -- A parent must belong to the same universe.
    FOREIGN KEY (parent_id, universe_id) REFERENCES timelines (id, universe_id),
    CHECK (parent_id <> id),
    CHECK (parent_id IS NOT NULL OR fork_tick = 0),
    CHECK (current_tick >= fork_tick)
);
CREATE INDEX timelines_universe_idx ON timelines (universe_id, created_at);
CREATE INDEX timelines_parent_idx ON timelines (parent_id);

-- Lineage is set once at creation, which makes cycles impossible.
CREATE FUNCTION forbid_lineage_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.parent_id IS DISTINCT FROM OLD.parent_id
       OR NEW.fork_tick <> OLD.fork_tick
       OR NEW.universe_id <> OLD.universe_id THEN
        RAISE EXCEPTION 'timeline lineage is immutable';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER timelines_lineage BEFORE UPDATE ON timelines
    FOR EACH ROW EXECUTE FUNCTION forbid_lineage_change();

CREATE TABLE timeline_rules (
    timeline_id uuid    NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    key         text    NOT NULL,
    priority    integer NOT NULL,
    definition  jsonb   NOT NULL,
    PRIMARY KEY (timeline_id, key)
);

CREATE TABLE timeline_events (
    timeline_id   uuid   NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    key           text   NOT NULL,
    kind          text   NOT NULL CHECK (kind IN ('scheduled', 'conditional')),
    definition    jsonb  NOT NULL,
    active_from   bigint NOT NULL CHECK (active_from >= 1),
    retired_after bigint,
    PRIMARY KEY (timeline_id, key)
);

-- The primary key makes a repeated execution of an event in a tick impossible.
CREATE TABLE event_executions (
    timeline_id uuid   NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    tick        bigint NOT NULL CHECK (tick >= 1),
    event_key   text   NOT NULL,
    name        text   NOT NULL,
    kind        text   NOT NULL,
    changes     jsonb  NOT NULL,
    PRIMARY KEY (timeline_id, tick, event_key)
);
CREATE INDEX event_executions_key_idx ON event_executions (timeline_id, event_key);

CREATE TABLE snapshots (
    timeline_id uuid        NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    tick        bigint      NOT NULL CHECK (tick >= 0),
    state       text        NOT NULL, -- canonical serialization, byte exact
    hash        text        NOT NULL CHECK (char_length(hash) = 64),
    population  bigint      NOT NULL,
    food        bigint      NOT NULL,
    energy      bigint      NOT NULL,
    materials   bigint      NOT NULL,
    technology  bigint      NOT NULL,
    stability   bigint      NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (timeline_id, tick)
);

CREATE FUNCTION forbid_snapshot_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'snapshots are immutable';
END $$;
CREATE TRIGGER snapshots_immutable BEFORE UPDATE ON snapshots
    FOR EACH ROW EXECUTE FUNCTION forbid_snapshot_update();

CREATE TABLE jobs (
    id               uuid        PRIMARY KEY,
    timeline_id      uuid        NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    user_id          uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    requested_ticks  bigint      NOT NULL CHECK (requested_ticks >= 1),
    start_tick       bigint      NOT NULL,
    target_tick      bigint      NOT NULL,
    completed_ticks  bigint      NOT NULL DEFAULT 0,
    status           text        NOT NULL DEFAULT 'queued'
                     CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    error            text        NOT NULL DEFAULT '',
    cancel_requested boolean     NOT NULL DEFAULT false,
    attempts         integer     NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    started_at       timestamptz,
    finished_at      timestamptz,
    updated_at       timestamptz NOT NULL DEFAULT now()
);
-- At most one unfinished job may modify a timeline.
CREATE UNIQUE INDEX jobs_one_active_per_timeline ON jobs (timeline_id)
    WHERE status IN ('queued', 'running');
CREATE INDEX jobs_queue_idx ON jobs (created_at) WHERE status = 'queued';
CREATE INDEX jobs_timeline_idx ON jobs (timeline_id, created_at DESC);
CREATE INDEX jobs_user_active_idx ON jobs (user_id) WHERE status IN ('queued', 'running');
