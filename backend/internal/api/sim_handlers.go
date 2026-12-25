package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/chronos-sim/chronos/internal/worker"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type SimHandler struct {
	store  *store.Store
	runner *worker.Runner
	cfg    config.Config
}

type simulateRequest struct {
	Ticks int64 `json:"ticks" binding:"required"`
	Sync  bool  `json:"sync"`
}

type compareRequest struct {
	TimelineIDs []uuid.UUID `json:"timeline_ids" binding:"required"`
}

func (h *SimHandler) Simulate(c *gin.Context) {
	timelineID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req simulateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "ticks is required")
		return
	}

	user := currentUser(c)

	if req.Sync && req.Ticks <= 50 {
		// Create job record to enforce concurrency lock even for synchronous step
		job, err := h.store.CreateSimulationJob(c.Request.Context(), timelineID, user.ID, req.Ticks, h.cfg.MaxJobTicks)
		if err != nil {
			mapStoreError(c, err)
			return
		}
		// Claim and run inline synchronously
		_, err = h.store.Pool().Exec(c.Request.Context(), `UPDATE simulation_jobs SET status = 'running', updated_at = now() WHERE id = $1`, job.ID)
		if err != nil {
			mapStoreError(c, err)
			return
		}
		var lastTick int64
		var lastHash string
		for i := int64(0); i < req.Ticks; i++ {
			res, err := h.store.ExecuteSingleTickTx(c.Request.Context(), timelineID, &job.ID)
			if err != nil {
				msg := err.Error()
				_, _ = h.store.MarkJobFinished(c.Request.Context(), job.ID, "failed", &msg)
				mapStoreError(c, err)
				return
			}
			lastTick = res.State.Tick
			lastHash = res.StateHash
		}
		finalJob, err := h.store.MarkJobFinished(c.Request.Context(), job.ID, "completed", nil)
		if err != nil {
			mapStoreError(c, err)
			return
		}
		snap, err := h.store.GetSnapshot(c.Request.Context(), timelineID, user.ID, lastTick)
		if err != nil {
			mapStoreError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"job":             finalJob,
			"current_tick":    lastTick,
			"state_hash":      lastHash,
			"latest_snapshot": snap,
		})
		return
	}

	job, err := h.store.CreateSimulationJob(c.Request.Context(), timelineID, user.ID, req.Ticks, h.cfg.MaxJobTicks)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	h.runner.Wake()
	c.JSON(http.StatusAccepted, gin.H{"job": job})
}

func (h *SimHandler) ListTimelineJobs(c *gin.Context) {
	timelineID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	jobs, err := h.store.ListTimelineJobs(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": jobs})
}

func (h *SimHandler) GetJob(c *gin.Context) {
	jobID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	job, err := h.store.GetJob(c.Request.Context(), jobID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (h *SimHandler) CancelJob(c *gin.Context) {
	jobID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	job, err := h.store.CancelJob(c.Request.Context(), jobID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (h *SimHandler) StreamJob(c *gin.Context) {
	jobID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	job, err := h.store.GetJob(c.Request.Context(), jobID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch := h.runner.Subscribe(jobID)
	defer h.runner.Unsubscribe(jobID, ch)

	sendEvent := func(ev worker.JobEvent) bool {
		payload, _ := json.Marshal(ev)
		c.SSEvent(ev.Type, string(payload))
		c.Writer.Flush()
		return ev.Status == "completed" || ev.Status == "cancelled" || ev.Status == "failed"
	}

	initialType := "progress"
	if job.Status == "completed" || job.Status == "cancelled" || job.Status == "failed" {
		initialType = job.Status
	}
	if sendEvent(worker.JobEvent{
		Type:           initialType,
		JobID:          job.ID,
		TimelineID:     job.TimelineID,
		Status:         job.Status,
		CompletedTicks: job.CompletedTicks,
		TargetTicks:    job.TargetTicks,
		CurrentTick:    job.StartTick + job.CompletedTicks,
		ErrorMessage:   job.ErrorMessage,
	}) {
		return
	}

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	c.Stream(func(w io.Writer) bool {
		select {
		case <-c.Request.Context().Done():
			return false
		case ev, open := <-ch:
			if !open {
				return false
			}
			done := sendEvent(ev)
			return !done
		case <-keepalive.C:
			c.SSEvent("ping", `{"status":"alive"}`)
			c.Writer.Flush()
			// Also poll DB once per keepalive in case job finished before subscribe
			latest, err := h.store.GetJob(c.Request.Context(), jobID, user.ID)
			if err == nil && (latest.Status == "completed" || latest.Status == "cancelled" || latest.Status == "failed") {
				sendEvent(worker.JobEvent{
					Type:           latest.Status,
					JobID:          latest.ID,
					TimelineID:     latest.TimelineID,
					Status:         latest.Status,
					CompletedTicks: latest.CompletedTicks,
					TargetTicks:    latest.TargetTicks,
					CurrentTick:    latest.StartTick + latest.CompletedTicks,
					ErrorMessage:   latest.ErrorMessage,
				})
				return false
			}
			return true
		}
	})
}

func (h *SimHandler) Compare(c *gin.Context) {
	var req compareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "timeline_ids array is required")
		return
	}
	user := currentUser(c)
	result, err := h.store.CompareTimelines(c.Request.Context(), user.ID, req.TimelineIDs)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"comparison": result})
}
