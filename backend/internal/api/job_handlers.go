package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

func (s *Server) registerJobRoutes(rg *gin.RouterGroup) {
	rg.GET("/jobs/:id", s.getJob)
	rg.POST("/jobs/:id/cancel", s.cancelJob)
	rg.GET("/jobs/:id/stream", s.streamJob)
}

// requireJobLoad loads a job and checks read access to its timeline's
// universe.
func (s *Server) requireJobLoad(c *gin.Context) (*store.Job, bool) {
	j, err := s.store.JobByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, errNotFound("job not found"))
		return nil, false
	}
	t, err := s.store.GetTimeline(c.Request.Context(), j.TimelineID)
	if err != nil {
		respondError(c, errNotFound("timeline not found"))
		return nil, false
	}
	if _, ok := s.requireRead(c, t.UniverseID); !ok {
		return nil, false
	}
	return j, true
}

func (s *Server) getJob(c *gin.Context) {
	j, ok := s.requireJobLoad(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": jobResponse(j)})
}

func (s *Server) cancelJob(c *gin.Context) {
	j, ok := s.requireJobLoad(c)
	if !ok {
		return
	}
	t, err := s.store.GetTimeline(c.Request.Context(), j.TimelineID)
	if err != nil {
		respondError(c, errNotFound("timeline not found"))
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	status, err := s.store.RequestCancel(c.Request.Context(), j.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, errConflict("job is not active"))
			return
		}
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job_id": j.ID, "status": status, "cancel_requested": status == "running"})
}

func (s *Server) streamJob(c *gin.Context) {
	j, ok := s.requireJobLoad(c)
	if !ok {
		return
	}
	s.serveSSE(c, "job:"+j.ID, func() []byte {
		latest, err := s.store.JobByID(c.Request.Context(), j.ID)
		if err != nil {
			return nil
		}
		errMsg := ""
		if latest.Error != nil {
			errMsg = *latest.Error
		}
		return sseData(map[string]any{
			"job_id": latest.ID, "timeline_id": latest.TimelineID,
			"tick": latest.CurrentTick, "target_tick": latest.CurrentTick + latest.RequestedTicks,
			"status": latest.Status, "error": errMsg,
		})
	})
}

func (s *Server) streamTimeline(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	s.serveSSE(c, "timeline:"+t.ID, nil)
}

func sseData(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}
