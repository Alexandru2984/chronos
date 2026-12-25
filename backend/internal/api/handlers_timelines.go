package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chronos/backend/internal/compare"
	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

type createTimelineRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Rules       *domain.RuleSet `json:"rules"`
}

type patchTimelineRequest struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Status      *string         `json:"status"`
	Rules       *domain.RuleSet `json:"rules"`
}

type forkTimelineRequest struct {
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	ForkTick      int64                  `json:"fork_tick"`
	RulesOverride *domain.RuleSet        `json:"rules_override"`
	InitialEvents []domain.TimelineEvent `json:"initial_events"`
}

type simulateTimelineRequest struct {
	Ticks int64 `json:"ticks"`
	Sync  bool  `json:"sync"`
}

func (s *Server) handleListTimelines(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	timelines, err := s.store.ListTimelinesByUniverse(c.Request.Context(), universeID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timelines": timelines})
}

func (s *Server) handleCreateTimeline(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	var req createTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		respondError(c, http.StatusBadRequest, "validation_error", "timeline name must be 1..120 characters")
		return
	}
	if len(req.Description) > 2000 {
		respondError(c, http.StatusBadRequest, "validation_error", "description must be at most 2000 characters")
		return
	}
	if req.Rules != nil {
		if err := engine.ValidateRuleSet(*req.Rules); err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
	}

	tl, err := s.store.CreateRootTimeline(c.Request.Context(), universeID, user.ID, name, strings.TrimSpace(req.Description), req.Rules)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": tl})
}

func (s *Server) handleGetTimeline(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	tl, role, err := s.store.GetTimelineForUser(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"timeline":    tl,
		"access_role": role,
	})
}

func (s *Server) handlePatchTimeline(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	var req patchTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	var upd store.TimelineUpdate
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" || len(trimmed) > 120 {
			respondError(c, http.StatusBadRequest, "validation_error", "timeline name must be 1..120 characters")
			return
		}
		upd.Name = &trimmed
	}
	if req.Description != nil {
		if len(*req.Description) > 2000 {
			respondError(c, http.StatusBadRequest, "validation_error", "description must be at most 2000 characters")
			return
		}
		upd.Description = req.Description
	}
	if req.Status != nil {
		if *req.Status != "active" && *req.Status != "archived" {
			respondError(c, http.StatusBadRequest, "validation_error", "status must be 'active' or 'archived'")
			return
		}
		upd.Status = req.Status
	}
	if req.Rules != nil {
		if err := engine.ValidateRuleSet(*req.Rules); err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		upd.Rules = req.Rules
	}

	tl, err := s.store.UpdateTimeline(c.Request.Context(), timelineID, user.ID, upd)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

func (s *Server) handleDeleteTimeline(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	if err := s.store.DeleteTimeline(c.Request.Context(), timelineID, user.ID); err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) handleForkTimeline(c *gin.Context) {
	user := currentUser(c)
	parentID := c.Param("id")

	var req forkTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		respondError(c, http.StatusBadRequest, "validation_error", "branch name must be 1..120 characters")
		return
	}
	if len(req.Description) > 2000 {
		respondError(c, http.StatusBadRequest, "validation_error", "description must be at most 2000 characters")
		return
	}
	if req.ForkTick < 0 {
		respondError(c, http.StatusBadRequest, "validation_error", "fork_tick must be >= 0")
		return
	}
	if req.RulesOverride != nil {
		if err := engine.ValidateRuleSet(*req.RulesOverride); err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
	}
	for _, ev := range req.InitialEvents {
		if err := engine.ValidateEvent(ev); err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
	}

	child, err := s.store.ForkTimeline(c.Request.Context(), parentID, user.ID, store.ForkRequest{
		Name:          name,
		Description:   strings.TrimSpace(req.Description),
		ForkTick:      req.ForkTick,
		RulesOverride: req.RulesOverride,
		InitialEvents: req.InitialEvents,
	})
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": child})
}

func (s *Server) handleSimulateTimeline(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	var req simulateTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}
	if req.Ticks < 1 || req.Ticks > s.runner.MaxJobTicks() {
		respondError(c, http.StatusBadRequest, "validation_error",
			fmt.Sprintf("ticks must be between 1 and %d", s.runner.MaxJobTicks()))
		return
	}

	if req.Sync && req.Ticks <= 100 {
		job, err := s.runner.SubmitSync(c.Request.Context(), timelineID, user.ID, req.Ticks)
		if err != nil {
			respondStoreError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"job": job})
		return
	}

	job, err := s.runner.SubmitAsync(c.Request.Context(), timelineID, user.ID, req.Ticks)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"job": job})
}

func (s *Server) handleReplayVerify(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	tl, _, err := s.store.GetTimelineForUser(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}

	snaps, err := s.store.ListSnapshotsRange(c.Request.Context(), timelineID, user.ID, tl.ForkTick, tl.CurrentTick)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	events, err := s.store.ListTimelineEvents(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}

	verification, err := engine.VerifyReplay(timelineID, tl.Rules, events, snaps)
	if err != nil {
		respondError(c, http.StatusBadRequest, "replay_error", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"verification": verification})
}

func (s *Server) handleListSnapshots(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	summaries, err := s.store.ListSnapshotSummaries(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": summaries})
}

func (s *Server) handleGetSnapshotAtTick(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")
	tickRaw := c.Param("tick")

	tick, err := strconv.ParseInt(tickRaw, 10, 64)
	if err != nil || tick < 0 {
		respondError(c, http.StatusBadRequest, "validation_error", "tick must be a non-negative integer")
		return
	}

	snap, err := s.store.GetSnapshotAtTick(c.Request.Context(), timelineID, user.ID, tick)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snap})
}

func (s *Server) handleListEvents(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	events, err := s.store.ListTimelineEvents(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	executions, err := s.store.ListEventExecutions(c.Request.Context(), timelineID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"events":     events,
		"executions": executions,
	})
}

func (s *Server) handleCreateEvent(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")

	var ev domain.TimelineEvent
	if err := c.ShouldBindJSON(&ev); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}
	if err := engine.ValidateEvent(ev); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	created, err := s.store.CreateTimelineEvent(c.Request.Context(), timelineID, user.ID, ev)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"event": created})
}

func (s *Server) handleDeleteEvent(c *gin.Context) {
	user := currentUser(c)
	timelineID := c.Param("id")
	eventID := c.Param("eventId")

	if err := s.store.DeleteTimelineEvent(c.Request.Context(), timelineID, user.ID, eventID); err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) handleGetJob(c *gin.Context) {
	user := currentUser(c)
	jobID := c.Param("id")

	job, err := s.store.GetSimulationJobForUser(c.Request.Context(), jobID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (s *Server) handleCancelJob(c *gin.Context) {
	user := currentUser(c)
	jobID := c.Param("id")

	job, err := s.runner.Cancel(c.Request.Context(), jobID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (s *Server) handleStreamJob(c *gin.Context) {
	user := currentUser(c)
	jobID := c.Param("id")

	// Subscribe before fetching initial snapshot so no intermediate transition can be missed.
	subCh, unsubscribe := s.runner.Subscribe(jobID)
	defer unsubscribe()

	job, err := s.store.GetSimulationJobForUser(c.Request.Context(), jobID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}

	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")

	writeSSE := func(ev jobs.ProgressEvent) bool {
		payload, err := json.Marshal(ev)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.EventType, string(payload)); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}

	initialType := "progress"
	if isTerminalJobStatus(job.Status) {
		initialType = job.Status
	}
	if !writeSSE(jobs.ProgressEvent{EventType: initialType, Job: job}) {
		return
	}
	if isTerminalJobStatus(job.Status) {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case ev := <-subCh:
			if !writeSSE(ev) {
				return
			}
			if isTerminalJobStatus(ev.Job.Status) {
				return
			}
		}
	}
}

func isTerminalJobStatus(status string) bool {
	return status == "completed" || status == "cancelled" || status == "failed"
}

func (s *Server) handleCompare(c *gin.Context) {
	user := currentUser(c)
	var req compare.Request
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	res, err := compare.CompareTimelines(c.Request.Context(), s.store, user.ID, req)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
