// Package jobs runs bounded-concurrency asynchronous simulation jobs and recovers them after restart.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"chronos/internal/config"
	"chronos/internal/engine"
	"chronos/internal/store"
)

// MaxTotalTick bounds the absolute tick reachable by a timeline.
const MaxTotalTick int64 = 1_000_000

// Manager owns the bounded worker pool and job execution lifecycle.
type Manager struct {
	store  *store.Store
	cfg    config.Config
	queue  chan uuid.UUID
	broker *Broker
	log    *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewManager creates a job manager. Call Start to launch workers.
func NewManager(st *store.Store, cfg config.Config, broker *Broker, log *slog.Logger) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		store: st, cfg: cfg, queue: make(chan uuid.UUID, 256), broker: broker, log: log,
		ctx: ctx, cancel: cancel,
	}
}

// Start recovers interrupted jobs and starts the bounded worker pool and queue poller.
func (m *Manager) Start(ctx context.Context) error {
	n, err := m.store.InterruptRunningJobs(ctx)
	if err != nil {
		return fmt.Errorf("recover interrupted jobs: %w", err)
	}
	if n > 0 {
		m.log.Warn("marked interrupted jobs after restart", "count", n)
	}
	workers := m.cfg.Workers
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			for {
				select {
				case <-m.ctx.Done():
					return
				case jobID := <-m.queue:
					m.safeRun(jobID)
				}
			}
		}()
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
				scanCtx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
				ids, err := m.store.ListQueuedJobIDs(scanCtx, 100)
				cancel()
				if err != nil {
					if m.ctx.Err() == nil {
						m.log.Error("scan queued jobs failed", "error", err)
					}
					continue
				}
				for _, id := range ids {
					m.Notify(id)
				}
			}
		}
	}()
	// Initial scan.
	ids, err := m.store.ListQueuedJobIDs(ctx, 100)
	if err != nil {
		return err
	}
	for _, id := range ids {
		m.Notify(id)
	}
	return nil
}

// Notify enqueues a job ID without blocking.
func (m *Manager) Notify(jobID uuid.UUID) {
	select {
	case m.queue <- jobID:
	default:
	}
}

// Stop cancels workers; running jobs are marked interrupted by their workers.
func (m *Manager) Stop() {
	m.cancel()
	m.wg.Wait()
}

func (m *Manager) safeRun(jobID uuid.UUID) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("job worker panic", "job_id", jobID, "panic", p)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if job, err := m.store.FinishJob(ctx, jobID, "failed", "internal error"); err == nil {
				m.broker.Publish(job)
			}
		}
	}()
	if _, err := m.runJob(m.ctx, jobID); err != nil && !errors.Is(err, store.ErrNotFound) && m.ctx.Err() == nil {
		m.log.Error("job execution error", "job_id", jobID, "error", err)
	}
}

// ProcessSync runs a job in the calling goroutine and returns its final state.
func (m *Manager) ProcessSync(ctx context.Context, jobID uuid.UUID) (store.Job, error) {
	return m.runJob(ctx, jobID)
}

func (m *Manager) runJob(ctx context.Context, jobID uuid.UUID) (store.Job, error) {
	job, claimed, err := m.store.ClaimJob(ctx, jobID)
	if err != nil {
		return store.Job{}, err
	}
	if !claimed {
		return m.store.GetJob(ctx, jobID)
	}
	m.broker.Publish(job)

	timeline, err := m.store.GetTimeline(ctx, job.TimelineID)
	if err != nil {
		return m.failJob(jobID, fmt.Sprintf("load timeline: %v", err))
	}
	evRows, err := m.store.ListEvents(ctx, job.TimelineID)
	if err != nil {
		return m.failJob(jobID, fmt.Sprintf("load events: %v", err))
	}
	execs, err := m.store.ListExecutions(ctx, job.TimelineID)
	if err != nil {
		return m.failJob(jobID, fmt.Sprintf("load executions: %v", err))
	}
	snap, err := m.store.GetSnapshot(ctx, job.TimelineID, timeline.CurrentTick)
	if err != nil || snap.State == nil {
		return m.failJob(jobID, fmt.Sprintf("load snapshot at tick %d: %v", timeline.CurrentTick, err))
	}

	events := make([]engine.Event, 0, len(evRows))
	eventIDs := make(map[string]uuid.UUID, len(evRows))
	eventByID := make(map[string]engine.Event, len(evRows))
	for _, row := range evRows {
		events = append(events, row.Event)
		eventIDs[row.Event.ID] = row.ID
		eventByID[row.Event.ID] = row.Event
	}
	tracker := engine.NewTracker()
	for _, ex := range execs {
		ev, ok := eventByID[ex.EventStableID]
		if !ok {
			continue
		}
		tracker.Mark(ex.EventStableID, ex.Tick, ev.IsOneTime())
	}
	cfg := engine.Config{Rules: timeline.Config, Events: events}
	if err := engine.ValidateConfig(cfg); err != nil {
		return m.failJob(jobID, fmt.Sprintf("invalid simulation configuration: %v", err))
	}
	state := *snap.State
	if state.Tick != timeline.CurrentTick {
		return m.failJob(jobID, "snapshot tick does not match timeline current tick")
	}

	for i := 0; i < job.TicksRequested; i++ {
		if ctx.Err() != nil {
			finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			final, ferr := m.store.FinishJob(finishCtx, jobID, "interrupted", "server shutting down; last committed tick preserved")
			if ferr == nil {
				m.broker.Publish(final)
			}
			return final, nil
		}
		cancelRequested, status, err := m.store.JobCancelRequested(ctx, jobID)
		if err != nil {
			if ctx.Err() != nil {
				continue
			}
			return m.failJob(jobID, fmt.Sprintf("check job status: %v", err))
		}
		if cancelRequested || status == "cancelled" {
			return m.finishAndPublish(ctx, jobID, "cancelled", "cancelled by user")
		}
		if status != "running" {
			return m.store.GetJob(ctx, jobID)
		}

		next, executed, err := engine.AdvanceTick(state, cfg, tracker)
		if err != nil {
			return m.failJob(jobID, err.Error())
		}
		hash, err := engine.HashState(next)
		if err != nil {
			return m.failJob(jobID, err.Error())
		}
		commitErr := m.store.CommitTick(ctx, store.TickCommit{
			JobID: jobID, TimelineID: job.TimelineID, PreviousTick: state.Tick,
			NewState: next, NewHash: hash, Executions: executed, EventIDs: eventIDs,
		})
		if commitErr != nil {
			if errors.Is(commitErr, store.ErrJobCancelled) {
				return m.finishAndPublish(ctx, jobID, "cancelled", "cancelled by user")
			}
			if errors.Is(commitErr, store.ErrJobInactive) {
				return m.store.GetJob(ctx, jobID)
			}
			if ctx.Err() != nil {
				finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				final, ferr := m.store.FinishJob(finishCtx, jobID, "interrupted", "server shutting down; last committed tick preserved")
				if ferr == nil {
					m.broker.Publish(final)
				}
				return final, nil
			}
			return m.failJob(jobID, fmt.Sprintf("commit tick %d: %v", next.Tick, commitErr))
		}
		state = next
		updated, err := m.store.GetJob(ctx, jobID)
		if err == nil {
			m.broker.Publish(updated)
		}
	}
	return m.finishAndPublish(ctx, jobID, "completed", "")
}

func (m *Manager) finishAndPublish(ctx context.Context, jobID uuid.UUID, status, msg string) (store.Job, error) {
	finishCtx := ctx
	if finishCtx.Err() != nil {
		var cancel context.CancelFunc
		finishCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	final, err := m.store.FinishJob(finishCtx, jobID, status, msg)
	if err != nil {
		return store.Job{}, err
	}
	m.broker.Publish(final)
	return final, nil
}

func (m *Manager) failJob(jobID uuid.UUID, msg string) (store.Job, error) {
	final, err := m.finishAndPublish(context.Background(), jobID, "failed", msg)
	if err != nil {
		return store.Job{}, err
	}
	return final, nil
}
