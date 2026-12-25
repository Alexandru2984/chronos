package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"chronos/internal/sim"
	"chronos/internal/store"
)

// --- Timelines ---

func (s *Server) listTimelines(c *gin.Context) {
	_, _, ok := s.universeForUser(c, c.Param("id"))
	if !ok {
		return
	}
	list, err := s.Store.ListTimelines(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"timelines": list})
}

func (s *Server) createTimeline(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Name        string     `json:"name"`
		Description string     `json:"description"`
		Rules       *sim.Rules `json:"rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 200 {
		badRequest(c, "name must be 1..200 characters")
		return
	}
	rules := sim.DefaultRules()
	if req.Rules != nil {
		rules = *req.Rules
	}
	if err := sim.ValidateRules(rules); err != nil {
		badRequest(c, err.Error())
		return
	}
	tl, err := s.Store.CreateRootTimeline(c.Request.Context(), c.Param("id"), name, rules)
	if err != nil {
		internalErr(c, err)
		return
	}
	// CreateRootTimeline sets parent NULL; ensure description persisted.
	if req.Description != "" {
		tl.Description = req.Description
		_ = s.Store.UpdateTimeline(c.Request.Context(), tl)
	}
	c.JSON(201, tl)
}

func (s *Server) getTimeline(c *gin.Context) {
	tl, _, _, ok := s.timelineForUser(c, c.Param("id"))
	if !ok {
		return
	}
	c.JSON(200, tl)
}

func (s *Server) updateTimeline(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Name        *string    `json:"name"`
		Description *string    `json:"description"`
		Status      *string    `json:"status"`
		Rules       *sim.Rules `json:"rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 200 {
			badRequest(c, "name must be 1..200 characters")
			return
		}
		tl.Name = name
	}
	if req.Description != nil {
		tl.Description = *req.Description
	}
	if req.Status != nil {
		if *req.Status != "active" && *req.Status != "archived" {
			badRequest(c, "status must be active or archived")
			return
		}
		tl.Status = *req.Status
	}
	if req.Rules != nil {
		if err := sim.ValidateRules(*req.Rules); err != nil {
			badRequest(c, err.Error())
			return
		}
		tl.Rules = *req.Rules
	}
	if err := s.Store.UpdateTimeline(c.Request.Context(), tl); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, tl)
}

func (s *Server) deleteTimeline(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	if c.Query("confirm") != "true" && c.GetHeader("X-Confirm-Delete") != "true" {
		badRequest(c, "deletion requires confirmation: ?confirm=true")
		return
	}
	hasChildren, err := s.Store.TimelineHasChildren(c.Request.Context(), tl.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	if hasChildren {
		errResp(c, 409, "has_children", "cannot delete a timeline that has child timelines")
		return
	}
	list, err := s.Store.ListTimelines(c.Request.Context(), tl.UniverseID)
	if err == nil && len(list) <= 1 {
		errResp(c, 409, "last_timeline", "cannot delete the only timeline of a universe")
		return
	}
	if _, active := s.Store.ActiveJobForTimeline(c.Request.Context(), tl.ID); active {
		errResp(c, 409, "job_running", "timeline has an active simulation job")
		return
	}
	if err := s.Store.DeleteTimeline(c.Request.Context(), tl.ID); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

func (s *Server) forkTimeline(c *gin.Context) {
	parent, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		ForkTick    *int64 `json:"fork_tick"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 200 {
		badRequest(c, "name must be 1..200 characters")
		return
	}
	if req.ForkTick == nil {
		badRequest(c, "fork_tick is required")
		return
	}
	if *req.ForkTick < 0 || *req.ForkTick > parent.CurrentTick {
		badRequest(c, fmt.Sprintf("fork_tick must be between 0 and %d", parent.CurrentTick))
		return
	}
	ctx := c.Request.Context()
	if _, err := s.Store.SnapshotAt(ctx, parent.ID, *req.ForkTick); err != nil {
		badRequest(c, "no committed snapshot at fork_tick")
		return
	}
	child, err := s.Store.ForkTimeline(ctx, parent, name, req.Description, *req.ForkTick)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(201, child)
}

// --- Simulation ---

func (s *Server) simulate(c *gin.Context) {
	tl, u, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	if u.Archived {
		errResp(c, 409, "universe_archived", "universe is archived")
		return
	}
	if tl.Status == "archived" {
		errResp(c, 409, "timeline_archived", "timeline is archived")
		return
	}
	var req struct {
		Ticks int64 `json:"ticks"`
	}
	// Allow empty body (defaults to 1 tick via frontend; default here 10).
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, "invalid JSON body")
			return
		}
	}
	if req.Ticks == 0 {
		req.Ticks = 10
	}
	maxTicks := s.MaxJobTicks
	if maxTicks <= 0 {
		maxTicks = 1000
	}
	if req.Ticks < 1 || req.Ticks > maxTicks {
		badRequest(c, fmt.Sprintf("ticks must be between 1 and %d", maxTicks))
		return
	}
	ctx := c.Request.Context()
	if active, exists := s.Store.ActiveJobForTimeline(ctx, tl.ID); exists {
		errResp(c, 409, "job_conflict", "timeline already has an active job: "+active.ID)
		return
	}
	job, err := s.Store.CreateJob(ctx, tl.ID, c.GetString("user_id"), tl.CurrentTick, req.Ticks)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(202, job)
}

func (s *Server) getJob(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	job, err := s.Store.JobByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		notFound(c, "job not found")
		return
	}
	// Authorization via timeline -> universe.
	tl, err := s.Store.TimelineByID(c.Request.Context(), job.TimelineID)
	if err != nil {
		notFound(c, "job not found")
		return
	}
	if _, role, err := s.Store.UniverseAccess(c.Request.Context(), tl.UniverseID, uid); err != nil || role == "" {
		notFound(c, "job not found")
		return
	}
	c.JSON(200, job)
}

func (s *Server) cancelJob(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	job, err := s.Store.JobByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		notFound(c, "job not found")
		return
	}
	tl, err := s.Store.TimelineByID(c.Request.Context(), job.TimelineID)
	if err != nil {
		notFound(c, "job not found")
		return
	}
	_, role, err := s.Store.UniverseAccess(c.Request.Context(), tl.UniverseID, uid)
	if err != nil || role == "" {
		notFound(c, "job not found")
		return
	}
	if role != "owner" {
		forbidden(c, "read-only access: owner required")
		return
	}
	if err := s.Store.RequestCancel(c.Request.Context(), job.ID); err != nil {
		internalErr(c, err)
		return
	}
	updated, _ := s.Store.JobByID(c.Request.Context(), job.ID)
	c.JSON(200, updated)
}

func (s *Server) streamJob(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	job, err := s.Store.JobByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		notFound(c, "job not found")
		return
	}
	tl, err := s.Store.TimelineByID(c.Request.Context(), job.TimelineID)
	if err != nil {
		notFound(c, "job not found")
		return
	}
	if _, role, err := s.Store.UniverseAccess(c.Request.Context(), tl.UniverseID, uid); err != nil || role == "" {
		notFound(c, "job not found")
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ch, unsub := s.Hub.Subscribe(job.ID)
	defer unsub()

	send := func(ev store.ProgressEvent) bool {
		data, _ := marshalJSON(ev)
		if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", data); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}
	// Initial state.
	current, _ := s.Store.JobByID(c.Request.Context(), job.ID)
	if !send(store.ProgressEvent{JobID: current.ID, TimelineID: current.TimelineID, Status: current.Status,
		CompletedTicks: current.CompletedTicks, RequestedTicks: current.RequestedTicks, Error: current.Error}) {
		return
	}
	if isTerminal(current.Status) {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case ev := <-ch:
			if !send(ev) {
				return
			}
			if isTerminal(ev.Status) {
				return
			}
		case <-ticker.C:
			if _, err := c.Writer.Write([]byte(": heartbeat\n\n")); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}

func isTerminal(status string) bool {
	return status == "completed" || status == "failed" || status == "cancelled"
}

// --- Snapshots ---

func (s *Server) listSnapshots(c *gin.Context) {
	tl, _, _, ok := s.timelineForUser(c, c.Param("id"))
	if !ok {
		return
	}
	ctx := c.Request.Context()
	ticks, err := s.Store.ListSnapshotTicks(ctx, tl.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	if c.Query("full") == "1" || c.Query("full") == "true" {
		if len(ticks) > 2000 {
			badRequest(c, "too many snapshots (max 2000 for full listing)")
			return
		}
		snaps := []store.Snapshot{}
		for _, t := range ticks {
			sn, err := s.Store.SnapshotAt(ctx, tl.ID, t)
			if err != nil {
				internalErr(c, err)
				return
			}
			snaps = append(snaps, sn)
		}
		c.JSON(200, gin.H{"snapshots": snaps})
		return
	}
	out := []gin.H{}
	for _, t := range ticks {
		sn, err := s.Store.SnapshotAt(ctx, tl.ID, t)
		if err != nil {
			internalErr(c, err)
			return
		}
		out = append(out, gin.H{"tick": t, "state_hash": sn.StateHash})
	}
	c.JSON(200, gin.H{"snapshots": out})
}

func (s *Server) getSnapshot(c *gin.Context) {
	tl, _, _, ok := s.timelineForUser(c, c.Param("id"))
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		badRequest(c, "tick must be a non-negative integer")
		return
	}
	sn, err := s.Store.SnapshotAt(c.Request.Context(), tl.ID, tick)
	if err != nil {
		notFound(c, "snapshot not found")
		return
	}
	c.JSON(200, sn)
}

// Replay recomputes state from the earliest snapshot deterministically and
// verifies the stored hash at the target tick.
func (s *Server) replay(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		ToTick *int64 `json:"to_tick"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, "invalid JSON body")
			return
		}
	}
	ctx := c.Request.Context()
	target := tl.CurrentTick
	if req.ToTick != nil {
		if *req.ToTick < 0 || *req.ToTick > tl.CurrentTick {
			badRequest(c, "to_tick out of range")
			return
		}
		target = *req.ToTick
	}
	ticks, err := s.Store.ListSnapshotTicks(ctx, tl.ID)
	if err != nil || len(ticks) == 0 {
		internalErr(c, fmt.Errorf("no snapshots"))
		return
	}
	startTick := ticks[0]
	startSnap, err := s.Store.SnapshotAt(ctx, tl.ID, startTick)
	if err != nil {
		internalErr(c, err)
		return
	}
	events, err := s.Store.ListEvents(ctx, tl.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	// Event definitions may have been edited after execution; replay uses
	// current definitions (documented limitation) plus execution records that
	// fired at ticks <= startTick.
	executed := map[string]bool{}
	execs, _ := s.Store.ListExecutions(ctx, tl.ID)
	for _, e := range execs {
		if e.Tick <= startTick {
			executed[e.EventID] = true
		}
	}
	state := startSnap.State
	for t := startTick; t < target; t++ {
		next, fired, err := sim.Step(state, tl.Rules, events, executed)
		if err != nil {
			errResp(c, 409, "replay_failed", err.Error())
			return
		}
		for _, id := range fired {
			executed[id] = true
		}
		state = next
	}
	hash, _ := sim.Hash(state)
	stored, err := s.Store.SnapshotAt(ctx, tl.ID, target)
	if err != nil {
		notFound(c, "snapshot not found")
		return
	}
	c.JSON(200, gin.H{
		"timeline_id": tl.ID, "from_tick": startTick, "to_tick": target,
		"computed_hash": hash, "stored_hash": stored.StateHash,
		"match": hash == stored.StateHash, "state": state,
	})
}

// --- Events ---

func (s *Server) listEvents(c *gin.Context) {
	tl, _, _, ok := s.timelineForUser(c, c.Param("id"))
	if !ok {
		return
	}
	events, err := s.Store.ListEvents(c.Request.Context(), tl.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	if events == nil {
		events = []sim.Event{}
	}
	ctx := c.Request.Context()
	execs, _ := s.Store.ListExecutions(ctx, tl.ID)
	byEvent := map[string][]store.Execution{}
	for _, e := range execs {
		byEvent[e.EventID] = append(byEvent[e.EventID], e)
	}
	type eventOut struct {
		sim.Event
		Executions []store.Execution `json:"executions"`
	}
	out := []eventOut{}
	for _, ev := range events {
		ex := byEvent[ev.ID]
		if ex == nil {
			ex = []store.Execution{}
		}
		out = append(out, eventOut{Event: ev, Executions: ex})
	}
	c.JSON(200, gin.H{"events": out})
}

func (s *Server) eventFactionSet(c *gin.Context, universeID string) (map[string]bool, error) {
	factions, err := s.Store.ListFactions(c.Request.Context(), universeID)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, f := range factions {
		m[f.ID] = true
	}
	return m, nil
}

func decodeEvent(c *gin.Context) (sim.Event, bool) {
	body, err := c.GetRawData()
	if err != nil {
		badRequest(c, "invalid body")
		return sim.Event{}, false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		badRequest(c, "invalid JSON body")
		return sim.Event{}, false
	}
	var ev sim.Event
	if err := json.Unmarshal(body, &ev); err != nil {
		badRequest(c, "invalid JSON body")
		return sim.Event{}, false
	}
	if _, present := raw["enabled"]; !present {
		ev.Enabled = true
	}
	return ev, true
}

func (s *Server) createEvent(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	ev, okDec := decodeEvent(c)
	if !okDec {
		return
	}
	factionSet, err := s.eventFactionSet(c, tl.UniverseID)
	if err != nil {
		internalErr(c, err)
		return
	}
	// Validate predicate faction references loosely (effects strictly).
	if ev.Kind == sim.EventConditional {
		for _, cond := range ev.Trigger.Predicate.Conditions {
			if cond.Field != "tick" && cond.FactionID != "" && !factionSet[cond.FactionID] {
				badRequest(c, "predicate references unknown faction")
				return
			}
		}
	}
	if err := sim.ValidateEvent(ev, factionSet); err != nil {
		badRequest(c, err.Error())
		return
	}
	created, err := s.Store.CreateEvent(c.Request.Context(), tl.ID, tl.UniverseID, ev)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(201, created)
}

func (s *Server) updateEvent(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	ownerTimeline, err := s.Store.EventTimeline(c.Request.Context(), c.Param("eid"))
	if err != nil || ownerTimeline != tl.ID {
		notFound(c, "event not found")
		return
	}
	ev, okDec := decodeEvent(c)
	if !okDec {
		return
	}
	ev.ID = c.Param("eid")
	factionSet, err := s.eventFactionSet(c, tl.UniverseID)
	if err != nil {
		internalErr(c, err)
		return
	}
	if err := sim.ValidateEvent(ev, factionSet); err != nil {
		badRequest(c, err.Error())
		return
	}
	if err := s.Store.UpdateEvent(c.Request.Context(), ev); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, ev)
}

func (s *Server) deleteEvent(c *gin.Context) {
	tl, _, role, ok := s.timelineForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	ownerTimeline, err := s.Store.EventTimeline(c.Request.Context(), c.Param("eid"))
	if err != nil || ownerTimeline != tl.ID {
		notFound(c, "event not found")
		return
	}
	if err := s.Store.DeleteEvent(c.Request.Context(), c.Param("eid")); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

func (s *Server) listExecutions(c *gin.Context) {
	tl, _, _, ok := s.timelineForUser(c, c.Param("id"))
	if !ok {
		return
	}
	execs, err := s.Store.ListExecutions(c.Request.Context(), tl.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"executions": execs})
}

// --- Compare ---

type compareField struct {
	A    int64    `json:"a"`
	B    int64    `json:"b"`
	Diff int64    `json:"diff"` // a - b
	Pct  *float64 `json:"pct"`  // (a-b)/|b|*100, null when b==0
}

func pct(a, b int64) *float64 {
	if b == 0 {
		return nil
	}
	v := float64(a-b) / float64(abs64(b)) * 100
	return &v
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (s *Server) compare(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	var req struct {
		TimelineA string `json:"timeline_a"`
		TimelineB string `json:"timeline_b"`
		TickA     *int64 `json:"tick_a"`
		TickB     *int64 `json:"tick_b"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.TimelineA == "" || req.TimelineB == "" {
		badRequest(c, "timeline_a and timeline_b are required")
		return
	}
	ctx := c.Request.Context()
	load := func(id string, tickPtr *int64) (store.Timeline, store.Snapshot, bool) {
		tl, err := s.Store.TimelineByID(ctx, id)
		if err != nil {
			notFound(c, "timeline not found")
			return tl, store.Snapshot{}, false
		}
		if _, role, err := s.Store.UniverseAccess(ctx, tl.UniverseID, uid); err != nil || role == "" {
			notFound(c, "timeline not found")
			return tl, store.Snapshot{}, false
		}
		tick := tl.CurrentTick
		if tickPtr != nil {
			tick = *tickPtr
		}
		sn, err := s.Store.SnapshotAt(ctx, id, tick)
		if err != nil {
			badRequest(c, "no snapshot at requested tick")
			return tl, sn, false
		}
		return tl, sn, true
	}
	tlA, snA, okA := load(req.TimelineA, req.TickA)
	if !okA {
		return
	}
	tlB, snB, okB := load(req.TimelineB, req.TickB)
	if !okB {
		return
	}
	factionNames := map[string]string{}
	if factions, err := s.Store.ListFactions(ctx, tlA.UniverseID); err == nil {
		for _, f := range factions {
			factionNames[f.ID] = f.Name
		}
	}
	fa := map[string]sim.FactionState{}
	for _, f := range snA.State.Factions {
		fa[f.ID] = f
	}
	fb := map[string]sim.FactionState{}
	for _, f := range snB.State.Factions {
		fb[f.ID] = f
	}
	type factionDiff struct {
		FactionID string `json:"faction_id"`
		Name      string `json:"name"`
		Fields    map[string]compareField `json:"fields"`
	}
	diffs := []factionDiff{}
	seen := map[string]bool{}
	for _, src := range []map[string]sim.FactionState{fa, fb} {
		for id := range src {
			if seen[id] {
				continue
			}
			seen[id] = true
			a := fa[id]
			b := fb[id]
			fields := map[string]compareField{
				"population": {A: a.Population, B: b.Population, Diff: a.Population - b.Population, Pct: pct(a.Population, b.Population)},
				"food":       {A: a.Food, B: b.Food, Diff: a.Food - b.Food, Pct: pct(a.Food, b.Food)},
				"energy":     {A: a.Energy, B: b.Energy, Diff: a.Energy - b.Energy, Pct: pct(a.Energy, b.Energy)},
				"materials":  {A: a.Materials, B: b.Materials, Diff: a.Materials - b.Materials, Pct: pct(a.Materials, b.Materials)},
				"technology": {A: a.Technology, B: b.Technology, Diff: a.Technology - b.Technology, Pct: pct(a.Technology, b.Technology)},
				"stability":  {A: a.Stability, B: b.Stability, Diff: a.Stability - b.Stability, Pct: pct(a.Stability, b.Stability)},
			}
			diffs = append(diffs, factionDiff{FactionID: id, Name: factionNames[id], Fields: fields})
		}
	}
	// Divergence: first common tick where state hashes differ.
	var divergence *int64
	if ticksA, err := s.Store.ListSnapshotTicks(ctx, tlA.ID); err == nil {
		if ticksB, err := s.Store.ListSnapshotTicks(ctx, tlB.ID); err == nil {
			setB := map[int64]string{}
			// Only fetch hashes for alignment; snapshots list is bounded by ticks advanced.
			for _, t := range ticksB {
				if sn, err := s.Store.SnapshotAt(ctx, tlB.ID, t); err == nil {
					setB[t] = sn.StateHash
				}
			}
			for _, t := range ticksA {
				hb, exists := setB[t]
				if !exists {
					continue
				}
				sn, err := s.Store.SnapshotAt(ctx, tlA.ID, t)
				if err == nil && sn.StateHash != hb {
					v := t
					divergence = &v
					break
				}
			}
		}
	}
	execA, _ := s.Store.ListExecutions(ctx, tlA.ID)
	execB, _ := s.Store.ListExecutions(ctx, tlB.ID)
	c.JSON(http.StatusOK, gin.H{
		"a": gin.H{"timeline_id": tlA.ID, "name": tlA.Name, "tick": snA.State.Tick, "state_hash": snA.StateHash},
		"b": gin.H{"timeline_id": tlB.ID, "name": tlB.Name, "tick": snB.State.Tick, "state_hash": snB.StateHash},
		"factions": diffs,
		"events_executed": gin.H{"a": len(execA), "b": len(execB)},
		"divergence_tick": divergence,
		"note":            "diff = a - b; pct = diff/|b|*100, null when b is 0",
	})
}

