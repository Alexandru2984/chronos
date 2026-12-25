package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/engine"
	"chronos/internal/store"
)

// ---- timelines ----

func (s *Server) handleListTimelines(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	list, err := s.store.ListTimelines(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

type createTimelineRequest struct {
	ParentTimelineID *uuid.UUID `json:"parent_timeline_id"`
	ForkTick         *int64     `json:"fork_tick"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
}

func (s *Server) handleCreateTimeline(c *gin.Context) {
	universeID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, universeID); !ok {
		return
	}
	var req createTimelineRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Name) > 120 {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
		return
	}
	if len(req.Description) > 4000 {
		writeError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
		return
	}
	var parentID uuid.UUID
	if req.ParentTimelineID != nil {
		parentID = *req.ParentTimelineID
		parent, err := s.store.GetTimeline(c.Request.Context(), parentID)
		if err != nil {
			s.handleStoreError(c, err)
			return
		}
		if parent.UniverseID != universeID {
			writeError(c, http.StatusBadRequest, "validation_error", "parent timeline does not belong to this universe")
			return
		}
	} else {
		root, err := s.store.GetRootTimeline(c.Request.Context(), universeID)
		if err != nil {
			s.handleStoreError(c, err)
			return
		}
		parentID = root.ID
	}
	t, err := s.store.ForkTimeline(c.Request.Context(), store.ForkInput{
		ParentTimelineID: parentID, ForkTick: req.ForkTick, Name: req.Name, Description: req.Description,
	})
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, t)
}

func (s *Server) handleGetTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	t, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, t)
}

type patchTimelineRequest struct {
	Name        *string       `json:"name"`
	Description *string       `json:"description"`
	Archived    *bool         `json:"archived"`
	Config      *engine.Rules `json:"config"`
}

func (s *Server) handlePatchTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, _, ok := s.ownedTimeline(c, id); !ok {
		return
	}
	var req patchTimelineRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Name == nil && req.Description == nil && req.Archived == nil && req.Config == nil {
		writeError(c, http.StatusBadRequest, "validation_error", "no fields to update")
		return
	}
	if req.Name != nil && (strings.TrimSpace(*req.Name) == "" || len(*req.Name) > 120) {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
		return
	}
	if req.Description != nil && len(*req.Description) > 4000 {
		writeError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
		return
	}
	if req.Config != nil {
		if err := engine.ValidateRules(*req.Config); err != nil {
			writeValidationError(c, err)
			return
		}
	}
	t, err := s.store.PatchTimeline(c.Request.Context(), id, store.TimelinePatch{
		Name: req.Name, Description: req.Description, Archived: req.Archived, Config: req.Config,
	})
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

func (s *Server) handleDeleteTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, _, ok := s.ownedTimeline(c, id); !ok {
		return
	}
	if err := s.store.DeleteTimeline(c.Request.Context(), id); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type forkTimelineRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ForkTick    *int64 `json:"fork_tick"`
}

func (s *Server) handleForkTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, _, ok := s.ownedTimeline(c, id); !ok {
		return
	}
	var req forkTimelineRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Name) > 120 {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
		return
	}
	if len(req.Description) > 4000 {
		writeError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
		return
	}
	t, err := s.store.ForkTimeline(c.Request.Context(), store.ForkInput{
		ParentTimelineID: id, ForkTick: req.ForkTick, Name: req.Name, Description: req.Description,
	})
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, t)
}

type simulateRequest struct {
	Ticks int  `json:"ticks"`
	Sync  bool `json:"sync"`
}

func (s *Server) handleSimulate(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	t, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	var req simulateRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Ticks < 1 || req.Ticks > s.cfg.MaxJobTicks {
		writeError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("ticks must be between 1 and %d", s.cfg.MaxJobTicks))
		return
	}
	job, err := s.store.CreateJob(c.Request.Context(), t.ID, t.UniverseID, currentUser(c).ID, req.Ticks, jobsMaxTotalTick())
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if req.Sync {
		final, err := s.jobs.ProcessSync(c.Request.Context(), job.ID)
		if err != nil {
			s.handleStoreError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"job": final})
		return
	}
	s.jobs.Notify(job.ID)
	c.Header("Location", "/api/v1/jobs/"+job.ID.String())
	c.JSON(http.StatusAccepted, gin.H{"job": job})
}

func jobsMaxTotalTick() int64 { return 1_000_000 }

type replayRequest struct {
	ToTick *int64 `json:"to_tick"`
}

type replayMismatch struct {
	Tick          int64  `json:"tick"`
	ExpectedHash  string `json:"expected_hash"`
	ReplayedHash  string `json:"replayed_hash"`
}

func (s *Server) handleReplay(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	var req replayRequest
	if err := decodeOptionalJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	toTick := timeline.CurrentTick
	if req.ToTick != nil {
		toTick = *req.ToTick
	}
	if toTick < timeline.BaseTick || toTick > timeline.CurrentTick {
		writeError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("to_tick must be between base tick %d and current tick %d", timeline.BaseTick, timeline.CurrentTick))
		return
	}
	baseSnap, err := s.store.GetSnapshot(c.Request.Context(), timeline.ID, timeline.BaseTick)
	if err != nil || baseSnap.State == nil {
		s.handleStoreError(c, err)
		return
	}
	evRows, err := s.store.ListEvents(c.Request.Context(), timeline.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	events := make([]engine.Event, 0, len(evRows))
	eventByID := map[string]engine.Event{}
	for _, row := range evRows {
		events = append(events, row.Event)
		eventByID[row.Event.ID] = row.Event
	}
	execs, err := s.store.ListExecutions(c.Request.Context(), timeline.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	tracker := engine.NewTracker()
	for _, ex := range execs {
		if ex.Tick > timeline.BaseTick {
			continue
		}
		if ev, exists := eventByID[ex.EventStableID]; exists {
			tracker.Mark(ex.EventStableID, ex.Tick, ev.IsOneTime())
		}
	}
	cfg := engine.Config{Rules: timeline.Config, Events: events}
	if err := engine.ValidateConfig(cfg); err != nil {
		writeValidationError(c, err)
		return
	}
	metas, err := s.store.ListSnapshotMetas(c.Request.Context(), timeline.ID, timeline.BaseTick, toTick, 0)
	if err != nil {
		s.internalError(c, err)
		return
	}
	expected := make(map[int64]string, len(metas))
	for _, m := range metas {
		expected[m.Tick] = m.StateHash
	}
	state := *baseSnap.State
	mismatches := []replayMismatch{}
	checked := 0
	for tick := timeline.BaseTick + 1; tick <= toTick; tick++ {
		next, _, err := engine.AdvanceTick(state, cfg, tracker)
		if err != nil {
			writeError(c, http.StatusUnprocessableEntity, "replay_failed", fmt.Sprintf("replay failed at tick %d: %v", tick, err))
			return
		}
		hash, err := engine.HashState(next)
		if err != nil {
			s.internalError(c, err)
			return
		}
		checked++
		if exp, ok := expected[tick]; ok && exp != hash {
			if len(mismatches) < 100 {
				mismatches = append(mismatches, replayMismatch{Tick: tick, ExpectedHash: exp, ReplayedHash: hash})
			}
		}
		state = next
	}
	finalHash, err := engine.HashState(state)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"timeline_id":   timeline.ID,
		"from_tick":     timeline.BaseTick,
		"to_tick":       toTick,
		"checked_ticks": checked,
		"matches":       len(mismatches) == 0,
		"mismatches":    mismatches,
		"final_hash":    finalHash,
	})
}

// ---- snapshots ----

func parseQueryInt64(c *gin.Context, name string, def int64) (int64, bool) {
	raw := c.Query(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("%s must be an integer", name))
		return 0, false
	}
	return v, true
}

func (s *Server) handleListSnapshots(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	from, ok := parseQueryInt64(c, "from", 0)
	if !ok {
		return
	}
	to, ok := parseQueryInt64(c, "to", timeline.CurrentTick)
	if !ok {
		return
	}
	limit, ok := parseQueryInt64(c, "limit", 0)
	if !ok {
		return
	}
	if from < 0 || to < from || to > timeline.CurrentTick {
		writeError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("invalid snapshot range: from=%d to=%d current_tick=%d", from, to, timeline.CurrentTick))
		return
	}
	if to-from > 4999 {
		writeError(c, http.StatusBadRequest, "validation_error", "snapshot range must not exceed 5000 ticks per request")
		return
	}
	if limit < 0 || limit > 5000 {
		writeError(c, http.StatusBadRequest, "validation_error", "limit must be between 0 and 5000")
		return
	}
	includeState := c.Query("include_state") == "true" || c.Query("include_state") == "1"
	snaps, err := s.store.ListSnapshots(c.Request.Context(), timeline.ID, from, to, int(limit), includeState)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"timeline_id": timeline.ID, "current_tick": timeline.CurrentTick, "snapshots": snaps,
	})
}

func (s *Server) handleGetSnapshot(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		writeError(c, http.StatusBadRequest, "validation_error", "tick must be a non-negative integer")
		return
	}
	snap, err := s.store.GetSnapshot(c.Request.Context(), timeline.ID, tick)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, snap)
}

// ---- events ----

type eventDTO struct {
	engine.Event
	Status         string    `json:"status"`
	ExecutionTicks []int64   `json:"execution_ticks"`
	ExecutionCount int       `json:"execution_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func buildEventDTOs(events []store.TimelineEvent, executions []store.EventExecution, currentTick int64) []eventDTO {
	ticksByEvent := map[string][]int64{}
	for _, ex := range executions {
		ticksByEvent[ex.EventStableID] = append(ticksByEvent[ex.EventStableID], ex.Tick)
	}
	out := make([]eventDTO, 0, len(events))
	for _, row := range events {
		ticks := ticksByEvent[row.Event.ID]
		if ticks == nil {
			ticks = []int64{}
		}
		status := "pending"
		switch {
		case len(ticks) > 0:
			status = "executed"
		case !row.Event.Enabled:
			status = "disabled"
		case row.Event.TriggerType == engine.TriggerScheduled && row.Event.RepeatEvery == 0 && row.Event.ScheduledTick <= currentTick:
			status = "missed"
		}
		out = append(out, eventDTO{
			Event: row.Event, Status: status, ExecutionTicks: ticks,
			ExecutionCount: len(ticks), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}
	return out
}

func (s *Server) handleListEvents(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	events, err := s.store.ListEvents(c.Request.Context(), timeline.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	execs, err := s.store.ListExecutions(c.Request.Context(), timeline.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, buildEventDTOs(events, execs, timeline.CurrentTick))
}

func (s *Server) handleCreateEvent(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, universe, ok := s.ownedTimeline(c, id)
	if !ok {
		return
	}
	var ev engine.Event
	if err := decodeJSON(c, &ev); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	ev.CreatedAtTick = 0
	if err := engine.ValidateEvent(ev, 0); err != nil {
		writeValidationError(c, err)
		return
	}
	factions, err := s.store.ListFactions(c.Request.Context(), universe.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	factionIDs := map[string]bool{}
	for _, f := range factions {
		factionIDs[f.StableID] = true
	}
	if ev.TargetFactionID != "" && ev.TargetFactionID != "*" && !factionIDs[ev.TargetFactionID] {
		writeError(c, http.StatusBadRequest, "validation_error", fmt.Sprintf("unknown target faction %q", ev.TargetFactionID))
		return
	}
	if ev.Condition != nil {
		if err := validateConditionFactionRefs(*ev.Condition, factionIDs); err != nil {
			writeError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
	}
	row, err := s.store.CreateEvent(c.Request.Context(), timeline.ID, ev)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	dtos := buildEventDTOs([]store.TimelineEvent{row}, nil, timeline.CurrentTick)
	c.JSON(http.StatusCreated, dtos[0])
}

func validateConditionFactionRefs(cond engine.Condition, factionIDs map[string]bool) error {
	switch cond.Type {
	case "comparison":
		if cond.FactionID != "" && cond.FactionID != "*" && !factionIDs[cond.FactionID] {
			return fmt.Errorf("condition references unknown faction %q", cond.FactionID)
		}
	case "group":
		for _, child := range cond.Conditions {
			if err := validateConditionFactionRefs(child, factionIDs); err != nil {
				return err
			}
		}
	}
	return nil
}

type patchEventRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Enabled     *bool   `json:"enabled"`
}

func (s *Server) handleUpdateEvent(c *gin.Context) {
	timelineID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, timelineID)
	if !ok {
		return
	}
	stableID := c.Param("stableId")
	existing, err := s.store.GetEventByStableID(c.Request.Context(), timeline.ID, stableID)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	var req patchEventRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Name == nil && req.Description == nil && req.Enabled == nil {
		writeError(c, http.StatusBadRequest, "validation_error", "no fields to update")
		return
	}
	if req.Name != nil && (strings.TrimSpace(*req.Name) == "" || len(*req.Name) > 120) {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
		return
	}
	if req.Description != nil && len(*req.Description) > 4000 {
		writeError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
		return
	}
	row, err := s.store.UpdateEvent(c.Request.Context(), existing.ID, req.Name, req.Description, req.Enabled)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	execs, err := s.store.ListExecutions(c.Request.Context(), timeline.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	dtos := buildEventDTOs([]store.TimelineEvent{row}, execs, timeline.CurrentTick)
	c.JSON(http.StatusOK, dtos[0])
}

func (s *Server) handleDeleteEvent(c *gin.Context) {
	timelineID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timeline, _, ok := s.ownedTimeline(c, timelineID)
	if !ok {
		return
	}
	existing, err := s.store.GetEventByStableID(c.Request.Context(), timeline.ID, c.Param("stableId"))
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if err := s.store.DeleteEvent(c.Request.Context(), existing.ID); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

var _ = errors.New
