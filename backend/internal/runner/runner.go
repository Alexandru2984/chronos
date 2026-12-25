// Package runner executes asynchronous simulation jobs using a bounded worker
// pool. Every committed tick is persisted in its own transaction, so
// cancellation and failure always preserve the last committed tick.
package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"chronos/internal/bus"
	"chronos/internal/sim"
	"chronos/internal/store"
)

// Config configures the worker pool.
type Config struct {
	Workers      int
	PollInterval time.Duration
}

// Runner owns the worker pool.
type Runner struct {
	store    *store.Store
	broker   *bus.Broker
	workers  int
	interval time.Duration
}

// New creates a runner.
func New(st *store.Store, broker *bus.Broker, cfg Config) *Runner {
	workers := cfg.Workers
	if workers < 1 {
		workers = 1
	}
	if workers > 16 {
		workers = 16
	}
	interval := cfg.PollInterval
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	return &Runner{store: st, broker: broker, workers: workers, interval: interval}
}

// Workers returns the configured pool size.
func (r *Runner) Workers() int { return r.workers }

// Start performs restart recovery and launches the bounded worker pool. It
// blocks until ctx is cancelled.
func (r *Runner) Start(ctx context.Context) error {
	recovered, err := r.store.RecoverInterruptedJobs(ctx)
	if err != nil {
		return fmt.Errorf("recover interrupted jobs: %w", err)
	}
	if recovered > 0 {
		log.Printf("chronos: marked %d interrupted simulation job(s) as failed", recovered)
	}
	var wg sync.WaitGroup
	for i := 0; i < r.workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			r.worker(ctx, id)
		}(i)
	}
	<-ctx.Done()
	wg.Wait()
	return nil
}

func (r *Runner) worker(ctx context.Context, id int) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		job, err := r.store.ClaimNextPending(ctx)
		if err == store.ErrNotFound {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("chronos: worker %d claim failed: %v", id, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		r.execute(ctx, job)
	}
}

type progressEvent struct {
	JobID      string `json:"job_id"`
	TimelineID string `json:"timeline_id"`
	Tick       int64  `json:"tick"`
	TargetTick int64  `json:"target_tick"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
}

func (r *Runner) publish(job *store.Job, tick, target int64, status, errMsg string) {
	data, err := json.Marshal(progressEvent{
		JobID: job.ID, TimelineID: job.TimelineID, Tick: tick,
		TargetTick: target, Status: status, Error: errMsg,
	})
	if err != nil {
		return
	}
	ev := bus.Event{Topic: "job:" + job.ID, Data: data, Done: status != "running"}
	r.broker.Publish(ev)
	r.broker.Publish(bus.Event{Topic: "timeline:" + job.TimelineID, Data: data, Done: status != "running"})
}

// execute runs one claimed job to completion, cancellation or failure.
func (r *Runner) execute(ctx context.Context, job *store.Job) {
	cfg, err := r.store.LoadTimelineConfig(ctx, job.TimelineID)
	if err != nil {
		r.fail(ctx, job, fmt.Sprintf("load timeline config: %v", err))
		return
	}
	maxPerJob := cfg.Settings.MaxTicksPerJob
	if maxPerJob < 1 {
		maxPerJob = sim.MaxTicksPerJobLimit
	}
	timeline, err := r.store.GetTimeline(ctx, job.TimelineID)
	if err != nil {
		r.fail(ctx, job, fmt.Sprintf("load timeline: %v", err))
		return
	}
	if timeline.Status != "active" {
		r.fail(ctx, job, "timeline is archived")
		return
	}
	target := timeline.CurrentTick + job.RequestedTicks
	if target > timeline.CurrentTick+maxPerJob {
		target = timeline.CurrentTick + maxPerJob
	}
	if target < timeline.CurrentTick {
		target = timeline.CurrentTick
	}
	startSnap, err := r.store.GetSnapshot(ctx, job.TimelineID, timeline.CurrentTick)
	if err != nil {
		r.fail(ctx, job, fmt.Sprintf("load head snapshot: %v", err))
		return
	}
	state, err := simState(startSnap.State)
	if err != nil {
		r.fail(ctx, job, fmt.Sprintf("decode head state: %v", err))
		return
	}
	history, err := r.store.ListExecutions(ctx, job.TimelineID, timeline.CurrentTick)
	if err != nil {
		r.fail(ctx, job, fmt.Sprintf("load execution history: %v", err))
		return
	}
	var accumulated []sim.Execution
	for _, x := range history {
		accumulated = append(accumulated, sim.Execution{EventID: x.EventID, Tick: x.Tick})
	}

	for tick := timeline.CurrentTick + 1; tick <= target; tick++ {
		if err := ctx.Err(); err != nil {
			r.finishCancelled(ctx, job, tick-1)
			return
		}
		currentJob, err := r.store.JobByID(ctx, job.ID)
		if err != nil || currentJob.Status != "running" || currentJob.CancelRequested {
			r.finishCancelled(ctx, job, tick-1)
			return
		}
		events, err := r.store.PendingEvents(ctx, job.TimelineID)
		if err != nil {
			r.fail(ctx, job, fmt.Sprintf("load pending events: %v", err))
			return
		}
		next, execs, err := sim.Step(tick, cfg, state, events)
		if err != nil {
			r.fail(ctx, job, fmt.Sprintf("simulation tick %d: %v", tick, err))
			return
		}
		accumulated = append(accumulated, execs...)
		tx, err := r.store.Pool().Begin(ctx)
		if err != nil {
			r.fail(ctx, job, fmt.Sprintf("begin transaction: %v", err))
			return
		}
		err = r.store.CommitTick(ctx, tx, job.TimelineID, tick, cfg, next, accumulated, job.ID)
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			r.fail(ctx, job, fmt.Sprintf("commit tick %d: %v", tick, err))
			return
		}
		state = next
		r.publish(job, tick, target, "running", "")
	}
	if err := r.store.FinishJob(ctx, job.ID, "completed", nil); err != nil {
		log.Printf("chronos: finish job %s: %v", job.ID, err)
	}
	r.publish(job, target, target, "completed", "")
}

func (r *Runner) fail(ctx context.Context, job *store.Job, msg string) {
	log.Printf("chronos: job %s failed: %s", job.ID, msg)
	if err := r.store.FinishJob(ctx, job.ID, "failed", &msg); err != nil {
		log.Printf("chronos: record job failure: %v", err)
	}
	r.publish(job, job.CurrentTick, job.CurrentTick+job.RequestedTicks, "failed", msg)
}

func (r *Runner) finishCancelled(ctx context.Context, job *store.Job, committedTick int64) {
	if err := r.store.FinishJob(ctx, job.ID, "cancelled", nil); err != nil {
		log.Printf("chronos: record job cancellation: %v", err)
	}
	r.publish(job, committedTick, committedTick+job.RequestedTicks, "cancelled", "")
}

func simState(raw []byte) (*sim.State, error) {
	var st sim.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}
