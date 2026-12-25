package api

import (
	"net/http"
	"strconv"

	"chronos/backend/internal/compare"
	"chronos/backend/internal/sim"
	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

func (s *Server) timelineAccess(c *gin.Context, timelineID, minAccess string) (store.Timeline, bool) {
	tl, err := s.cfg.Store.GetTimeline(c.Request.Context(), timelineID)
	if err != nil {
		mapStoreError(c, err)
		return store.Timeline{}, false
	}
	if _, ok := s.universeAccess(c, tl.UniverseID, minAccess); !ok {
		return store.Timeline{}, false
	}
	return tl, true
}

func (s *Server) listAccessibleTimelines(c *gin.Context) {
	tls, err := s.cfg.Store.ListAccessibleTimelines(c.Request.Context(), currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timelines": tls})
}

func (s *Server) listTimelines(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "read"); !ok {
		return
	}
	tls, err := s.cfg.Store.ListTimelines(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timelines": tls})
}

func (s *Server) createTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	tl, err := s.cfg.Store.CreateRootTimeline(c.Request.Context(), id, req.Name, req.Description)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": tl})
}

func (s *Server) getTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tl, ok := s.timelineAccess(c, id, "read")
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

type patchTimelineRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (s *Server) patchTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	var req patchTimelineRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	tl, err := s.cfg.Store.UpdateTimeline(c.Request.Context(), id, deref(req.Name), deref(req.Description), deref(req.Status))
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

func (s *Server) deleteTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	if err := s.cfg.Store.DeleteTimeline(c.Request.Context(), id); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) putTimelineRules(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	var req struct {
		Rules sim.Rules `json:"rules"`
	}
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	tl, err := s.cfg.Store.UpdateTimelineRules(c.Request.Context(), id, req.Rules)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

type forkRequest struct {
	ForkTick    int64  `json:"fork_tick"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Server) forkTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	var req forkRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	tl, err := s.cfg.Store.ForkTimeline(c.Request.Context(), id, req.ForkTick, req.Name, req.Description)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": tl})
}

type simulateRequest struct {
	TargetTick int64 `json:"target_tick"`
}

func (s *Server) simulateTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tl, ok := s.timelineAccess(c, id, "owner")
	if !ok {
		return
	}
	var req simulateRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	if req.TargetTick == 0 {
		// Omitting target_tick advances a single tick.
		req.TargetTick = tl.CurrentTick + 1
	}
	job, err := s.cfg.Jobs.Submit(c.Request.Context(), id, currentUser(c).ID, req.TargetTick)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"job": job})
}

func (s *Server) listSnapshots(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "read"); !ok {
		return
	}
	limit := 100
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			fail(c, http.StatusBadRequest, "invalid_input", "limit must be 1..1000")
			return
		}
		limit = n
	}
	offset := 0
	if v := c.Query("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail(c, http.StatusBadRequest, "invalid_input", "invalid offset")
			return
		}
		offset = n
	}
	snaps, err := s.cfg.Store.ListSnapshots(c.Request.Context(), id, limit, offset)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": snaps})
}

func (s *Server) getSnapshot(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "read"); !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		fail(c, http.StatusBadRequest, "invalid_input", "invalid tick")
		return
	}
	snap, err := s.cfg.Store.GetSnapshot(c.Request.Context(), id, tick)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snap})
}

func (s *Server) listTimelineEvents(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "read"); !ok {
		return
	}
	events, err := s.cfg.Store.ListEvents(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"events": events})
}

func (s *Server) addTimelineEvent(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	var e sim.Event
	if err := decodeJSON(c, &e, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	created, err := s.cfg.Store.AddEvent(c.Request.Context(), id, e)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"event": created})
}

func (s *Server) updateTimelineEvent(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	eventID := c.Param("eventId")
	var e sim.Event
	if err := decodeJSON(c, &e, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	updated, err := s.cfg.Store.UpdateEvent(c.Request.Context(), id, eventID, e)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"event": updated})
}

func (s *Server) deleteTimelineEvent(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "owner"); !ok {
		return
	}
	if err := s.cfg.Store.DeleteEvent(c.Request.Context(), id, c.Param("eventId")); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) listExecutions(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.timelineAccess(c, id, "read"); !ok {
		return
	}
	execs, err := s.cfg.Store.ListEventExecutions(c.Request.Context(), id, 1000)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"executions": execs})
}

func (s *Server) compare(c *gin.Context) {
	var req struct {
		TimelineIDs []string `json:"timeline_ids"`
		Tick        *int64   `json:"tick"`
	}
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	if len(req.TimelineIDs) < 2 || len(req.TimelineIDs) > 8 {
		fail(c, http.StatusBadRequest, "invalid_input", "provide 2..8 timeline ids")
		return
	}
	seen := map[string]bool{}
	for _, id := range req.TimelineIDs {
		if seen[id] {
			fail(c, http.StatusBadRequest, "invalid_input", "duplicate timeline id")
			return
		}
		seen[id] = true
		if _, ok := s.timelineAccess(c, id, "read"); !ok {
			return
		}
	}
	data, err := s.cfg.Store.LoadComparisonData(c.Request.Context(), req.TimelineIDs)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, compare.Compute(data, req.Tick))
}
