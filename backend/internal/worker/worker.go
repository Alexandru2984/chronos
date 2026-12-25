package worker

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/simulation"
	"github.com/chronos-lab/chronos/backend/internal/store"
)

type ProgressEvent struct {
	JobID          string `json:"job_id"`
	TimelineID     string `json:"timeline_id"`
	Status         string `json:"status"`
	CompletedTicks int    `json:"completed_ticks"`
	TotalTicks     int    `json:"total_ticks"`
	CurrentTick    int64  `json:"current_tick"`
	Error          string `json:"error,omitempty"`
}

type Manager struct {
	store       *store.Store
	engine      *simulation.Engine
	maxTicks    int
	workers     int
	jobsCh      chan string
	cancelMu    sync.Mutex
	cancels     map[string]context.CancelFunc
	subsMu      sync.RWMutex
	subs        map[string]map[chan ProgressEvent]struct{}
	wg          sync.WaitGroup
}

func NewManager(st *store.Store, maxTicks, workers int) *Manager {
	if workers <= 0 { workers = 4 }
	if maxTicks <= 0 { maxTicks = 1000 }
	return &Manager{
		store: st, engine: simulation.NewEngine(), maxTicks: maxTicks, workers: workers,
		jobsCh: make(chan string, 256),
		cancels: map[string]context.CancelFunc{},
		subs: map[string]map[chan ProgressEvent]struct{}{},
	}
}

func (m *Manager) Start(ctx context.Context) {
	for i := 0; i < m.workers; i++ {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case jobID, ok := <-m.jobsCh:
					if !ok { return }
					m.runJob(ctx, jobID)
				}
			}
		}()
	}
	// recover interrupted jobs on startup
	m.recover(ctx)
}

func (m *Manager) recover(ctx context.Context) {
	rows, err := m.store.Pool.Query(ctx, `SELECT id FROM jobs WHERE status IN ('queued','running') ORDER BY created_at ASC`)
	if err != nil { log.Printf("recover jobs: %v", err); return }
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil { ids = append(ids, id) }
	}
	for _, id := range ids {
		// mark running jobs as queued again (they were interrupted)
		_ = m.store.UpdateJobStatus(ctx, id, "queued", 0, "")
		m.Enqueue(id)
	}
}

func (m *Manager) Enqueue(jobID string) {
	select {
	case m.jobsCh <- jobID:
	default:
		// queue full; will be picked up by recovery-like mechanism? try goroutine
		go func() { m.jobsCh <- jobID }()
	}
}

func (m *Manager) Subscribe(jobID string) chan ProgressEvent {
	ch := make(chan ProgressEvent, 16)
	m.subsMu.Lock()
	if m.subs[jobID] == nil { m.subs[jobID] = map[chan ProgressEvent]struct{}{} }
	m.subs[jobID][ch] = struct{}{}
	m.subsMu.Unlock()
	return ch
}

func (m *Manager) Unsubscribe(jobID string, ch chan ProgressEvent) {
	m.subsMu.Lock()
	if subs, ok := m.subs[jobID]; ok {
		delete(subs, ch)
		if len(subs) == 0 { delete(m.subs, jobID) }
	}
	m.subsMu.Unlock()
	close(ch)
}

func (m *Manager) publish(evt ProgressEvent) {
	m.subsMu.RLock()
	subs := m.subs[evt.JobID]
	for ch := range subs {
		select { case ch <- evt: default: }
	}
	m.subsMu.RUnlock()
}

func (m *Manager) Cancel(jobID string) {
	m.cancelMu.Lock()
	if cancel, ok := m.cancels[jobID]; ok { cancel() }
	m.cancelMu.Unlock()
}

func (m *Manager) runJob(parent context.Context, jobID string) {
	job, err := m.store.GetJob(parent, jobID)
	if err != nil { log.Printf("load job %s: %v", jobID, err); return }
	if job.Status == "canceled" || job.Status == "completed" || job.Status == "failed" { return }

	ctx, cancel := context.WithCancel(parent)
	m.cancelMu.Lock(); m.cancels[jobID] = cancel; m.cancelMu.Unlock()
	defer func() {
		cancel()
		m.cancelMu.Lock(); delete(m.cancels, jobID); m.cancelMu.Unlock()
	}()

	if err := m.store.UpdateJobStatus(ctx, jobID, "running", job.CompletedTicks, ""); err != nil {
		log.Printf("update job running: %v", err)
	}
	job.Status = "running"
	m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "running", CompletedTicks: job.CompletedTicks, TotalTicks: job.TotalTicks, CurrentTick: 0})

	// Load timeline
	tl, err := m.store.GetTimeline(ctx, job.TimelineID)
	if err != nil { m.fail(jobID, job, 0, err.Error()); return }

	// load rules
	var rules simulation.Rules
	var condRules []simulation.ConditionalRule
	if len(tl.Rules) > 0 {
		var wrapper struct {
			Base        simulation.Rules            `json:"base"`
			Conditional []simulation.ConditionalRule `json:"conditional"`
		}
		if err := json.Unmarshal(tl.Rules, &wrapper); err == nil {
			rules = wrapper.Base
			condRules = wrapper.Conditional
		} else {
			// maybe it's just base rules
			if err2 := json.Unmarshal(tl.Rules, &rules); err2 != nil {
				rules = simulation.DefaultRules()
			}
		}
	} else {
		rules = simulation.DefaultRules()
	}
	// fill defaults if zero-value
	if rules.MaterialsProdDivPop == 0 && rules.FoodProdPerPop == 0 && rules.EnergyProdPerPop == 0 {
		rules = simulation.DefaultRules()
	}

	currentTick := tl.CurrentTick
	completed := 0
	for i := 0; i < job.TotalTicks; i++ {
		select {
		case <-ctx.Done():
			_ = m.store.UpdateJobStatus(context.Background(), jobID, "canceled", completed, "canceled")
			m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "canceled", CompletedTicks: completed, TotalTicks: job.TotalTicks, CurrentTick: currentTick})
			return
		default:
		}
		// check job status in DB for cancellation
		cur, err := m.store.GetJob(ctx, jobID)
		if err == nil && cur.Status == "canceled" {
			m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "canceled", CompletedTicks: completed, TotalTicks: job.TotalTicks, CurrentTick: currentTick})
			return
		}

		// load latest snapshot
		snap, err := m.store.GetSnapshot(ctx, job.TimelineID, currentTick)
		if err != nil { m.fail(jobID, job, completed, "load snapshot: "+err.Error()); return }
		var state simulation.State
		if err := json.Unmarshal(snap.State, &state); err != nil { m.fail(jobID, job, completed, "decode state: "+err.Error()); return }

		// load events
		dbEvents, err := m.store.ListEvents(ctx, job.TimelineID)
		if err != nil { m.fail(jobID, job, completed, "load events: "+err.Error()); return }
		simEvents := make([]simulation.Event, 0, len(dbEvents))
		for _, de := range dbEvents {
			se, err := dbEventToSim(de)
			if err != nil { m.fail(jobID, job, completed, "event decode: "+err.Error()); return }
			simEvents = append(simEvents, se)
		}

		res, nextEvents, err := m.engine.StepWithConditionalRules(state, rules, condRules, simEvents)
		if err != nil { m.fail(jobID, job, completed, "simulation: "+err.Error()); return }

		stateJSON, err := json.Marshal(res.State)
		if err != nil { m.fail(jobID, job, completed, "marshal state: "+err.Error()); return }
		hash, err := res.State.Hash()
		if err != nil { m.fail(jobID, job, completed, "hash state: "+err.Error()); return }

		// map next events back to store events for status update
		storeEvents := make([]store.Event, 0, len(nextEvents))
		for _, ne := range nextEvents {
			status := string(ne.Status)
			storeEvents = append(storeEvents, store.Event{ID: ne.ID, TimelineID: job.TimelineID, Status: status})
		}

		if err := m.store.ApplyTick(ctx, job.TimelineID, res.State.Tick, stateJSON, hash, res.ExecutedEvents, storeEvents); err != nil {
			m.fail(jobID, job, completed, "persist tick: "+err.Error()); return
		}
		currentTick = res.State.Tick
		completed++
		_ = m.store.UpdateJobStatus(ctx, jobID, "running", completed, "")
		m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "running", CompletedTicks: completed, TotalTicks: job.TotalTicks, CurrentTick: currentTick})
		// small yield to allow cancellation responsiveness
		time.Sleep(0)
	}

	_ = m.store.UpdateJobStatus(context.Background(), jobID, "completed", completed, "")
	m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "completed", CompletedTicks: completed, TotalTicks: job.TotalTicks, CurrentTick: currentTick})
}

func (m *Manager) fail(jobID string, job store.Job, completed int, msg string) {
	log.Printf("job %s failed: %s", jobID, msg)
	_ = m.store.UpdateJobStatus(context.Background(), jobID, "failed", completed, msg)
	m.publish(ProgressEvent{JobID: jobID, TimelineID: job.TimelineID, Status: "failed", CompletedTicks: completed, TotalTicks: job.TotalTicks, Error: msg})
}

func dbEventToSim(de store.Event) (simulation.Event, error) {
	se := simulation.Event{
		ID: de.ID, Name: de.Name, Description: de.Description,
		Kind: simulation.EventKind(de.Kind), Status: simulation.EventStatus(de.Status),
		Priority: de.Priority, OneTime: de.OneTime,
	}
	if de.TriggerTick != nil { se.Tick = *de.TriggerTick }
	if len(de.Condition) > 0 && string(de.Condition) != "null" {
		var c simulation.Condition
		if err := json.Unmarshal(de.Condition, &c); err != nil { return se, err }
		se.Condition = &c
	}
	if len(de.Effects) > 0 {
		if err := json.Unmarshal(de.Effects, &se.Effects); err != nil { return se, err }
	}
	return se, nil
}
