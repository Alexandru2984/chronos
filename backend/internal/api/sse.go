package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// serveSSE streams broker events for a topic until the client disconnects or a
// terminal event is received. An optional initial snapshot is sent first.
func (s *Server) serveSSE(c *gin.Context, topic string, initial func() []byte) {
	ch, cleanup := s.broker.Subscribe(topic)
	defer cleanup()

	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return
	}
	if initial != nil {
		if data := initial(); data != nil {
			_, _ = fmt.Fprintf(c.Writer, "event: progress\ndata: %s\n\n", data)
			flusher.Flush()
		}
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(c.Writer, "event: progress\ndata: %s\n\n", ev.Data)
			flusher.Flush()
			if ev.Done {
				return
			}
		case <-ticker.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			flusher.Flush()
		}
	}
}
