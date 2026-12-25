package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// maxAttempts stops a job that keeps taking the process down with it.
const maxAttempts = 5

// Worker executes queued jobs on a fixed number of goroutines.
type Worker struct {
	Service     *Service
	Concurrency int
	PollEvery   time.Duration
	// BeforeTick, when set, runs before each tick. Tests use it to pause jobs.
	BeforeTick func(ctx context.Context, jobID uuid.UUID, nextTick int64)
}

// Recover returns jobs interrupted by a crash or restart to the queue. It must
// run before any worker starts. Committed ticks are kept, so execution resumes
// after the last one.
func (s *Service) Recover(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE jobs SET status = 'queued', updated_at = now() WHERE status = 'running'`)
	if err != nil {
		return 0, fmt.Errorf("recover jobs: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Run processes jobs until ctx is cancelled, then waits for the workers.
func (w *Worker) Run(ctx context.Context) {
	poll := w.PollEvery
	if poll <= 0 {
		poll = time.Second
	}
	var wg sync.WaitGroup
	for range max(1, w.Concurrency) {
		wg.Go(func() {
			ticker := time.NewTicker(poll)
			defer ticker.Stop()
			for ctx.Err() == nil {
				jobID, timelineID, attempts, err := w.claim(ctx)
				if err != nil {
					if ctx.Err() == nil && !errors.Is(err, pgx.ErrNoRows) {
						slog.Error("claim job", "error", err)
					}
					select {
					case <-ctx.Done():
					case <-w.Service.wake:
					case <-ticker.C:
					}
					continue
				}
				w.Service.wakeWorkers() // let an idle worker look for more work
				w.execute(ctx, jobID, timelineID, attempts)
			}
		})
	}
	wg.Wait()
}

func (w *Worker) claim(ctx context.Context) (jobID, timelineID uuid.UUID, attempts int, err error) {
	err = w.Service.pool.QueryRow(ctx, `UPDATE jobs SET status = 'running', attempts = attempts + 1,
		started_at = COALESCE(started_at, now()), updated_at = now()
		WHERE id = (SELECT id FROM jobs WHERE status = 'queued' ORDER BY created_at, id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, timeline_id, attempts`).Scan(&jobID, &timelineID, &attempts)
	return jobID, timelineID, attempts, err
}

func (w *Worker) execute(ctx context.Context, jobID, timelineID uuid.UUID, attempts int) {
	s := w.Service
	defer s.Hub.Publish(jobID)
	defer func() {
		if r := recover(); r != nil {
			slog.Error("job panicked", "job", jobID, "panic", r)
			w.finish(jobID, JobFailed, "internal simulation error")
		}
	}()
	if attempts > maxAttempts {
		w.finish(jobID, JobFailed, "the job was interrupted too many times")
		return
	}

	var engine *sim.Engine
	failures := 0
	for {
		if ctx.Err() != nil {
			w.requeue(jobID)
			return
		}
		var err error
		if engine == nil {
			engine, err = s.loadEngine(ctx, timelineID)
		}
		done := false
		if err == nil {
			if w.BeforeTick != nil {
				var next int64
				if err := s.pool.QueryRow(ctx, `SELECT current_tick + 1 FROM timelines WHERE id = $1`, timelineID).Scan(&next); err == nil {
					w.BeforeTick(ctx, jobID, next)
				}
			}
			done, err = s.advance(ctx, engine, jobID, timelineID)
		}
		switch {
		case err == nil:
			failures = 0
			s.Hub.Publish(jobID) // only after the tick has committed
			if done {
				return
			}
		case ctx.Err() != nil:
			w.requeue(jobID)
			return
		case errors.Is(err, sim.ErrTickOverflow):
			w.finish(jobID, JobFailed, err.Error())
			return
		default:
			failures++
			slog.Error("tick failed", "job", jobID, "attempt", failures, "error", err)
			if failures >= 3 {
				w.finish(jobID, JobFailed, "a tick could not be committed; earlier ticks were kept")
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(failures) * 200 * time.Millisecond):
			}
		}
	}
}

// finish and requeue use their own context so they also work during shutdown.
func (w *Worker) finish(jobID uuid.UUID, status, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := w.Service.pool.Exec(ctx, `UPDATE jobs SET status = $2, error = $3, finished_at = now(), updated_at = now()
		WHERE id = $1 AND status = 'running'`, jobID, status, message); err != nil {
		slog.Error("finish job", "job", jobID, "error", err)
	}
}

func (w *Worker) requeue(jobID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// A shutdown is not an interruption to count against the job.
	if _, err := w.Service.pool.Exec(ctx, `UPDATE jobs SET status = 'queued', attempts = GREATEST(attempts - 1, 0), updated_at = now()
		WHERE id = $1 AND status = 'running'`, jobID); err != nil {
		slog.Error("requeue job", "job", jobID, "error", err)
	}
}

// loadEngine reads a timeline's configuration. It cannot change while a job is
// active, so it is read once per job run.
func (s *Service) loadEngine(ctx context.Context, timelineID uuid.UUID) (engine *sim.Engine, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		cfg, err := loadConfig(ctx, tx, timelineID)
		if err == nil {
			engine = sim.NewEngine(cfg)
		}
		return err
	})
	return engine, err
}

func loadConfig(ctx context.Context, q querier, timelineID uuid.UUID) (sim.Config, error) {
	var cfg sim.Config
	var params []byte
	if err := q.QueryRow(ctx, `SELECT seed, rule_params FROM timelines WHERE id = $1`, timelineID).
		Scan(&cfg.Seed, &params); err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(params, &cfg.Params); err != nil {
		return cfg, err
	}
	var err error
	if cfg.Rules, err = loadRules(ctx, q, timelineID); err != nil {
		return cfg, err
	}
	cfg.Events, err = loadTimelineEvents(ctx, q, timelineID)
	return cfg, err
}

// advance commits exactly one tick, atomically with the job's progress. It
// reports done when the job needs no further ticks.
func (s *Service) advance(ctx context.Context, engine *sim.Engine, jobID, timelineID uuid.UUID) (done bool, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		// Lock order is timeline, then job, matching cascading deletes.
		var current int64
		err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1 FOR UPDATE`, timelineID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			done = true // deleted together with the job
			return nil
		}
		if err != nil {
			return err
		}
		job, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1 FOR UPDATE`, jobID))
		if err != nil {
			return err
		}
		if job.Status != JobRunning {
			done = true
			return nil
		}
		status := JobRunning
		switch {
		case job.CancelRequested:
			status, done = JobCancelled, true
		case current >= job.TargetTick:
			status, done = JobSucceeded, true
		}
		if done {
			_, err := tx.Exec(ctx, `UPDATE jobs SET status = $2, completed_ticks = $3, finished_at = now(), updated_at = now() WHERE id = $1`,
				jobID, status, current-job.StartTick)
			return err
		}

		state, _, err := loadState(ctx, tx, timelineID, current)
		if err != nil {
			return err
		}
		next, executions, err := engine.Step(state)
		if err != nil {
			return err
		}
		if next.Tick >= job.TargetTick {
			status, done = JobSucceeded, true
		}
		batch := &pgx.Batch{}
		if err := queueSnapshot(batch, timelineID, next); err != nil {
			return err
		}
		if err := queueExecutions(batch, timelineID, executions); err != nil {
			return err
		}
		batch.Queue(`UPDATE timelines SET current_tick = $2, updated_at = now() WHERE id = $1`, timelineID, next.Tick)
		batch.Queue(`UPDATE jobs SET completed_ticks = $2, status = $3,
			finished_at = CASE WHEN $3 = 'succeeded' THEN now() END, updated_at = now() WHERE id = $1`,
			jobID, next.Tick-job.StartTick, status)
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return false, err
	}
	return done, nil
}
