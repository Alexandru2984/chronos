package jobs

import (
	"context"
	"fmt"
	"sync"
	"time"

	"chronos/backend/internal/sim"
	"chronos/backend/internal/store"
)

// Event is an SSE progress payload for a simulation job.
type Event struct {
	JobID           string          `json:"job_id"`
	TimelineID      string          `json:"timeline_id"`
	Status          string          `json:"status"`
	Tick            int64           `json:"tick"`
	TargetTick      int64           `json:"target_tick"`
	ProgressedTicks int             `json:"progressed_ticks"`
	StateHash       string          `json:"state_hash"`
	Executions      []sim.Execution `json:"executions,omitempty"`
	ErrorMessage    string          `json:"error_message,omitempty"`
	Timestamp       int64           `json:"timestamp"`
}

// Hub delivers job progress events to in-process SSE subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan Event]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan Event]struct{}{}}
}

func (h *Hub) Subscribe(jobID string) (<-chan Event, func()) {
	ch := make(chan Event, 64)
	h.mu.Lock()
	if h.subs[jobID] == nil {
		h.subs[jobID] = map[chan Event]struct{}{}
	}
	h.subs[jobID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if set := h.subs[jobID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(h.subs, jobID)
			}
		}
		h.mu.Unlock()
		close(ch)
	}
}

func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	set := h.subs[ev.JobID]
	for ch := range set {
		select {
		case ch <- ev:
		default: // slow subscriber; drop older progress frame rather than block simulation
		}
	}
	h.mu.Unlock()
}

type Manager struct {
	store       *store.Store
	hub         *Hub
	sem         chan struct{}
	maxJobTicks int64
	mu          sync.Mutex
	cancels     map[string]context.CancelFunc
}

func NewManager(st *store.Store, maxConcurrent, maxJobTicks int) *Manager {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	if maxJobTicks < 1 {
		maxJobTicks = 1000
	}
	return &Manager{
		store:       st,
		hub:         NewHub(),
		sem:         make(chan struct{}, maxConcurrent),
		maxJobTicks: int64(maxJobTicks),
		cancels:     map[string]context.CancelFunc{},
	}
}

func (m *Manager) Hub() *Hub { return m.hub }

// Submit validates and enqueues a simulation job for a timeline.
func (m *Manager) Submit(ctx context.Context, timelineID, userID string, targetTick int64) (store.Job, error) {
	tl, err := m.store.GetTimeline(ctx, timelineID)
	if err != nil {
		return store.Job{}, err
	}
	if tl.Status == "archived" {
		return store.Job{}, fmt.Errorf("%w: archived timeline cannot be simulated", store.ErrConflict)
	}
	if targetTick <= tl.CurrentTick {
		return store.Job{}, fmt.Errorf("%w: target tick must be greater than current tick %d", store.ErrInvalid, tl.CurrentTick)
	}
	if targetTick-tl.CurrentTick > m.maxJobTicks {
		return store.Job{}, fmt.Errorf("%w: job exceeds maximum length of %d ticks", store.ErrInvalid, m.maxJobTicks)
	}
	var seed int64
	if err := m.store.Pool().QueryRow(ctx, `SELECT seed FROM universes WHERE id = $1`, tl.UniverseID).Scan(&seed); err != nil {
		return store.Job{}, err
	}
	job, err := m.store.CreateJob(ctx, timelineID, userID, tl.CurrentTick, targetTick)
	if err != nil {
		return store.Job{}, err
	}
	select {
	case m.sem <- struct{}{}:
	case <-ctx.Done():
		_, _ = m.store.CancelJob(context.Background(), job.ID)
		return store.Job{}, ctx.Err()
	}
	runCtx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.mu.Unlock()
	go m.run(runCtx, job, seed, tl)
	return job, nil
}

func (m *Manager) Cancel(ctx context.Context, jobID string) (store.Job, error) {
	job, err := m.store.CancelJob(ctx, jobID)
	if err != nil {
		return store.Job{}, err
	}
	m.mu.Lock()
	if cancel := m.cancels[jobID]; cancel != nil {
		cancel()
	}
	m.mu.Unlock()
	m.hub.Publish(Event{
		JobID: job.ID, TimelineID: job.TimelineID, Status: job.Status,
		Tick: job.FromTick + int64(job.ProgressedTicks), TargetTick: job.TargetTick,
		ProgressedTicks: job.ProgressedTicks, StateHash: job.LastHash,
		Timestamp: time.Now().UnixMilli(),
	})
	return job, nil
}

func (m *Manager) run(ctx context.Context, job store.Job, seed int64, tl store.Timeline) {
	defer func() {
		<-m.sem
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()
	if err := m.store.StartJob(context.Background(), job.ID); err != nil {
		return
	}
	cfg := sim.Config{Seed: seed, Rules: tl.Rules, Events: tl.Events}
	current, err := m.store.GetTimeline(context.Background(), tl.ID)
	if err != nil {
		m.fail(job, err)
		return
	}
	// Events are immutable while an active job exists; reuse the configuration
	// loaded at submission time for deterministic execution across all ticks.
	for current.CurrentTick < job.TargetTick {
		if ctx.Err() != nil {
			m.finish(job, "cancelled", "")
			return
		}
		// Check persisted cancellation state as well as local context.
		if st, err := m.store.GetJob(context.Background(), job.ID); err != nil || st.Status != "running" {
			m.finish(job, "cancelled", "")
			return
		}
		snap, err := m.store.GetSnapshot(context.Background(), tl.ID, current.CurrentTick)
		if err != nil {
			m.fail(job, fmt.Errorf("load snapshot at tick %d: %w", current.CurrentTick, err))
			return
		}
		next, executions, err := sim.Step(snap.State, cfg)
		if err != nil {
			m.fail(job, err)
			return
		}
		hash, err := m.store.CommitTick(context.Background(), tl.ID, job.ID, current.CurrentTick, next, executions)
		if err != nil {
			m.fail(job, err)
			return
		}
		progressed := int(next.Tick - job.FromTick)
		m.hub.Publish(Event{
			JobID: job.ID, TimelineID: tl.ID, Status: "running", Tick: next.Tick,
			TargetTick: job.TargetTick, ProgressedTicks: progressed, StateHash: hash,
			Executions: executions, Timestamp: time.Now().UnixMilli(),
		})
		current.CurrentTick = next.Tick
	}
	m.finish(job, "completed", "")
}

func (m *Manager) finish(job store.Job, status, errMsg string) {
	updated, err := m.store.FinishJob(context.Background(), job.ID, status, errMsg)
	if err != nil {
		return
	}
	m.hub.Publish(Event{
		JobID: job.ID, TimelineID: job.TimelineID, Status: status,
		Tick: job.FromTick + int64(updated.ProgressedTicks), TargetTick: job.TargetTick,
		ProgressedTicks: updated.ProgressedTicks, StateHash: updated.LastHash,
		ErrorMessage: errMsg, Timestamp: time.Now().UnixMilli(),
	})
}

func (m *Manager) fail(job store.Job, err error) {
	m.finish(job, "failed", err.Error())
}
