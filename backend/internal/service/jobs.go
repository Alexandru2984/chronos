package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Job statuses.
const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
	JobCancelled = "cancelled"
)

// Job is a request to advance a timeline.
type Job struct {
	ID              uuid.UUID  `json:"id"`
	TimelineID      uuid.UUID  `json:"timelineId"`
	RequestedTicks  int64      `json:"requestedTicks"`
	StartTick       int64      `json:"startTick"`
	TargetTick      int64      `json:"targetTick"`
	CompletedTicks  int64      `json:"completedTicks"`
	Status          string     `json:"status"`
	Error           string     `json:"error"`
	CancelRequested bool       `json:"cancelRequested"`
	CreatedAt       time.Time  `json:"createdAt"`
	StartedAt       *time.Time `json:"startedAt"`
	FinishedAt      *time.Time `json:"finishedAt"`
}

// Finished reports whether the job can no longer change.
func (j Job) Finished() bool {
	return j.Status == JobSucceeded || j.Status == JobFailed || j.Status == JobCancelled
}

const jobColumns = `id, timeline_id, requested_ticks, start_tick, target_tick, completed_ticks, status, error,
	cancel_requested, created_at, started_at, finished_at`

func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.TimelineID, &j.RequestedTicks, &j.StartTick, &j.TargetTick, &j.CompletedTicks,
		&j.Status, &j.Error, &j.CancelRequested, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, errNotFound
	}
	return j, err
}

// Hub notifies progress streams after a job changes.
type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan struct{}]struct{}
}

// NewHub builds an empty Hub.
func NewHub() *Hub { return &Hub{subs: map[uuid.UUID]map[chan struct{}]struct{}{}} }

// Subscribe returns a coalescing notification channel and its release function.
func (h *Hub) Subscribe(jobID uuid.UUID) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[jobID] == nil {
		h.subs[jobID] = map[chan struct{}]struct{}{}
	}
	h.subs[jobID][ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs[jobID], ch)
		if len(h.subs[jobID]) == 0 {
			delete(h.subs, jobID)
		}
	}
}

// Publish wakes subscribers without ever blocking the worker.
func (h *Hub) Publish(jobID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[jobID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Service) wakeWorkers() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Simulate queues a job advancing the timeline by ticks.
func (s *Service) Simulate(ctx context.Context, userID, timelineID uuid.UUID, ticks int64) (job Job, err error) {
	if ticks < 1 || ticks > s.Limits.MaxJobTicks {
		return job, invalidField("ticks", fmt.Sprintf("must be between 1 and %d", s.Limits.MaxJobTicks))
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, timelineID)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		// Locking the user makes the per-user quota exact under concurrency.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		t, err := lockTimeline(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if t.ActiveJob {
			return errJobActive
		}
		if t.Status != "active" {
			return fail(KindConflict, "timeline_archived", "the timeline is archived")
		}
		if t.CurrentTick+ticks > s.Limits.MaxTimelineTick {
			return fail(KindUnprocessable, "tick_limit", "a timeline cannot advance past tick %d", s.Limits.MaxTimelineTick)
		}
		var active int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE user_id = $1 AND status IN ('queued','running')`, userID).
			Scan(&active); err != nil {
			return err
		}
		if active >= s.Limits.MaxActiveJobsPerUser {
			return fail(KindLimit, "job_limit", "you already have %d unfinished jobs", active)
		}
		job, err = scanJob(tx.QueryRow(ctx, `INSERT INTO jobs (id, timeline_id, user_id, requested_ticks, start_tick, target_tick)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+jobColumns,
			uuid.New(), timelineID, userID, ticks, t.CurrentTick, t.CurrentTick+ticks))
		if isUniqueViolation(err) {
			return errJobActive
		}
		return err
	})
	if err == nil {
		s.wakeWorkers()
	}
	return job, err
}

func jobAccess(ctx context.Context, q querier, userID, jobID uuid.UUID) (Job, access, error) {
	job, err := scanJob(q.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1`, jobID))
	if err != nil {
		return job, access{}, err
	}
	a, err := timelineAccess(ctx, q, userID, job.TimelineID)
	return job, a, err
}

// GetJob returns a job's progress.
func (s *Service) GetJob(ctx context.Context, userID, jobID uuid.UUID) (Job, error) {
	job, _, err := jobAccess(ctx, s.pool, userID, jobID)
	return job, err
}

// ListJobs returns the most recent jobs of a timeline.
func (s *Service) ListJobs(ctx context.Context, userID, timelineID uuid.UUID) ([]Job, error) {
	if _, err := timelineAccess(ctx, s.pool, userID, timelineID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+` FROM jobs WHERE timeline_id = $1 ORDER BY created_at DESC, id LIMIT 20`, timelineID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) { return scanJob(row) })
}

// CancelJob stops a job after its last committed tick.
func (s *Service) CancelJob(ctx context.Context, userID, jobID uuid.UUID) (job Job, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		_, a, err := jobAccess(ctx, tx, userID, jobID)
		if err != nil {
			return err
		}
		if err := a.requireOwner(); err != nil {
			return err
		}
		job, err = scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1 FOR UPDATE`, jobID))
		if err != nil {
			return err
		}
		if job.Finished() {
			return fail(KindConflict, "job_finished", "the job has already %s", job.Status)
		}
		job, err = scanJob(tx.QueryRow(ctx, `UPDATE jobs SET cancel_requested = true,
			status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
			finished_at = CASE WHEN status = 'queued' THEN now() ELSE finished_at END,
			updated_at = now() WHERE id = $1 RETURNING `+jobColumns, jobID))
		return err
	})
	if err == nil {
		s.Hub.Publish(jobID)
	}
	return job, err
}
