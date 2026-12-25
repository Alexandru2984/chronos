package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/engine"
)

// Job lifecycle errors.
var (
	ErrJobCancelled = errors.New("job cancelled")
	ErrJobInactive  = errors.New("job is not running")
)

const jobCols = `id, timeline_id, universe_id, owner_id, status, start_tick, end_tick, ticks_requested, ticks_completed, error_message, cancel_requested, created_at, started_at, finished_at, updated_at`

func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.TimelineID, &j.UniverseID, &j.OwnerID, &j.Status, &j.StartTick, &j.EndTick, &j.TicksRequested, &j.TicksCompleted, &j.ErrorMessage, &j.CancelRequested, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.UpdatedAt)
	return j, err
}

// CreateJob queues a simulation job for a timeline. Only one active job per timeline is allowed.
func (s *Store) CreateJob(ctx context.Context, timelineID, universeID, ownerID uuid.UUID, ticks int, maxTotalTick int64) (Job, error) {
	if ticks <= 0 {
		return Job{}, fmt.Errorf("%w: ticks must be >= 1", ErrInvalid)
	}
	var out Job
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id=$1 FOR UPDATE`, timelineID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, t.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		if t.Status != "active" {
			return fmt.Errorf("%w: timeline is archived", ErrConflict)
		}
		active, err := hasActiveJobTx(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if active {
			return fmt.Errorf("%w: timeline already has an active simulation job", ErrConflict)
		}
		endTick := t.CurrentTick + int64(ticks)
		if endTick < t.CurrentTick || (maxTotalTick > 0 && endTick > maxTotalTick) {
			return fmt.Errorf("%w: resulting tick exceeds the configured limit", ErrInvalid)
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO simulation_jobs (id, timeline_id, universe_id, owner_id, status, start_tick, end_tick, ticks_requested)
			VALUES ($1,$2,$3,$4,'queued',$5,$6,$7)
			RETURNING `+jobCols,
			uuid.New(), timelineID, universeID, ownerID, t.CurrentTick, endTick, ticks)
		out, err = scanJob(row)
		if err != nil {
			if IsUniqueViolation(err) {
				return fmt.Errorf("%w: timeline already has an active simulation job", ErrConflict)
			}
			return err
		}
		return nil
	})
	return out, err
}

// GetJob loads a job by ID.
func (s *Store) GetJob(ctx context.Context, id uuid.UUID) (Job, error) {
	j, err := scanJob(s.Pool.QueryRow(ctx, `SELECT `+jobCols+` FROM simulation_jobs WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	return j, err
}

// CancelJob requests cancellation. Queued jobs are cancelled immediately; running jobs stop after the last committed tick.
func (s *Store) CancelJob(ctx context.Context, id uuid.UUID) (Job, error) {
	var out Job
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		j, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobCols+` FROM simulation_jobs WHERE id=$1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		switch j.Status {
		case "queued":
			row := tx.QueryRow(ctx, `
				UPDATE simulation_jobs SET status='cancelled', cancel_requested=true, finished_at=now(), updated_at=now()
				WHERE id=$1 RETURNING `+jobCols, id)
			out, err = scanJob(row)
			return err
		case "running":
			row := tx.QueryRow(ctx, `
				UPDATE simulation_jobs SET cancel_requested=true, updated_at=now()
				WHERE id=$1 RETURNING `+jobCols, id)
			out, err = scanJob(row)
			return err
		default:
			out = j
			return nil
		}
	})
	return out, err
}

// InterruptRunningJobs marks jobs left running by a previous process as interrupted.
func (s *Store) InterruptRunningJobs(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE simulation_jobs
		SET status='interrupted', error_message='interrupted by server restart; last committed tick preserved', finished_at=now(), updated_at=now()
		WHERE status='running'`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ListQueuedJobIDs returns queued job IDs ordered by creation time.
func (s *Store) ListQueuedJobIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM simulation_jobs WHERE status='queued' ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ClaimJob atomically transitions a queued job to running. Returns false if it was claimed or cancelled.
func (s *Store) ClaimJob(ctx context.Context, id uuid.UUID) (Job, bool, error) {
	var out Job
	claimed := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		j, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobCols+` FROM simulation_jobs WHERE id=$1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if j.Status != "queued" {
			return nil
		}
		row := tx.QueryRow(ctx, `
			UPDATE simulation_jobs SET status='running', started_at=now(), updated_at=now()
			WHERE id=$1 RETURNING `+jobCols, id)
		out, err = scanJob(row)
		if err != nil {
			return err
		}
		claimed = true
		return nil
	})
	return out, claimed, err
}

// TickCommit is the transactional input for committing one simulated tick.
type TickCommit struct {
	JobID        uuid.UUID
	TimelineID   uuid.UUID
	PreviousTick int64
	NewState     engine.State
	NewHash      string
	Executions   []engine.EventExecution
	EventIDs     map[string]uuid.UUID
}

// CommitTick persists a snapshot, event executions, timeline tick and job progress atomically.
// It returns ErrJobCancelled if cancellation was requested and ErrJobInactive if the job is no longer running.
func (s *Store) CommitTick(ctx context.Context, tc TickCommit) error {
	if tc.NewState.Tick != tc.PreviousTick+1 {
		return fmt.Errorf("%w: new tick %d does not follow previous tick %d", ErrInvalid, tc.NewState.Tick, tc.PreviousTick)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var status string
		var cancelRequested bool
		err := tx.QueryRow(ctx, `SELECT status, cancel_requested FROM simulation_jobs WHERE id=$1 FOR UPDATE`, tc.JobID).Scan(&status, &cancelRequested)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrJobInactive
		}
		if err != nil {
			return err
		}
		if cancelRequested || status == "cancelled" {
			return ErrJobCancelled
		}
		if status != "running" {
			return ErrJobInactive
		}
		var currentTick int64
		err = tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id=$1 FOR UPDATE`, tc.TimelineID).Scan(&currentTick)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if currentTick != tc.PreviousTick {
			return fmt.Errorf("%w: timeline tick changed (expected %d, found %d)", ErrConflict, tc.PreviousTick, currentTick)
		}
		stateJSON, err := json.Marshal(tc.NewState)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO snapshots (id, timeline_id, tick, state, state_hash) VALUES ($1,$2,$3,$4,$5)`,
			uuid.New(), tc.TimelineID, tc.NewState.Tick, stateJSON, tc.NewHash); err != nil {
			if IsUniqueViolation(err) {
				return fmt.Errorf("%w: snapshot already exists for tick %d", ErrConflict, tc.NewState.Tick)
			}
			return err
		}
		for _, ex := range tc.Executions {
			eventID, ok := tc.EventIDs[ex.EventID]
			if !ok {
				return fmt.Errorf("unknown executed event %q", ex.EventID)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO event_executions (id, timeline_id, event_id, event_stable_id, tick)
				VALUES ($1,$2,$3,$4,$5)
				ON CONFLICT (timeline_id, event_stable_id, tick) DO NOTHING`,
				uuid.New(), tc.TimelineID, eventID, ex.EventID, ex.Tick); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE timelines SET current_tick=$2, updated_at=now() WHERE id=$1`, tc.TimelineID, tc.NewState.Tick); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE simulation_jobs SET ticks_completed = ticks_completed + 1, updated_at=now() WHERE id=$1`, tc.JobID); err != nil {
			return err
		}
		return nil
	})
}

// FinishJob transitions an active job to a terminal state and returns the resulting job.
func (s *Store) FinishJob(ctx context.Context, id uuid.UUID, status, errMsg string) (Job, error) {
	switch status {
	case "completed", "cancelled", "failed", "interrupted":
	default:
		return Job{}, fmt.Errorf("%w: invalid terminal job status %q", ErrInvalid, status)
	}
	var out Job
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			UPDATE simulation_jobs
			SET status=$2, error_message=$3, finished_at=now(), updated_at=now(),
			    cancel_requested = CASE WHEN $2='cancelled' THEN true ELSE cancel_requested END
			WHERE id=$1 AND status IN ('queued','running')
			RETURNING `+jobCols, id, status, errMsg)
		j, err := scanJob(row)
		if errors.Is(err, pgx.ErrNoRows) {
			row = tx.QueryRow(ctx, `SELECT `+jobCols+` FROM simulation_jobs WHERE id=$1`, id)
			j, err = scanJob(row)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		out = j
		return nil
	})
	return out, err
}

// JobCancelRequested reports whether cancellation is requested and the current status.
func (s *Store) JobCancelRequested(ctx context.Context, id uuid.UUID) (bool, string, error) {
	var cancel bool
	var status string
	err := s.Pool.QueryRow(ctx, `SELECT cancel_requested, status FROM simulation_jobs WHERE id=$1`, id).Scan(&cancel, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", ErrNotFound
	}
	return cancel, status, err
}

// Ensure time import is used by pointer types.
var _ = time.Time{}
