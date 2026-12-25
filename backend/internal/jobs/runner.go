package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
	"github.com/chronos/backend/internal/repository"
	"github.com/google/uuid"
)

type ProgressEvent struct {
	Type           string                 `json:"type"` // progress, completed, cancelled, failed
	JobID          uuid.UUID              `json:"job_id"`
	TimelineID     uuid.UUID              `json:"timeline_id"`
	Status         string                 `json:"status"`
	StartTick      int64                  `json:"start_tick"`
	CurrentTick    int64                  `json:"current_tick"`
	TargetTick     int64                  `json:"target_tick"`
	StateHash      string                 `json:"state_hash,omitempty"`
	Summary        *domain.SnapshotSummary `json:"summary,omitempty"`
	ErrorMessage   string                 `json:"error_message,omitempty"`
}

// Broker fans out committed simulation job progress updates to SSE subscribers.
type Broker struct {
	mu   sync.RWMutex
	subs map[uuid.UUID]map[chan ProgressEvent]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		subs: make(map[uuid.UUID]map[chan ProgressEvent]struct{}),
	}
}

func (b *Broker) Subscribe(jobID uuid.UUID) (<-chan ProgressEvent, func()) {
	ch := make(chan ProgressEvent, 64)
	b.mu.Lock()
	if b.subs[jobID] == nil {
		b.subs[jobID] = make(map[chan ProgressEvent]struct{})
	}
	b.subs[jobID][ch] = struct{}{}
	b.mu.Unlock()

	unsub := func() {
		b.mu.Lock()
		if m, ok := b.subs[jobID]; ok {
			delete(m, ch)
			if len(m) == 0 {
				delete(b.subs, jobID)
			}
		}
		b.mu.Unlock()
	}
	return ch, unsub
}

func (b *Broker) Publish(ev ProgressEvent) {
	b.mu.RLock()
	subs := b.subs[ev.JobID]
	for ch := range subs {
		select {
		case ch <- ev:
		default:
			// Slow consumer: drop oldest intermediate frame rather than blocking simulation workers.
		}
	}
	b.mu.RUnlock()
}

// Runner executes simulation jobs on a bounded pool of Go worker goroutines.
type Runner struct {
	timelineRepo *repository.TimelineRepository
	jobRepo      *repository.JobRepository
	broker       *Broker
	workerCount  int
	queue        chan uuid.UUID

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	cancelMu     sync.Mutex
	activeCancel map[uuid.UUID]context.CancelFunc
}

func NewRunner(timelineRepo *repository.TimelineRepository, jobRepo *repository.JobRepository, workerCount int) *Runner {
	if workerCount < 1 {
		workerCount = 2
	}
	return &Runner{
		timelineRepo: timelineRepo,
		jobRepo:      jobRepo,
		broker:       NewBroker(),
		workerCount:  workerCount,
		queue:        make(chan uuid.UUID, 256),
		activeCancel: make(map[uuid.UUID]context.CancelFunc),
	}
}

func (r *Runner) Broker() *Broker {
	return r.broker
}

// Start launches the bounded worker pool and recovers any interrupted jobs from PostgreSQL.
func (r *Runner) Start(parentCtx context.Context) error {
	r.ctx, r.cancel = context.WithCancel(parentCtx)

	for i := 0; i < r.workerCount; i++ {
		r.wg.Add(1)
		go r.workerLoop(i)
	}

	recovered, err := r.jobRepo.RecoverInterruptedJobs(r.ctx)
	if err != nil {
		return fmt.Errorf("recover interrupted jobs: %w", err)
	}
	for _, job := range recovered {
		slog.Info("re-enqueuing recovered simulation job", "job_id", job.ID, "timeline_id", job.TimelineID, "current_tick", job.CurrentTick, "target_tick", job.TargetTick)
		r.Enqueue(job.ID)
	}
	return nil
}

func (r *Runner) Shutdown() {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
}

func (r *Runner) Enqueue(jobID uuid.UUID) {
	select {
	case r.queue <- jobID:
	default:
		// If queue is momentarily full, wait on shutdown-aware send in bounded goroutine?
		// Better: block until worker consumes or context cancels.
		select {
		case r.queue <- jobID:
		case <-r.ctx.Done():
		}
	}
}

func (r *Runner) SignalCancel(jobID uuid.UUID) {
	r.cancelMu.Lock()
	if fn, ok := r.activeCancel[jobID]; ok {
		fn()
	}
	r.cancelMu.Unlock()
}

func (r *Runner) workerLoop(workerID int) {
	defer r.wg.Done()
	for {
		select {
		case <-r.ctx.Done():
			return
		case jobID := <-r.queue:
			r.executeJob(jobID)
		}
	}
}

func (r *Runner) executeJob(jobID uuid.UUID) {
	job, err := r.jobRepo.MarkJobRunning(r.ctx, jobID)
	if err != nil {
		// Job may already have been cancelled while queued.
		return
	}

	jobCtx, jobCancel := context.WithCancel(r.ctx)
	r.cancelMu.Lock()
	r.activeCancel[job.ID] = jobCancel
	r.cancelMu.Unlock()
	defer func() {
		r.cancelMu.Lock()
		delete(r.activeCancel, job.ID)
		r.cancelMu.Unlock()
		jobCancel()
	}()

	tl, err := r.timelineRepo.GetTimelineByID(jobCtx, job.TimelineID)
	if err != nil {
		r.failJob(job, fmt.Sprintf("load timeline: %v", err))
		return
	}

	rules, err := r.timelineRepo.ListRulesByTimeline(jobCtx, job.TimelineID)
	if err != nil {
		r.failJob(job, fmt.Sprintf("load rules: %v", err))
		return
	}

	events, err := r.timelineRepo.ListEventsByTimeline(jobCtx, job.TimelineID)
	if err != nil {
		r.failJob(job, fmt.Sprintf("load events: %v", err))
		return
	}

	snap, err := r.timelineRepo.GetSnapshotByTick(jobCtx, job.TimelineID, tl.CurrentTick)
	if err != nil {
		r.failJob(job, fmt.Sprintf("load snapshot at tick %d: %v", tl.CurrentTick, err))
		return
	}

	currentState := snap.State
	lastCommittedTick := tl.CurrentTick

	for lastCommittedTick < job.TargetTick {
		// Check cancellation before executing next tick so last committed tick is cleanly preserved.
		if r.shouldCancel(jobCtx, job.ID) {
			if r.ctx.Err() != nil {
				// Process shutting down: leave job in running state for restart recovery!
				return
			}
			cancelledJob, _ := r.jobRepo.MarkJobCancelled(context.Background(), job.ID, lastCommittedTick)
			r.broker.Publish(ProgressEvent{
				Type:        "cancelled",
				JobID:       cancelledJob.ID,
				TimelineID:  cancelledJob.TimelineID,
				Status:      "cancelled",
				StartTick:   cancelledJob.StartTick,
				CurrentTick: lastCommittedTick,
				TargetTick:  cancelledJob.TargetTick,
			})
			return
		}

		tickOut, err := engine.ExecuteTick(engine.TickInput{
			PreviousState: currentState,
			Config:        tl.Config,
			Rules:         rules,
			Events:        events,
		})
		if err != nil {
			r.failJob(job, fmt.Sprintf("tick %d engine error: %v", lastCommittedTick+1, err))
			return
		}

		// Persist committed tick transactionally.
		committedSnap, err := r.timelineRepo.CommitTick(context.Background(), job.TimelineID, &job.ID, tickOut)
		if err != nil {
			r.failJob(job, fmt.Sprintf("commit tick %d: %v", tickOut.State.Tick, err))
			return
		}

		currentState = committedSnap.State
		lastCommittedTick = committedSnap.Tick

		// Publish committed progress notification (Step 10 of tick execution order).
		sumCopy := committedSnap.Summary
		r.broker.Publish(ProgressEvent{
			Type:        "progress",
			JobID:       job.ID,
			TimelineID:  job.TimelineID,
			Status:      "running",
			StartTick:   job.StartTick,
			CurrentTick: lastCommittedTick,
			TargetTick:  job.TargetTick,
			StateHash:   committedSnap.StateHash,
			Summary:     &sumCopy,
		})
	}

	completedJob, err := r.jobRepo.CompleteJob(context.Background(), job.ID, lastCommittedTick)
	if err != nil {
		slog.Error("failed to mark job completed", "job_id", job.ID, "err", err)
		return
	}
	r.broker.Publish(ProgressEvent{
		Type:        "completed",
		JobID:       completedJob.ID,
		TimelineID:  completedJob.TimelineID,
		Status:      "completed",
		StartTick:   completedJob.StartTick,
		CurrentTick: lastCommittedTick,
		TargetTick:  completedJob.TargetTick,
	})
}

func (r *Runner) shouldCancel(jobCtx context.Context, jobID uuid.UUID) bool {
	if jobCtx.Err() != nil {
		return true
	}
	cancelReq, err := r.jobRepo.IsCancelRequested(context.Background(), jobID)
	return err == nil && cancelReq
}

func (r *Runner) failJob(job domain.SimulationJob, msg string) {
	failed, _ := r.jobRepo.FailJob(context.Background(), job.ID, msg)
	r.broker.Publish(ProgressEvent{
		Type:         "failed",
		JobID:        job.ID,
		TimelineID:   job.TimelineID,
		Status:       "failed",
		StartTick:    job.StartTick,
		CurrentTick:  failed.CurrentTick,
		TargetTick:   job.TargetTick,
		ErrorMessage: msg,
	})
}
