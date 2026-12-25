package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrConflict reports a uniqueness or concurrency conflict.
var ErrConflict = errors.New("conflict")

func (s *Store) CreateJob(ctx context.Context, timelineID string, requestedTicks int64, userID string) (*Job, error) {
	const q = `INSERT INTO simulation_jobs (id, timeline_id, requested_ticks, created_by, current_tick)
               VALUES ($1::uuid, $2::uuid, $3, $4::uuid,
                       (SELECT current_tick FROM timelines WHERE id=$2::uuid))
               RETURNING id::text, timeline_id::text, requested_ticks, status, current_tick,
                         cancel_requested, created_at`
	j := &Job{}
	err := s.pool.QueryRow(ctx, q, newUUID(), timelineID, requestedTicks, userID).
		Scan(&j.ID, &j.TimelineID, &j.RequestedTicks, &j.Status, &j.CurrentTick, &j.CancelRequested, &j.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: an active simulation job already exists for this timeline", ErrConflict)
		}
		return nil, err
	}
	return j, nil
}

func (s *Store) JobByID(ctx context.Context, id string) (*Job, error) {
	const q = `SELECT id::text, timeline_id::text, requested_ticks, status, current_tick, error,
                      cancel_requested, created_by::text, created_at, started_at, finished_at
               FROM simulation_jobs WHERE id=$1::uuid`
	return s.scanJob(s.pool.QueryRow(ctx, q, id))
}

func (s *Store) scanJob(row pgx.Row) (*Job, error) {
	var j Job
	var createdBy *string
	err := row.Scan(&j.ID, &j.TimelineID, &j.RequestedTicks, &j.Status, &j.CurrentTick, &j.Error,
		&j.CancelRequested, &createdBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.CreatedBy = createdBy
	return &j, nil
}

// ClaimNextPending atomically transitions the oldest pending job to running.
// It returns ErrNotFound when no job is available.
func (s *Store) ClaimNextPending(ctx context.Context) (*Job, error) {
	const q = `UPDATE simulation_jobs SET status='running', started_at=now()
               WHERE id = (
                   SELECT id FROM simulation_jobs WHERE status='pending'
                   ORDER BY created_at ASC, id ASC
                   FOR UPDATE SKIP LOCKED LIMIT 1
               )
               RETURNING id::text, timeline_id::text, requested_ticks, status, current_tick,
                         cancel_requested, created_by::text, created_at, started_at, finished_at`
	j := &Job{Status: "running"}
	var createdBy *string
	err := s.pool.QueryRow(ctx, q).Scan(&j.ID, &j.TimelineID, &j.RequestedTicks, &j.Status, &j.CurrentTick,
		&j.CancelRequested, &createdBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.CreatedBy = createdBy
	return j, nil
}

func (s *Store) FinishJob(ctx context.Context, id, status string, jobErr *string) error {
	_, err := s.pool.Exec(ctx, `UPDATE simulation_jobs SET status=$2, error=$3, finished_at=now()
                                 WHERE id=$1::uuid`, id, status, jobErr)
	return err
}

// RequestCancel flags a running job for cancellation. A pending job is
// cancelled immediately so a worker never starts it.
func (s *Store) RequestCancel(ctx context.Context, id string) (string, error) {
	const q = `UPDATE simulation_jobs
               SET cancel_requested=true,
                   status = CASE WHEN status='pending' THEN 'cancelled' ELSE status END,
                   finished_at = CASE WHEN status='pending' THEN now() ELSE finished_at END
               WHERE id=$1::uuid AND status IN ('pending','running')
               RETURNING status`
	var status string
	err := s.pool.QueryRow(ctx, q, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return status, nil
}

// RecoverInterruptedJobs marks jobs left pending or running by an application
// restart as failed. Committed ticks remain intact because every tick is its
// own transaction.
func (s *Store) RecoverInterruptedJobs(ctx context.Context) (int64, error) {
	ct, err := s.pool.Exec(ctx, `UPDATE simulation_jobs
        SET status='failed', error='interrupted by application restart', finished_at=now()
        WHERE status IN ('pending','running')`)
	if err != nil {
		return 0, err
	}
	return ct.RowsAffected(), nil
}

// ListJobsForTimeline returns recent jobs for one timeline.
func (s *Store) ListJobsForTimeline(ctx context.Context, timelineID string) ([]Job, error) {
	const q = `SELECT id::text, timeline_id::text, requested_ticks, status, current_tick, error,
                      cancel_requested, created_by::text, created_at, started_at, finished_at
               FROM simulation_jobs WHERE timeline_id=$1::uuid ORDER BY created_at DESC LIMIT 50`
	rows, err := s.pool.Query(ctx, q, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var createdBy *string
		if err := rows.Scan(&j.ID, &j.TimelineID, &j.RequestedTicks, &j.Status, &j.CurrentTick, &j.Error,
			&j.CancelRequested, &createdBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
			return nil, err
		}
		j.CreatedBy = createdBy
		out = append(out, j)
	}
	return out, rows.Err()
}
