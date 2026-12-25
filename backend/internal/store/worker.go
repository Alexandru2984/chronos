package store

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"chronos/internal/sim"
)

// ProgressEvent is published after each committed tick.
type ProgressEvent struct {
	JobID          string `json:"job_id"`
	TimelineID     string `json:"timeline_id"`
	Status         string `json:"status"`
	CompletedTicks int64  `json:"completed_ticks"`
	RequestedTicks int64  `json:"requested_ticks"`
	CurrentTick    int64  `json:"current_tick"`
	Error          string `json:"error,omitempty"`
}

// Hub fans out job progress to SSE subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan ProgressEvent]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[string]map[chan ProgressEvent]struct{}{}} }

func (h *Hub) Subscribe(jobID string) (<-chan ProgressEvent, func()) {
	ch := make(chan ProgressEvent, 64)
	h.mu.Lock()
	if h.subs[jobID] == nil {
		h.subs[jobID] = map[chan ProgressEvent]struct{}{}
	}
	h.subs[jobID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[jobID], ch)
		h.mu.Unlock()
	}
}

func (h *Hub) Publish(ev ProgressEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[ev.JobID] {
		select {
		case ch <- ev:
		default: // slow subscriber: drop, they can poll
		}
	}
}

// Worker runs bounded simulation jobs.
type Worker struct {
	Store *Store
	Hub   *Hub
}

func (w *Worker) Start(ctx context.Context, n int) {
	for i := 0; i < n; i++ {
		go w.loop(ctx)
	}
}

func (w *Worker) loop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, ok := w.Store.ClaimJob(ctx)
		if !ok {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		w.run(ctx, job)
	}
}

func (w *Worker) run(ctx context.Context, job Job) {
	log.Printf("job %s started timeline %s ticks %d", job.ID, job.TimelineID, job.RequestedTicks)

	timeline, err := w.Store.TimelineByID(ctx, job.TimelineID)
	if err != nil {
		w.fail(ctx, job, fmt.Sprintf("load timeline: %v", err))
		return
	}
	if timeline.Status == "archived" {
		w.fail(ctx, job, "timeline is archived")
		return
	}
	events, err := w.Store.ListEvents(ctx, job.TimelineID)
	if err != nil {
		w.fail(ctx, job, fmt.Sprintf("load events: %v", err))
		return
	}
	executed, err := w.Store.ExecutedSet(ctx, job.TimelineID)
	if err != nil {
		w.fail(ctx, job, fmt.Sprintf("load executions: %v", err))
		return
	}
	// Resume from last committed snapshot (restart/retry safe).
	snap, err := w.Store.LatestSnapshot(ctx, job.TimelineID)
	if err != nil {
		w.fail(ctx, job, fmt.Sprintf("load snapshot: %v", err))
		return
	}
	state := snap.State
	remaining := job.RequestedTicks - job.CompletedTicks
	if remaining < 0 {
		remaining = 0
	}
	for i := int64(0); i < remaining; i++ {
		if cancelReq, _ := w.Store.CancelRequested(ctx, job.ID); cancelReq {
			_ = w.Store.FinishJob(ctx, job.ID, "cancelled", "")
			w.Hub.Publish(ProgressEvent{JobID: job.ID, TimelineID: job.TimelineID, Status: "cancelled",
				CompletedTicks: job.CompletedTicks, RequestedTicks: job.RequestedTicks, CurrentTick: state.Tick})
			log.Printf("job %s cancelled at tick %d", job.ID, state.Tick)
			return
		}
		next, fired, err := sim.Step(state, timeline.Rules, events, executed)
		if err != nil {
			w.fail(ctx, job, fmt.Sprintf("simulation error at tick %d: %v", state.Tick+1, err))
			return
		}
		for _, id := range fired {
			executed[id] = true
		}
		job.CompletedTicks++
		if err := w.Store.CommitTick(ctx, job.ID, job.TimelineID, next, fired, job.CompletedTicks); err != nil {
			// Idempotent commit: if snapshot already exists (retry), continue.
			w.fail(ctx, job, fmt.Sprintf("persist tick %d: %v", next.Tick, err))
			return
		}
		state = next
		w.Hub.Publish(ProgressEvent{JobID: job.ID, TimelineID: job.TimelineID, Status: "running",
			CompletedTicks: job.CompletedTicks, RequestedTicks: job.RequestedTicks, CurrentTick: state.Tick})
	}
	_ = w.Store.FinishJob(ctx, job.ID, "completed", "")
	w.Hub.Publish(ProgressEvent{JobID: job.ID, TimelineID: job.TimelineID, Status: "completed",
		CompletedTicks: job.CompletedTicks, RequestedTicks: job.RequestedTicks, CurrentTick: state.Tick})
	log.Printf("job %s completed at tick %d", job.ID, state.Tick)
}

func (w *Worker) fail(ctx context.Context, job Job, msg string) {
	_ = w.Store.FinishJob(ctx, job.ID, "failed", msg)
	w.Hub.Publish(ProgressEvent{JobID: job.ID, TimelineID: job.TimelineID, Status: "failed",
		CompletedTicks: job.CompletedTicks, RequestedTicks: job.RequestedTicks, Error: msg})
	log.Printf("job %s failed: %s", job.ID, msg)
}

// Recover resets interrupted jobs to queued on startup.
func (w *Worker) Recover(ctx context.Context) {
	if err := w.Store.RecoverJobs(ctx); err != nil {
		log.Printf("job recovery failed: %v", err)
	}
}
