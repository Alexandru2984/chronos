package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateJob(ctx context.Context, timelineID, userID string, fromTick, targetTick int64) (Job, error) {
	id, err := NewUUID()
	if err != nil {
		return Job{}, err
	}
	var j Job
	err = s.pool.QueryRow(ctx,
		`INSERT INTO simulation_jobs(id, timeline_id, user_id, from_tick, target_tick, status)
		 VALUES ($1,$2,$3,$4,$5,'queued')
		 RETURNING id, timeline_id, user_id, from_tick, target_tick, status, progressed_ticks,
		           last_hash, error_message, created_at, started_at, finished_at`,
		id, timelineID, userID, fromTick, targetTick,
	).Scan(&j.ID, &j.TimelineID, &j.UserID, &j.FromTick, &j.TargetTick, &j.Status,
		&j.ProgressedTicks, &j.LastHash, &j.ErrorMessage, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if isUniqueViolation(err) {
		return Job{}, ErrJobActive
	}
	return j, err
}

func (s *Store) GetJob(ctx context.Context, jobID string) (Job, error) {
	var j Job
	err := s.pool.QueryRow(ctx,
		`SELECT id, timeline_id, user_id, from_tick, target_tick, status, progressed_ticks,
		        last_hash, error_message, created_at, started_at, finished_at
		 FROM simulation_jobs WHERE id = $1`, jobID,
	).Scan(&j.ID, &j.TimelineID, &j.UserID, &j.FromTick, &j.TargetTick, &j.Status,
		&j.ProgressedTicks, &j.LastHash, &j.ErrorMessage, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	return j, mapErr(err)
}

func (s *Store) StartJob(ctx context.Context, jobID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE simulation_jobs SET status = 'running', started_at = now() WHERE id = $1 AND status = 'queued'`, jobID)
	return err
}

func (s *Store) FinishJob(ctx context.Context, jobID, status, errMsg string) (Job, error) {
	var j Job
	err := s.pool.QueryRow(ctx,
		`UPDATE simulation_jobs SET status = $2, error_message = $3, finished_at = now()
		 WHERE id = $1 AND status IN ('queued', 'running')
		 RETURNING id, timeline_id, user_id, from_tick, target_tick, status, progressed_ticks,
		           last_hash, error_message, created_at, started_at, finished_at`,
		jobID, status, errMsg,
	).Scan(&j.ID, &j.TimelineID, &j.UserID, &j.FromTick, &j.TargetTick, &j.Status,
		&j.ProgressedTicks, &j.LastHash, &j.ErrorMessage, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	return j, mapErr(err)
}

// CancelJob requests cancellation. Running workers check this flag before each
// tick commit, so the last successfully committed tick is always preserved.
func (s *Store) CancelJob(ctx context.Context, jobID string) (Job, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback(ctx)
	var j Job
	err = tx.QueryRow(ctx,
		`SELECT id, timeline_id, user_id, from_tick, target_tick, status, progressed_ticks,
		        last_hash, error_message, created_at, started_at, finished_at
		 FROM simulation_jobs WHERE id = $1 FOR UPDATE`, jobID,
	).Scan(&j.ID, &j.TimelineID, &j.UserID, &j.FromTick, &j.TargetTick, &j.Status,
		&j.ProgressedTicks, &j.LastHash, &j.ErrorMessage, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if err != nil {
		return Job{}, mapErr(err)
	}
	if j.Status == "queued" || j.Status == "running" {
		err = tx.QueryRow(ctx,
			`UPDATE simulation_jobs SET status = 'cancelled', finished_at = now()
			 WHERE id = $1
			 RETURNING id, timeline_id, user_id, from_tick, target_tick, status, progressed_ticks,
			           last_hash, error_message, created_at, started_at, finished_at`, jobID,
		).Scan(&j.ID, &j.TimelineID, &j.UserID, &j.FromTick, &j.TargetTick, &j.Status,
			&j.ProgressedTicks, &j.LastHash, &j.ErrorMessage, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
		if err != nil {
			return Job{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return j, nil
}

// RecoverInterruptedJobs marks queued/running jobs left by a previous process
// as failed, leaving every timeline at its last committed tick.
func (s *Store) RecoverInterruptedJobs(ctx context.Context) (int, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE simulation_jobs SET status = 'failed',
		 error_message = 'Interrupted by server restart', finished_at = now()
		 WHERE status IN ('queued', 'running')`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// WithTx runs fn inside a transaction.
func (s *Store) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

