-- Chronos migration 0002: universes, sharing and import bookkeeping.

CREATE TABLE universes (
    id             UUID PRIMARY KEY,
    owner_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    seed           BIGINT NOT NULL,
    schema_version INTEGER NOT NULL,
    config         JSONB NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT universes_status_check CHECK (status IN ('active', 'archived'))
);

CREATE INDEX universes_owner_idx ON universes(owner_id);
CREATE INDEX universes_owner_status_idx ON universes(owner_id, status);

CREATE TABLE universe_shares (
    universe_id UUID NOT NULL REFERENCES universes(id) ON DELETE CASCADE,
    grantee_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission  TEXT NOT NULL DEFAULT 'read',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, grantee_id),
    CONSTRAINT universe_shares_permission_check CHECK (permission IN ('read'))
);

CREATE INDEX universe_shares_grantee_idx ON universe_shares(grantee_id);
