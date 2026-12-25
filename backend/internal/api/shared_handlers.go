package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/store"
)

func (s *Server) handleSharedDetail(c *gin.Context) {
	info, err := s.store.GetSharedDetail(c.Request.Context(), c.Param("token"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "shared universe not found")
			return
		}
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, universeDetailDTO{
		Universe: toUniverseDTO(info.Universe), Factions: info.Factions,
		Relationships: info.Relationships, Timelines: info.Timelines,
	})
}

func (s *Server) sharedTimeline(c *gin.Context) (store.Timeline, bool) {
	timelineID, err := uuid.Parse(c.Param("timelineId"))
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_id", "timelineId must be a valid UUID")
		return store.Timeline{}, false
	}
	ok, err := s.store.ShareTokenAccessible(c.Request.Context(), c.Param("token"), timelineID)
	if err != nil {
		s.internalError(c, err)
		return store.Timeline{}, false
	}
	if !ok {
		writeError(c, http.StatusNotFound, "not_found", "shared timeline not found")
		return store.Timeline{}, false
	}
	t, err := s.store.GetTimeline(c.Request.Context(), timelineID)
	if err != nil {
		s.handleStoreError(c, err)
		return store.Timeline{}, false
	}
	return t, true
}

func (s *Server) handleSharedTimeline(c *gin.Context) {
	t, ok := s.sharedTimeline(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, t)
}

func (s *Server) handleSharedSnapshots(c *gin.Context) {
	t, ok := s.sharedTimeline(c)
	if !ok {
		return
	}
	from, ok := parseQueryInt64(c, "from", 0)
	if !ok {
		return
	}
	to, ok := parseQueryInt64(c, "to", t.CurrentTick)
	if !ok {
		return
	}
	limit, ok := parseQueryInt64(c, "limit", 0)
	if !ok {
		return
	}
	if from < 0 || to < from || to > t.CurrentTick || to-from > 4999 || limit < 0 || limit > 5000 {
		writeError(c, http.StatusBadRequest, "validation_error", "invalid snapshot range")
		return
	}
	includeState := c.Query("include_state") == "true" || c.Query("include_state") == "1"
	snaps, err := s.store.ListSnapshots(c.Request.Context(), t.ID, from, to, int(limit), includeState)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline_id": t.ID, "current_tick": t.CurrentTick, "snapshots": snaps})
}

func (s *Server) handleSharedSnapshot(c *gin.Context) {
	t, ok := s.sharedTimeline(c)
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		writeError(c, http.StatusBadRequest, "validation_error", "tick must be a non-negative integer")
		return
	}
	snap, err := s.store.GetSnapshot(c.Request.Context(), t.ID, tick)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, snap)
}

func (s *Server) handleSharedEvents(c *gin.Context) {
	t, ok := s.sharedTimeline(c)
	if !ok {
		return
	}
	events, err := s.store.ListEvents(c.Request.Context(), t.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	execs, err := s.store.ListExecutions(c.Request.Context(), t.ID)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, buildEventDTOs(events, execs, t.CurrentTick))
}
