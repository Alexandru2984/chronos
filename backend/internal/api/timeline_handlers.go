package api

import (
	"net/http"
	"strconv"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type TimelineHandler struct {
	store *store.Store
}

type createUniverseTimelineRequest struct {
	ParentTimelineID *uuid.UUID  `json:"parent_timeline_id"`
	ForkTick         *int64      `json:"fork_tick"`
	Name             string      `json:"name" binding:"required"`
	Description      string      `json:"description"`
	SimulationConfig *sim.Config `json:"simulation_config"`
}

type updateTimelineRequest struct {
	Name             *string     `json:"name"`
	Description      *string     `json:"description"`
	Status           *string     `json:"status"`
	SimulationConfig *sim.Config `json:"simulation_config"`
}

type forkTimelineRequest struct {
	Name             string      `json:"name" binding:"required"`
	Description      string      `json:"description"`
	ForkTick         *int64      `json:"fork_tick"`
	SimulationConfig *sim.Config `json:"simulation_config"`
}

type createEventRequest struct {
	Kind        string           `json:"kind" binding:"required"` // "scheduled" or "conditional"
	StableKey   string           `json:"stable_key" binding:"required"`
	Name        string           `json:"name" binding:"required"`
	Description string           `json:"description"`
	TriggerTick *int64           `json:"trigger_tick"`
	Condition   *sim.Condition   `json:"condition"`
	OneTime     *bool            `json:"one_time"`
	Effects     sim.EventEffects `json:"effects"`
}

func (h *TimelineHandler) ListByUniverse(c *gin.Context) {
	uID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	timelines, err := h.store.ListTimelines(c.Request.Context(), uID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timelines": timelines})
}

func (h *TimelineHandler) CreateInUniverse(c *gin.Context) {
	uID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req createUniverseTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid timeline creation payload")
		return
	}
	user := currentUser(c)
	_, u, err := h.store.CheckUniverseAccess(c.Request.Context(), uID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}

	var parentID uuid.UUID
	if req.ParentTimelineID != nil {
		parentID = *req.ParentTimelineID
	} else if u.RootTimelineID != nil {
		parentID = *u.RootTimelineID
	} else {
		respondError(c, http.StatusBadRequest, "validation_error", "parent_timeline_id is required")
		return
	}

	_, parentTl, _, err := h.store.CheckTimelineAccess(c.Request.Context(), parentID, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if parentTl.UniverseID != uID {
		respondError(c, http.StatusBadRequest, "validation_error", "parent_timeline_id does not belong to this universe")
		return
	}

	tl, err := h.store.ForkTimeline(c.Request.Context(), parentID, user.ID, store.ForkTimelineParams{
		Name:             req.Name,
		Description:      req.Description,
		ForkTick:         req.ForkTick,
		SimulationConfig: req.SimulationConfig,
	})
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": tl})
}

func (h *TimelineHandler) Get(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	detail, err := h.store.GetTimelineDetail(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *TimelineHandler) Update(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req updateTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid timeline update payload")
		return
	}
	user := currentUser(c)
	tl, err := h.store.UpdateTimeline(c.Request.Context(), id, user.ID, store.UpdateTimelineParams{
		Name:             req.Name,
		Description:      req.Description,
		Status:           req.Status,
		SimulationConfig: req.SimulationConfig,
	})
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

func (h *TimelineHandler) Delete(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	if err := h.store.DeleteTimeline(c.Request.Context(), id, user.ID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *TimelineHandler) Fork(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req forkTimelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "branch name is required")
		return
	}
	user := currentUser(c)
	child, err := h.store.ForkTimeline(c.Request.Context(), id, user.ID, store.ForkTimelineParams{
		Name:             req.Name,
		Description:      req.Description,
		ForkTick:         req.ForkTick,
		SimulationConfig: req.SimulationConfig,
	})
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": child})
}

func (h *TimelineHandler) UpsertFaction(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var f sim.Faction
	if err := c.ShouldBindJSON(&f); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid faction payload")
		return
	}
	user := currentUser(c)
	rec, err := h.store.UpsertFaction(c.Request.Context(), id, user.ID, f)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"faction": rec})
}

func (h *TimelineHandler) DeleteFaction(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	key := c.Param("key")
	user := currentUser(c)
	if err := h.store.DeleteFaction(c.Request.Context(), id, user.ID, key); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *TimelineHandler) UpsertRelationship(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var rel sim.Relationship
	if err := c.ShouldBindJSON(&rel); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid relationship payload")
		return
	}
	user := currentUser(c)
	rec, err := h.store.UpsertRelationship(c.Request.Context(), id, user.ID, rel)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"relationship": rec})
}

func (h *TimelineHandler) DeleteRelationship(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	relID, ok := parseUUIDParam(c, "relId")
	if !ok {
		return
	}
	user := currentUser(c)
	if err := h.store.DeleteRelationship(c.Request.Context(), id, user.ID, relID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *TimelineHandler) UpsertRule(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var r sim.Rule
	if err := c.ShouldBindJSON(&r); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid rule payload")
		return
	}
	user := currentUser(c)
	rec, err := h.store.UpsertRule(c.Request.Context(), id, user.ID, r)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rule": rec})
}

func (h *TimelineHandler) DeleteRule(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	key := c.Param("key")
	user := currentUser(c)
	if err := h.store.DeleteRule(c.Request.Context(), id, user.ID, key); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *TimelineHandler) ListEvents(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	events, err := h.store.ListTimelineEvents(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, events)
}

func (h *TimelineHandler) CreateEvent(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req createEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid event payload")
		return
	}
	user := currentUser(c)

	switch req.Kind {
	case "scheduled":
		if req.TriggerTick == nil {
			respondError(c, http.StatusBadRequest, "validation_error", "trigger_tick is required for scheduled events")
			return
		}
		rec, err := h.store.CreateScheduledEvent(c.Request.Context(), id, user.ID, sim.ScheduledEvent{
			StableKey:   req.StableKey,
			Name:        req.Name,
			Description: req.Description,
			TriggerTick: *req.TriggerTick,
			Effects:     req.Effects,
		})
		if err != nil {
			mapStoreError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"kind": "scheduled", "event": rec})

	case "conditional":
		if req.Condition == nil {
			respondError(c, http.StatusBadRequest, "validation_error", "condition is required for conditional events")
			return
		}
		oneTime := true
		if req.OneTime != nil {
			oneTime = *req.OneTime
		}
		rec, err := h.store.CreateConditionalEvent(c.Request.Context(), id, user.ID, sim.ConditionalEvent{
			StableKey:   req.StableKey,
			Name:        req.Name,
			Description: req.Description,
			Condition:   *req.Condition,
			Effects:     req.Effects,
			OneTime:     oneTime,
		})
		if err != nil {
			mapStoreError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"kind": "conditional", "event": rec})

	default:
		respondError(c, http.StatusBadRequest, "validation_error", "event kind must be 'scheduled' or 'conditional'")
	}
}

func (h *TimelineHandler) ListSnapshots(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var fromPtr, toPtr *int64
	if raw := c.Query("from_tick"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			respondError(c, http.StatusBadRequest, "validation_error", "invalid from_tick")
			return
		}
		fromPtr = &v
	}
	if raw := c.Query("to_tick"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			respondError(c, http.StatusBadRequest, "validation_error", "invalid to_tick")
			return
		}
		toPtr = &v
	}
	user := currentUser(c)
	snaps, err := h.store.ListSnapshots(c.Request.Context(), id, user.ID, fromPtr, toPtr)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": snaps})
}

func (h *TimelineHandler) GetSnapshot(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid tick parameter")
		return
	}
	user := currentUser(c)
	snap, err := h.store.GetSnapshot(c.Request.Context(), id, user.ID, tick)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snap})
}

func (h *TimelineHandler) Replay(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	verification, err := h.store.ReplayAndVerifyTimeline(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"verification": verification})
}
