package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/chronos/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type JobRepository struct {
	pool *pgxpool.Pool
}

func NewJobRepository(pool *pgxpool.Pool) *JobRepository {
	return &JobRepository{pool: pool}
}

func (r *JobRepository) CreateJob(ctx context.Context, timelineID, userID uuid.UUID, ticks int64) (domain.SimulationJob, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentTick int64
	var status string
	if err := tx.QueryRow(ctx, `SELECT current_tick, status FROM timelines WHERE id = $1 FOR UPDATE`, timelineID).Scan(&currentTick, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SimulationJob{}, ErrNotFound
		}
		return domain.SimulationJob{}, err
	}
	if status == "archived" {
		return domain.SimulationJob{}, fmt.Errorf("%w: cannot simulate an archived timeline", ErrConflict)
	}

	jobID := uuid.New()
	targetTick := currentTick + ticks
	var job domain.SimulationJob
	err = tx.QueryRow(ctx, `
		INSERT INTO simulation_jobs (id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status)
		VALUES ($1, $2, $3, $4, $5, $4, $6, 'queued')
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, jobID, timelineID, userID, currentTick, targetTick, ticks).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	if err != nil {
		if ok, constraint := isUniqueViolation(err); ok && constraint == "idx_simulation_jobs_one_active_per_timeline" {
			return domain.SimulationJob{}, ErrActiveJobExists
		}
		return domain.SimulationJob{}, fmt.Errorf("create simulation job: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return job, nil
}

func (r *JobRepository) GetJobByID(ctx context.Context, id uuid.UUID) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		SELECT id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
		FROM simulation_jobs
		WHERE id = $1
	`, id).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SimulationJob{}, ErrNotFound
		}
		return domain.SimulationJob{}, err
	}
	return job, nil
}

func (r *JobRepository) ListJobsByTimeline(ctx context.Context, timelineID uuid.UUID, limit int) ([]domain.SimulationJob, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
		FROM simulation_jobs
		WHERE timeline_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, timelineID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SimulationJob, 0)
	for rows.Next() {
		var job domain.SimulationJob
		if err := rows.Scan(&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func (r *JobRepository) MarkJobRunning(ctx context.Context, id uuid.UUID) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = 'running', started_at = COALESCE(started_at, NOW()), updated_at = NOW()
		WHERE id = $1 AND status IN ('queued', 'running')
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, id).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SimulationJob{}, ErrNotFound
		}
		return domain.SimulationJob{}, err
	}
	return job, nil
}

func (r *JobRepository) CompleteJob(ctx context.Context, id uuid.UUID, finalTick int64) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = 'completed', current_tick = $2, completed_at = NOW(), updated_at = NOW()
		WHERE id = $1
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, id, finalTick).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	return job, err
}

func (r *JobRepository) MarkJobCancelled(ctx context.Context, id uuid.UUID, lastTick int64) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = 'cancelled', cancel_requested = TRUE, current_tick = $2, completed_at = NOW(), updated_at = NOW()
		WHERE id = $1
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, id, lastTick).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	return job, err
}

func (r *JobRepository) FailJob(ctx context.Context, id uuid.UUID, errMsg string) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = 'failed', error_message = $2, completed_at = NOW(), updated_at = NOW()
		WHERE id = $1
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, id, errMsg).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	return job, err
}

func (r *JobRepository) RequestCancel(ctx context.Context, id uuid.UUID) (domain.SimulationJob, error) {
	var job domain.SimulationJob
	err := r.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET cancel_requested = TRUE,
		    status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
		    completed_at = CASE WHEN status = 'queued' THEN NOW() ELSE completed_at END,
		    updated_at = NOW()
		WHERE id = $1 AND status IN ('queued', 'running')
		RETURNING id, timeline_id, user_id, start_tick, target_tick, current_tick, ticks_requested, status, error_message, cancel_requested, created_at, started_at, completed_at, updated_at
	`, id).Scan(
		&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return r.GetJobByID(ctx, id)
		}
		return domain.SimulationJob{}, err
	}
	return job, nil
}

func (r *JobRepository) IsCancelRequested(ctx context.Context, id uuid.UUID) (bool, error) {
	var cancelled bool
	err := r.pool.QueryRow(ctx, `SELECT cancel_requested FROM simulation_jobs WHERE id = $1`, id).Scan(&cancelled)
	return cancelled, err
}

// RecoverInterruptedJobs synchronizes any active jobs left over from a prior
// crash/restart with the last committed timeline tick and returns jobs that
// should be re-enqueued into the worker pool.
func (r *JobRepository) RecoverInterruptedJobs(ctx context.Context) ([]domain.SimulationJob, error) {
	// First cancel any interrupted job that already had cancel_requested = TRUE.
	_, err := r.pool.Exec(ctx, `
		UPDATE simulation_jobs j
		SET status = 'cancelled',
		    current_tick = t.current_tick,
		    completed_at = NOW(),
		    updated_at = NOW()
		FROM timelines t
		WHERE j.timeline_id = t.id
		  AND j.status IN ('queued', 'running')
		  AND j.cancel_requested = TRUE
	`)
	if err != nil {
		return nil, fmt.Errorf("cancel interrupted jobs: %w", err)
	}

	// Mark completed any job whose timeline already reached target_tick.
	_, err = r.pool.Exec(ctx, `
		UPDATE simulation_jobs j
		SET status = 'completed',
		    current_tick = t.current_tick,
		    completed_at = NOW(),
		    updated_at = NOW()
		FROM timelines t
		WHERE j.timeline_id = t.id
		  AND j.status IN ('queued', 'running')
		  AND t.current_tick >= j.target_tick
	`)
	if err != nil {
		return nil, fmt.Errorf("finalize completed interrupted jobs: %w", err)
	}

	// Requeue remaining interrupted jobs with current_tick synced to committed timeline state.
	rows, err := r.pool.Query(ctx, `
		UPDATE simulation_jobs j
		SET status = 'queued',
		    current_tick = t.current_tick,
		    updated_at = NOW()
		FROM timelines t
		WHERE j.timeline_id = t.id
		  AND j.status IN ('queued', 'running')
		  AND j.cancel_requested = FALSE
		  AND t.current_tick < j.target_tick
		RETURNING j.id, j.timeline_id, j.user_id, j.start_tick, j.target_tick, j.current_tick, j.ticks_requested, j.status, j.error_message, j.cancel_requested, j.created_at, j.started_at, j.completed_at, j.updated_at
	`)
	if err != nil {
		return nil, fmt.Errorf("recover interrupted jobs: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SimulationJob, 0)
	for rows.Next() {
		var job domain.SimulationJob
		if err := rows.Scan(&job.ID, &job.TimelineID, &job.UserID, &job.StartTick, &job.TargetTick, &job.CurrentTick, &job.TicksRequested, &job.Status, &job.ErrorMessage, &job.CancelRequested, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, rows.Err()
}
