package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"chronos/backend/internal/jobs"

	"github.com/gin-gonic/gin"
)

func (s *Server) jobAccess(c *gin.Context, jobID string) bool {
	job, err := s.cfg.Store.GetJob(c.Request.Context(), jobID)
	if err != nil {
		mapStoreError(c, err)
		return false
	}
	if _, ok := s.timelineAccess(c, job.TimelineID, "read"); !ok {
		return false
	}
	return true
}

func (s *Server) getJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if !s.jobAccess(c, id) {
		return
	}
	job, err := s.cfg.Store.GetJob(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (s *Server) cancelJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	job, err := s.cfg.Store.GetJob(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if _, ok := s.timelineAccess(c, job.TimelineID, "owner"); !ok {
		return
	}
	updated, err := s.cfg.Jobs.Cancel(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": updated})
}

// streamJob emits Server-Sent Events for job progress until a terminal status.
func (s *Server) streamJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if !s.jobAccess(c, id) {
		return
	}
	job, err := s.cfg.Store.GetJob(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache, no-transform")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)

	writeEvent := func(name string, ev jobs.Event) bool {
		b, err := json.Marshal(ev)
		if err != nil {
			return false
		}
		_, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", name, b)
		if err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}

	initial := jobs.Event{
		JobID: job.ID, TimelineID: job.TimelineID, Status: job.Status,
		Tick: job.FromTick + int64(job.ProgressedTicks), TargetTick: job.TargetTick,
		ProgressedTicks: job.ProgressedTicks, StateHash: job.LastHash,
		Timestamp: time.Now().UnixMilli(),
	}
	if !writeEvent("progress", initial) {
		return
	}
	if terminal(job.Status) {
		writeEvent("done", initial)
		return
	}
	ch, unsubscribe := s.cfg.Jobs.Hub().Subscribe(id)
	defer unsubscribe()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			name := "progress"
			if terminal(ev.Status) {
				name = "done"
			}
			if !writeEvent(name, ev) {
				return
			}
			if terminal(ev.Status) {
				return
			}
		case <-heartbeat.C:
			_, _ = fmt.Fprint(c.Writer, ": heartbeat\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

func terminal(status string) bool {
	return status == "completed" || status == "failed" || status == "cancelled"
}
