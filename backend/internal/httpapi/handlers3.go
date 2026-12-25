package httpapi

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/simulation"
	"github.com/gin-gonic/gin"
)

func (s *Server) getJob(c *gin.Context) {
	job, err := s.Store.GetJob(c.Request.Context(), c.Param("id"))
	if err != nil { s.handleStoreErr(c, err); return }
	// authz via timeline
	if _, _, ok := s.getTimelineAndCheck(c, job.TimelineID, false); !ok { return }
	c.JSON(200, gin.H{"job": job})
}

func (s *Server) cancelJob(c *gin.Context) {
	job, err := s.Store.GetJob(c.Request.Context(), c.Param("id"))
	if err != nil { s.handleStoreErr(c, err); return }
	if _, _, ok := s.getTimelineAndCheck(c, job.TimelineID, true); !ok { return }
	s.Worker.Cancel(job.ID)
	updated, err := s.Store.CancelJob(c.Request.Context(), job.ID)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"job": updated})
}

func (s *Server) streamJob(c *gin.Context) {
	job, err := s.Store.GetJob(c.Request.Context(), c.Param("id"))
	if err != nil { s.handleStoreErr(c, err); return }
	if _, _, ok := s.getTimelineAndCheck(c, job.TimelineID, false); !ok { return }

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch := s.Worker.Subscribe(job.ID)
	defer s.Worker.Unsubscribe(job.ID, ch)

	// send initial state
	send := func(event string, payload any) bool {
		b, _ := json.Marshal(payload)
		_, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, b)
		if err != nil { return false }
		c.Writer.Flush()
		return true
	}

	// send current snapshot
	job, _ = s.Store.GetJob(c.Request.Context(), job.ID)
	if !send("status", job) { return }
	if job.Status == "completed" || job.Status == "failed" || job.Status == "canceled" {
		return
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case evt, ok := <-ch:
			if !ok { return }
			if !send("progress", evt) { return }
			if evt.Status == "completed" || evt.Status == "failed" || evt.Status == "canceled" {
				// send final job
				final, _ := s.Store.GetJob(c.Request.Context(), job.ID)
				_ = send("status", final)
				return
			}
		case <-ticker.C:
			// heartbeat / refresh from DB
			cur, err := s.Store.GetJob(c.Request.Context(), job.ID)
			if err != nil { return }
			if !send("status", cur) { return }
			if cur.Status == "completed" || cur.Status == "failed" || cur.Status == "canceled" { return }
		}
	}
}

type compareReq struct {
	TimelineA string `json:"timeline_a"`
	TimelineB string `json:"timeline_b"`
	Tick      *int64 `json:"tick"` // optional; default to min(current)
}

func (s *Server) compare(c *gin.Context) {
	var req compareReq
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	tlA, _, ok := s.getTimelineAndCheck(c, req.TimelineA, false); if !ok { return }
	tlB, _, ok := s.getTimelineAndCheck(c, req.TimelineB, false); if !ok { return }

	tick := tlA.CurrentTick
	if tlB.CurrentTick < tick { tick = tlB.CurrentTick }
	if req.Tick != nil { tick = *req.Tick }

	snapA, err := s.Store.GetSnapshot(c.Request.Context(), tlA.ID, tick)
	if err != nil { errJSON(c,404,"not_found",fmt.Sprintf("snapshot for timeline A at tick %d not found", tick)); return }
	snapB, err := s.Store.GetSnapshot(c.Request.Context(), tlB.ID, tick)
	if err != nil { errJSON(c,404,"not_found",fmt.Sprintf("snapshot for timeline B at tick %d not found", tick)); return }
	var stateA, stateB simulation.State
	if err := json.Unmarshal(snapA.State, &stateA); err != nil { errJSON(c,500,"internal","bad snapshot A"); return }
	if err := json.Unmarshal(snapB.State, &stateB); err != nil { errJSON(c,500,"internal","bad snapshot B"); return }

	type factionDiff struct {
		FactionID string `json:"faction_id"`
		NameA     string `json:"name_a"`
		NameB     string `json:"name_b"`
		Metrics   map[string]any `json:"metrics"`
	}
	// index by id
	mapB := map[string]simulation.Faction{}
	for _, f := range stateB.Factions { mapB[f.ID] = f }
	mapA := map[string]simulation.Faction{}
	for _, f := range stateA.Factions { mapA[f.ID] = f }
	ids := map[string]bool{}
	for _, f := range stateA.Factions { ids[f.ID]=true }
	for _, f := range stateB.Factions { ids[f.ID]=true }
	// stable order
	ordered := make([]string,0,len(ids))
	for id := range ids { ordered = append(ordered,id) }
	// simple sort
	for i:=0;i<len(ordered);i++{ for j:=i+1;j<len(ordered);j++{ if ordered[j]<ordered[i]{ ordered[i],ordered[j]=ordered[j],ordered[i] } } }

	diffs := []factionDiff{}
	for _, id := range ordered {
		a, hasA := mapA[id]
		b, hasB := mapB[id]
		nameA, nameB := "", ""
		if hasA { nameA = a.Name } else { nameA = id }
		if hasB { nameB = b.Name } else { nameB = id }
		metrics := map[string]any{}
		add := func(field string, va, vb int64) {
			abs := vb - va
			var pct any = nil
			if va == 0 {
				if vb == 0 { pct = 0.0 } else { pct = nil } // undefined; avoid NaN/Infinity
			} else {
				pct = (float64(vb-va) / float64(va)) * 100.0
			}
			metrics[field] = map[string]any{"a": va, "b": vb, "diff": abs, "pct_diff": pct}
		}
		var za, zb simulation.Faction
		if hasA { za=a }
		if hasB { zb=b }
		add("population", za.Population, zb.Population)
		add("food", za.Food, zb.Food)
		add("energy", za.Energy, zb.Energy)
		add("materials", za.Materials, zb.Materials)
		add("technology", za.Technology, zb.Technology)
		add("stability", za.Stability, zb.Stability)
		diffs = append(diffs, factionDiff{FactionID:id, NameA:nameA, NameB:nameB, Metrics:metrics})
	}

	// timeline divergence point = fork info if related
	divergence := map[string]any{"timeline_a": tlA.ID, "timeline_b": tlB.ID}
	if tlB.ParentTimelineID != nil && *tlB.ParentTimelineID == tlA.ID { divergence["fork_tick"] = tlB.ForkTick; divergence["parent"] = tlA.ID; divergence["child"]=tlB.ID }
	if tlA.ParentTimelineID != nil && *tlA.ParentTimelineID == tlB.ID { divergence["fork_tick"] = tlA.ForkTick; divergence["parent"] = tlB.ID; divergence["child"]=tlA.ID }

	c.JSON(200, gin.H{
		"timeline_a": gin.H{"id": tlA.ID, "name": tlA.Name, "current_tick": tlA.CurrentTick},
		"timeline_b": gin.H{"id": tlB.ID, "name": tlB.Name, "current_tick": tlB.CurrentTick},
		"tick": tick,
		"divergence": divergence,
		"factions": diffs,
		"state_a_hash": snapA.StateHash,
		"state_b_hash": snapB.StateHash,
	})
}
