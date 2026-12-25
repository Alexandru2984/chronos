package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/google/uuid"
)

type JobEvent struct {
	Type           string               `json:"type"` // "progress", "completed", "cancelled", "failed"
	JobID          uuid.UUID            `json:"job_id"`
	TimelineID     uuid.UUID            `json:"timeline_id"`
	Status         string               `json:"status"`
	CompletedTicks int64                `json:"completed_ticks"`
	TargetTicks    int64                `json:"target_ticks"`
	CurrentTick    int64                `json:"current_tick"`
	StateHash      string               `json:"state_hash,omitempty"`
	Summary        *sim.SnapshotSummary `json:"summary,omitempty"`
	ErrorMessage   *string              `json:"error_message,omitempty"`
}

type Runner struct {
	store       *store.Store
	workerCount int
	notifyCh    chan struct{}

	mu          sync.RWMutex
	subscribers map[uuid.UUID]map[chan JobEvent]struct{}
	wg          sync.WaitGroup
}

func NewRunner(st *store.Store, workerCount int) *Runner {
	if workerCount < 1 {
		workerCount = 2
	}
	return &Runner{
		store:       st,
		workerCount: workerCount,
		notifyCh:    make(chan struct{}, 64),
		subscribers: make(map[uuid.UUID]map[chan JobEvent]struct{}),
	}
}

func (r *Runner) Start(ctx context.Context) error {
	recovered, err := r.store.RecoverInterruptedJobs(ctx)
	if err != nil {
		return err
	}
	if len(recovered) > 0 {
		log.Printf("chronos worker: recovered %d interrupted simulation jobs", len(recovered))
	}

	sem := make(chan struct{}, r.workerCount)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			freeSlots := cap(sem) - len(sem)
			if freeSlots > 0 {
				jobs, err := r.store.ClaimQueuedJobs(ctx, freeSlots)
				if err != nil && ctx.Err() == nil {
					log.Printf("chronos worker: claim jobs error: %v", err)
				}
				for _, job := range jobs {
					j := job
					sem <- struct{}{}
					r.wg.Add(1)
					go func() {
						defer func() {
							<-sem
							r.wg.Done()
						}()
						r.processJob(ctx, j)
					}()
				}
			}

			select {
			case <-ctx.Done():
				return
			case <-r.notifyCh:
			case <-ticker.C:
			}
		}
	}()
	return nil
}

func (r *Runner) Wait() {
	r.wg.Wait()
}

func (r *Runner) Wake() {
	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}

func (r *Runner) Subscribe(jobID uuid.UUID) chan JobEvent {
	ch := make(chan JobEvent, 32)
	r.mu.Lock()
	if r.subscribers[jobID] == nil {
		r.subscribers[jobID] = make(map[chan JobEvent]struct{})
	}
	r.subscribers[jobID][ch] = struct{}{}
	r.mu.Unlock()
	return ch
}

func (r *Runner) Unsubscribe(jobID uuid.UUID, ch chan JobEvent) {
	r.mu.Lock()
	if subs, ok := r.subscribers[jobID]; ok {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(r.subscribers, jobID)
		}
	}
	r.mu.Unlock()
	close(ch)
}

func (r *Runner) publish(ev JobEvent) {
	r.mu.RLock()
	subs := r.subscribers[ev.JobID]
	for ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
	r.mu.RUnlock()
}

func (r *Runner) processJob(ctx context.Context, job store.SimulationJob) {
	completed := job.CompletedTicks
	currentTick := job.StartTick + completed

	for completed < job.TargetTicks {
		if ctx.Err() != nil {
			// Context cancelled (graceful shutdown); leave status 'running' so restart recovery resumes it safely.
			return
		}

		cancelReq, err := r.store.IsJobCancelRequested(ctx, job.ID)
		if err != nil {
			msg := err.Error()
			_, _ = r.store.MarkJobFinished(context.Background(), job.ID, "failed", &msg)
			r.publish(JobEvent{
				Type:           "failed",
				JobID:          job.ID,
				TimelineID:     job.TimelineID,
				Status:         "failed",
				CompletedTicks: completed,
				TargetTicks:    job.TargetTicks,
				CurrentTick:    currentTick,
				ErrorMessage:   &msg,
			})
			return
		}
		if cancelReq {
			_, _ = r.store.MarkJobFinished(context.Background(), job.ID, "cancelled", nil)
			r.publish(JobEvent{
				Type:           "cancelled",
				JobID:          job.ID,
				TimelineID:     job.TimelineID,
				Status:         "cancelled",
				CompletedTicks: completed,
				TargetTicks:    job.TargetTicks,
				CurrentTick:    currentTick,
			})
			return
		}

		res, err := r.store.ExecuteSingleTickTx(ctx, job.TimelineID, &job.ID)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			msg := err.Error()
			_, _ = r.store.MarkJobFinished(context.Background(), job.ID, "failed", &msg)
			r.publish(JobEvent{
				Type:           "failed",
				JobID:          job.ID,
				TimelineID:     job.TimelineID,
				Status:         "failed",
				CompletedTicks: completed,
				TargetTicks:    job.TargetTicks,
				CurrentTick:    currentTick,
				ErrorMessage:   &msg,
			})
			return
		}

		completed++
		currentTick = res.State.Tick
		sum := res.Summary
		r.publish(JobEvent{
			Type:           "progress",
			JobID:          job.ID,
			TimelineID:     job.TimelineID,
			Status:         "running",
			CompletedTicks: completed,
			TargetTicks:    job.TargetTicks,
			CurrentTick:    currentTick,
			StateHash:      res.StateHash,
			Summary:        &sum,
		})
	}

	_, err := r.store.MarkJobFinished(context.Background(), job.ID, "completed", nil)
	if err != nil {
		log.Printf("chronos worker: mark job %s completed failed: %v", job.ID, err)
		return
	}
	r.publish(JobEvent{
		Type:           "completed",
		JobID:          job.ID,
		TimelineID:     job.TimelineID,
		Status:         "completed",
		CompletedTicks: completed,
		TargetTicks:    job.TargetTicks,
		CurrentTick:    currentTick,
	})
}
