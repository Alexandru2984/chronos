-- Chronos migration 0004: asynchronous simulation jobs.

CREATE TABLE simulation_jobs (
    id               UUID PRIMARY KEY,
    timeline_id      UUID NOT NULL REFERENCES timelines(id) ON DELETE CASCADE,
    requested_ticks  BIGINT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending',
    current_tick     BIGINT NOT NULL DEFAULT 0,
    error            TEXT,
    cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at       TIMESTAMPTZ,
    finished_at      TIMESTAMPTZ,
    CONSTRAINT simulation_jobs_status_check
        CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    CONSTRAINT simulation_jobs_ticks_check CHECK (requested_ticks > 0)
);

CREATE INDEX simulation_jobs_timeline_idx ON simulation_jobs(timeline_id, created_at DESC);
CREATE INDEX simulation_jobs_pending_idx ON simulation_jobs(status, created_at) WHERE status = 'pending';

-- Guarantees at most one active (pending or running) job per timeline.
CREATE UNIQUE INDEX simulation_jobs_one_active_per_timeline
    ON simulation_jobs(timeline_id)
    WHERE status IN ('pending', 'running');
