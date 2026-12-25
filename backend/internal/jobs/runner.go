package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"
)

// ProgressEvent is broadcast to Server-Sent Events subscribers whenever a job progresses or finishes.
type ProgressEvent struct {
	EventType string               `json:"event_type"` // "progress" | "completed" | "cancelled" | "failed"
	Job       domain.SimulationJob `json:"job"`
	StateHash string               `json:"state_hash,omitempty"`
}

// Runner coordinates bounded Go worker concurrency, per-timeline mutual exclusion,
// job cancellation, restart recovery, and real-time SSE progress broadcasting.
type Runner struct {
	store       store.Store
	numWorkers  int
	maxJobTicks int64
	tickDelay   time.Duration

	queue chan string

	mu            sync.Mutex
	timelineLocks map[string]*sync.Mutex
	jobCancels    map[string]context.CancelFunc
	subscribers   map[string]map[chan ProgressEvent]struct{}

	wg         sync.WaitGroup
	rootCancel context.CancelFunc
}

// NewRunner constructs a bounded simulation job runner.
func NewRunner(st store.Store, numWorkers int, maxJobTicks int64, tickDelay time.Duration) *Runner {
	if numWorkers < 1 {
		numWorkers = 1
	}
	if maxJobTicks < 1 {
		maxJobTicks = 1000
	}
	return &Runner{
		store:         st,
		numWorkers:    numWorkers,
		maxJobTicks:   maxJobTicks,
		tickDelay:     tickDelay,
		queue:         make(chan string, 1024),
		timelineLocks: make(map[string]*sync.Mutex),
		jobCancels:    make(map[string]context.CancelFunc),
		subscribers:   make(map[string]map[chan ProgressEvent]struct{}),
	}
}

// MaxJobTicks returns the configured per-job tick limit.
func (r *Runner) MaxJobTicks() int64 {
	return r.maxJobTicks
}

// Start launches the fixed worker goroutine pool and recovers any incomplete jobs after restart.
func (r *Runner) Start(parentCtx context.Context) error {
	ctx, cancel := context.WithCancel(parentCtx)
	r.rootCancel = cancel

	for i := 0; i < r.numWorkers; i++ {
		r.wg.Add(1)
		go r.workerLoop(ctx)
	}

	recovered, err := r.store.RecoverIncompleteJobs(ctx)
	if err != nil {
		return fmt.Errorf("recover incomplete simulation jobs: %w", err)
	}
	for _, j := range recovered {
		r.enqueueID(j.ID)
	}
	return nil
}

// Stop signals all worker goroutines to stop cleanly and waits for in-flight tick commits to finish.
func (r *Runner) Stop() {
	if r.rootCancel != nil {
		r.rootCancel()
	}
	r.wg.Wait()
}

// SubmitAsync validates tick bounds, persists a queued SimulationJob, and dispatches it to the worker pool.
func (r *Runner) SubmitAsync(ctx context.Context, timelineID, userID string, ticks int64) (domain.SimulationJob, error) {
	if ticks < 1 || ticks > r.maxJobTicks {
		return domain.SimulationJob{}, fmt.Errorf("%w: ticks must be between 1 and %d", store.ErrValidation, r.maxJobTicks)
	}
	job, err := r.store.CreateSimulationJob(ctx, timelineID, userID, ticks)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	r.enqueueID(job.ID)
	return job, nil
}

// SubmitSync runs a bounded simulation job synchronously on the caller's request (useful for single-tick stepping)
// while respecting the exact same per-timeline locks, transactional commits, and execution limits.
func (r *Runner) SubmitSync(ctx context.Context, timelineID, userID string, ticks int64) (domain.SimulationJob, error) {
	if ticks < 1 || ticks > r.maxJobTicks {
		return domain.SimulationJob{}, fmt.Errorf("%w: ticks must be between 1 and %d", store.ErrValidation, r.maxJobTicks)
	}
	job, err := r.store.CreateSimulationJob(ctx, timelineID, userID, ticks)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	r.executeJob(ctx, job.ID)
	return r.store.GetSimulationJobInternal(ctx, job.ID)
}

// Cancel marks a job cancelled in the store and cancels its active worker context if currently executing.
func (r *Runner) Cancel(ctx context.Context, jobID, userID string) (domain.SimulationJob, error) {
	job, err := r.store.RequestCancelJob(ctx, jobID, userID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	r.mu.Lock()
	cancelFn, ok := r.jobCancels[jobID]
	r.mu.Unlock()
	if ok && cancelFn != nil {
		cancelFn()
	}
	r.publish(ProgressEvent{
		EventType: "cancelled",
		Job:       job,
	})
	return job, nil
}

// Subscribe registers a buffered channel to receive live SSE progress events for jobID.
func (r *Runner) Subscribe(jobID string) (chan ProgressEvent, func()) {
	ch := make(chan ProgressEvent, 64)
	r.mu.Lock()
	if r.subscribers[jobID] == nil {
		r.subscribers[jobID] = make(map[chan ProgressEvent]struct{})
	}
	r.subscribers[jobID][ch] = struct{}{}
	r.mu.Unlock()

	unsubscribe := func() {
		r.mu.Lock()
		if subs, ok := r.subscribers[jobID]; ok {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(r.subscribers, jobID)
			}
		}
		r.mu.Unlock()
	}
	return ch, unsubscribe
}

func (r *Runner) publish(ev ProgressEvent) {
	r.mu.Lock()
	subsMap := r.subscribers[ev.Job.ID]
	targets := make([]chan ProgressEvent, 0, len(subsMap))
	for ch := range subsMap {
		targets = append(targets, ch)
	}
	r.mu.Unlock()

	for _, ch := range targets {
		select {
		case ch <- ev:
		default:
			// Drop intermediate progress frame if slow consumer buffer is full; terminal state is re-queried or delivered.
		}
	}
}

func (r *Runner) enqueueID(jobID string) {
	select {
	case r.queue <- jobID:
	default:
		// Fallback goroutine only if 1024-job queue buffer is momentarily full, blocking until a worker drains a slot.
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.queue <- jobID
		}()
	}
}

func (r *Runner) timelineMutex(timelineID string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	mtx, ok := r.timelineLocks[timelineID]
	if !ok {
		mtx = &sync.Mutex{}
		r.timelineLocks[timelineID] = mtx
	}
	return mtx
}

func (r *Runner) workerLoop(ctx context.Context) {
	defer r.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case jobID := <-r.queue:
			r.executeJob(ctx, jobID)
		}
	}
}

func (r *Runner) executeJob(parentCtx context.Context, jobID string) {
	jobCtx, jobCancel := context.WithCancel(parentCtx)
	r.mu.Lock()
	r.jobCancels[jobID] = jobCancel
	r.mu.Unlock()
	defer func() {
		jobCancel()
		r.mu.Lock()
		delete(r.jobCancels, jobID)
		r.mu.Unlock()
	}()

	job, err := r.store.GetSimulationJobInternal(parentCtx, jobID)
	if err != nil || (job.Status != "queued" && job.Status != "running") {
		return
	}

	tlMtx := r.timelineMutex(job.TimelineID)
	tlMtx.Lock()
	defer tlMtx.Unlock()

	job, err = r.store.MarkJobRunning(parentCtx, jobID)
	if err != nil {
		if errors.Is(err, store.ErrJobCancelled) {
			r.publish(ProgressEvent{EventType: "cancelled", Job: job})
		}
		return
	}
	r.publish(ProgressEvent{EventType: "progress", Job: job})

	tl, latestSnap, events, err := r.store.LoadWorkerTimelineContext(parentCtx, job.TimelineID)
	if err != nil {
		failedJob, _ := r.store.MarkJobTerminal(context.Background(), jobID, "failed", err.Error())
		r.publish(ProgressEvent{EventType: "failed", Job: failedJob})
		return
	}

	curState := latestSnap.State
	for curState.Tick < job.TargetTick {
		select {
		case <-jobCtx.Done():
			// If parent server context is shutting down (not user cancel), leave job in running/queued so Restart Recovery resumes it!
			if parentCtx.Err() != nil {
				return
			}
			curJob, _ := r.store.GetSimulationJobInternal(context.Background(), jobID)
			if curJob.Status != "cancelled" {
				curJob, _ = r.store.MarkJobTerminal(context.Background(), jobID, "cancelled", "")
			}
			r.publish(ProgressEvent{EventType: "cancelled", Job: curJob})
			return
		default:
		}

		if r.tickDelay > 0 {
			timer := time.NewTimer(r.tickDelay)
			select {
			case <-jobCtx.Done():
				timer.Stop()
				if parentCtx.Err() != nil {
					return
				}
				curJob, _ := r.store.GetSimulationJobInternal(context.Background(), jobID)
				r.publish(ProgressEvent{EventType: "cancelled", Job: curJob})
				return
			case <-timer.C:
			}
		}

		stepRes, err := engine.StepTick(curState, tl.Rules, events)
		if err != nil {
			failedJob, _ := r.store.MarkJobTerminal(context.Background(), jobID, "failed", err.Error())
			r.publish(ProgressEvent{EventType: "failed", Job: failedJob})
			return
		}

		updatedJob, err := r.store.CommitSimulationTick(parentCtx, store.CommitTickInput{
			JobID:      jobID,
			TimelineID: tl.ID,
			Tick:       stepRes.State.Tick,
			State:      stepRes.State,
			StateJSON:  stepRes.CanonicalBytes,
			StateHash:  stepRes.StateHash,
			Executions: stepRes.Executions,
		})
		if err != nil {
			if errors.Is(err, store.ErrJobCancelled) {
				r.publish(ProgressEvent{EventType: "cancelled", Job: updatedJob})
				return
			}
			if parentCtx.Err() != nil {
				return
			}
			failedJob, _ := r.store.MarkJobTerminal(context.Background(), jobID, "failed", err.Error())
			r.publish(ProgressEvent{EventType: "failed", Job: failedJob})
			return
		}

		// Update local in-memory event status mirror so one-time conditional events remain marked executed across ticks.
		if len(stepRes.Executions) > 0 {
			for _, ex := range stepRes.Executions {
				for i := range events {
					if events[i].ID == ex.EventID {
						tCopy := ex.ExecutedTick
						events[i].Status = "executed"
						events[i].ExecutedTick = &tCopy
					}
				}
			}
		}

		curState = stepRes.State
		r.publish(ProgressEvent{
			EventType: "progress",
			Job:       updatedJob,
			StateHash: stepRes.StateHash,
		})
	}

	doneJob, err := r.store.MarkJobTerminal(context.Background(), jobID, "completed", "")
	if err == nil {
		r.publish(ProgressEvent{
			EventType: "completed",
			Job:       doneJob,
		})
	}
}
