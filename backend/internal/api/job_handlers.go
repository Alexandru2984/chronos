package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"chronos/internal/store"
)

func isTerminalJobStatus(status string) bool {
	switch status {
	case "completed", "cancelled", "failed", "interrupted":
		return true
	}
	return false
}

func (s *Server) ownedJob(c *gin.Context) (store.Job, bool) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return store.Job{}, false
	}
	job, err := s.store.GetJob(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "job not found")
		} else {
			s.internalError(c, err)
		}
		return store.Job{}, false
	}
	if job.OwnerID != currentUser(c).ID {
		writeError(c, http.StatusNotFound, "not_found", "job not found")
		return store.Job{}, false
	}
	return job, true
}

func (s *Server) handleGetJob(c *gin.Context) {
	job, ok := s.ownedJob(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, job)
}

func (s *Server) handleCancelJob(c *gin.Context) {
	job, ok := s.ownedJob(c)
	if !ok {
		return
	}
	updated, err := s.store.CancelJob(c.Request.Context(), job.ID)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	s.broker.Publish(updated)
	c.JSON(http.StatusOK, updated)
}

func (s *Server) handleJobStream(c *gin.Context) {
	job, ok := s.ownedJob(c)
	if !ok {
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		writeError(c, http.StatusInternalServerError, "stream_unsupported", "streaming not supported")
		return
	}
	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, unsubscribe := s.broker.Subscribe(job.ID)
	defer unsubscribe()

	send := func(event string, j store.Job) bool {
		payload, err := json.Marshal(j)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	lastStatus := job.Status
	lastTick := job.TicksCompleted
	if isTerminalJobStatus(job.Status) {
		send("done", job)
		return
	}
	if !send("progress", job) {
		return
	}

	pollTicker := time.NewTicker(1 * time.Second)
	defer pollTicker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	ctx := c.Request.Context()

	for {
		select {
		case <-ctx.Done():
			return
		case j, ok := <-ch:
			if !ok {
				return
			}
			if j.TicksCompleted != lastTick || j.Status != lastStatus {
				lastTick = j.TicksCompleted
				lastStatus = j.Status
				if isTerminalJobStatus(j.Status) {
					send("done", j)
					return
				}
				if !send("progress", j) {
					return
				}
			}
		case <-pollTicker.C:
			current, err := s.store.GetJob(ctx, job.ID)
			if err != nil {
				return
			}
			if current.TicksCompleted != lastTick || current.Status != lastStatus {
				lastTick = current.TicksCompleted
				lastStatus = current.Status
				if isTerminalJobStatus(current.Status) {
					send("done", current)
					return
				}
				if !send("progress", current) {
					return
				}
			} else if isTerminalJobStatus(current.Status) {
				send("done", current)
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": keep-alive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
