package httpapi

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/simulation"
	"github.com/chronos-lab/chronos/backend/internal/store"
	"github.com/gin-gonic/gin"
)

func (s *Server) getUniverseAndCheck(c *gin.Context, universeID string, write bool) (store.Universe, bool) {
	user := currentUser(c)
	u, err := s.Store.GetUniverseForUser(c.Request.Context(), universeID, user.ID)
	if err != nil { s.handleStoreErr(c, err); return store.Universe{}, false }
	if write && u.Permission != "owner" { errJSON(c,403,"forbidden","owner access required"); return store.Universe{}, false }
	return u, true
}

func (s *Server) getTimelineAndCheck(c *gin.Context, timelineID string, write bool) (store.Timeline, store.Universe, bool) {
	tl, err := s.Store.GetTimeline(c.Request.Context(), timelineID)
	if err != nil { s.handleStoreErr(c, err); return store.Timeline{}, store.Universe{}, false }
	u, ok := s.getUniverseAndCheck(c, tl.UniverseID, write)
	if !ok { return store.Timeline{}, store.Universe{}, false }
	return tl, u, true
}

func (s *Server) listTimelines(c *gin.Context) {
	if _, ok := s.getUniverseAndCheck(c, c.Param("id"), false); !ok { return }
	items, err := s.Store.ListTimelines(c.Request.Context(), c.Param("id"))
	if err != nil { errJSON(c,500,"internal","could not list timelines"); return }
	if items == nil { items = []store.Timeline{} }
	c.JSON(200, gin.H{"timelines": items})
}

type createTimelineReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	FromTick    *int64 `json:"from_tick"`
	ParentTimelineID *string `json:"parent_timeline_id"`
}

func (s *Server) createTimeline(c *gin.Context) {
	u, ok := s.getUniverseAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req createTimelineReq
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	name := strings.TrimSpace(req.Name)
	if name == "" { name = "Timeline" }
	// if no parent specified, create a root-like timeline at tick 0 from initial state
	if req.ParentTimelineID == nil || *req.ParentTimelineID == "" {
		tl, err := s.Store.CreateTimeline(c.Request.Context(), u.ID, nil, 0, name, strings.TrimSpace(req.Description), u.Seed, u.Rules)
		if err != nil { errJSON(c,500,"internal","could not create timeline"); return }
		// create snapshot from initial state
		var st simulation.State
		_ = json.Unmarshal(u.InitialState, &st)
		st.Tick = 0
		b,_ := json.Marshal(st)
		h,_ := st.Hash()
		if _, err := s.Store.CreateSnapshot(c.Request.Context(), tl.ID, 0, b, h); err != nil { errJSON(c,500,"internal","could not create snapshot"); return }
		c.JSON(201, gin.H{"timeline": tl})
		return
	}
	forkTick := int64(0)
	if req.FromTick != nil { forkTick = *req.FromTick }
	res, err := s.Store.ForkTimeline(c.Request.Context(), u.ID, *req.ParentTimelineID, forkTick, name, strings.TrimSpace(req.Description), u.Seed, u.Rules)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(201, gin.H{"timeline": res.Timeline})
}

func (s *Server) getTimeline(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), false)
	if !ok { return }
	c.JSON(200, gin.H{"timeline": tl})
}

func (s *Server) patchTimeline(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req struct {
		Name        *string         `json:"name"`
		Description *string         `json:"description"`
		Status      *string         `json:"status"`
		Rules       json.RawMessage `json:"rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	var rules json.RawMessage
	if len(req.Rules) > 0 {
		nr, err := normalizeRulesJSON(req.Rules)
		if err != nil { errJSON(c,400,"bad_request",err.Error()); return }
		rules = nr
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if st != "active" && st != "archived" { errJSON(c,400,"bad_request","status must be active or archived"); return }
		req.Status = &st
	}
	out, err := s.Store.UpdateTimeline(c.Request.Context(), tl.ID, req.Name, req.Description, req.Status, rules)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"timeline": out})
}

func (s *Server) deleteTimeline(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), true)
	if !ok { return }
	// don't allow deleting root? allow if no children.
	if err := s.Store.DeleteTimeline(c.Request.Context(), tl.ID); err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"status":"deleted"})
}

func (s *Server) forkTimeline(c *gin.Context) {
	tl, u, ok := s.getTimelineAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		ForkTick    int64  `json:"fork_tick"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	name := strings.TrimSpace(req.Name)
	if name == "" { name = fmt.Sprintf("Fork @%d", req.ForkTick) }
	if req.ForkTick < 0 { errJSON(c,400,"bad_request","fork_tick must be >= 0"); return }
	// use source timeline's rules
	res, err := s.Store.ForkTimeline(c.Request.Context(), u.ID, tl.ID, req.ForkTick, name, strings.TrimSpace(req.Description), tl.Seed, tl.Rules)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(201, gin.H{"timeline": res.Timeline, "snapshot": res.Snapshot})
}

func (s *Server) simulate(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req struct {
		Ticks int `json:"ticks"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	if req.Ticks <= 0 { errJSON(c,400,"bad_request","ticks must be > 0"); return }
	if req.Ticks > s.MaxTicks { errJSON(c,400,"bad_request",fmt.Sprintf("ticks exceeds maximum of %d", s.MaxTicks)); return }

	active, err := s.Store.HasActiveJobForTimeline(c.Request.Context(), tl.ID)
	if err != nil { errJSON(c,500,"internal","could not check jobs"); return }
	if active { errJSON(c,409,"conflict","a simulation job is already running for this timeline"); return }

	job, err := s.Store.CreateJob(c.Request.Context(), tl.ID, currentUser(c).ID, req.Ticks)
	if err != nil { errJSON(c,500,"internal","could not create job"); return }
	s.Worker.Enqueue(job.ID)
	c.JSON(202, gin.H{"job": job})
}

func (s *Server) listSnapshots(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), false)
	if !ok { return }
	var fromPtr, toPtr *int64
	if v := c.Query("from"); v != "" { n, err := strconv.ParseInt(v,10,64); if err==nil { fromPtr=&n } }
	if v := c.Query("to"); v != "" { n, err := strconv.ParseInt(v,10,64); if err==nil { toPtr=&n } }
	limit := 1000
	if v := c.Query("limit"); v != "" { if n,err := strconv.Atoi(v); err==nil { limit=n } }
	// Optionally exclude full state for list
	includeState := c.Query("include_state") != "false"
	items, err := s.Store.ListSnapshots(c.Request.Context(), tl.ID, fromPtr, toPtr, limit)
	if err != nil { errJSON(c,500,"internal","could not list snapshots"); return }
	if items == nil { items = []store.Snapshot{} }
	if !includeState {
		type lite struct { ID string `json:"id"`; TimelineID string `json:"timeline_id"`; Tick int64 `json:"tick"`; StateHash string `json:"state_hash"`; CreatedAt time.Time `json:"created_at"` }
		out := make([]lite,0,len(items))
		for _, it := range items { out = append(out, lite{ID:it.ID, TimelineID:it.TimelineID, Tick:it.Tick, StateHash:it.StateHash, CreatedAt:it.CreatedAt}) }
		c.JSON(200, gin.H{"snapshots": out})
		return
	}
	c.JSON(200, gin.H{"snapshots": items})
}

func (s *Server) getSnapshot(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), false)
	if !ok { return }
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil { errJSON(c,400,"bad_request","invalid tick"); return }
	snap, err := s.Store.GetSnapshot(c.Request.Context(), tl.ID, tick)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"snapshot": snap})
}

func (s *Server) listEvents(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), false)
	if !ok { return }
	items, err := s.Store.ListEvents(c.Request.Context(), tl.ID)
	if err != nil { errJSON(c,500,"internal","could not list events"); return }
	if items == nil { items = []store.Event{} }
	c.JSON(200, gin.H{"events": items})
}

type createEventReq struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Kind        string          `json:"kind"`
	Tick        *int64          `json:"tick"`
	TriggerTick *int64          `json:"trigger_tick"`
	Condition   json.RawMessage `json:"condition"`
	Effects     json.RawMessage `json:"effects"`
	Priority    int64           `json:"priority"`
	OneTime     *bool           `json:"one_time"`
}

func (s *Server) createEvent(c *gin.Context) {
	tl, _, ok := s.getTimelineAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req createEventReq
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	name := strings.TrimSpace(req.Name)
	if name == "" { errJSON(c,400,"bad_request","name is required"); return }
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "scheduled" && kind != "conditional" { errJSON(c,400,"bad_request","kind must be scheduled or conditional"); return }
	oneTime := true
	if req.OneTime != nil { oneTime = *req.OneTime }
	var trigger *int64
	if req.TriggerTick != nil { trigger = req.TriggerTick } else if req.Tick != nil { trigger = req.Tick }
	if kind == "scheduled" {
		if trigger == nil { errJSON(c,400,"bad_request","scheduled event requires tick"); return }
		if *trigger < 0 { errJSON(c,400,"bad_request","tick must be >= 0"); return }
	}
	// validate effects/condition via simulation validation
	ev := simulation.Event{ID:"tmp", Name:name, Kind: simulation.EventKind(kind), Priority:req.Priority, OneTime: oneTime}
	if trigger != nil { ev.Tick = *trigger }
	if len(req.Condition) > 0 && string(req.Condition) != "null" {
		var cond simulation.Condition
		if err := json.Unmarshal(req.Condition, &cond); err != nil { errJSON(c,400,"bad_request","invalid condition"); return }
		ev.Condition = &cond
	}
	if len(req.Effects) == 0 { errJSON(c,400,"bad_request","effects are required"); return }
	if err := json.Unmarshal(req.Effects, &ev.Effects); err != nil { errJSON(c,400,"bad_request","invalid effects"); return }
	if err := simulation.ValidateEvent(ev); err != nil { errJSON(c,400,"bad_request",err.Error()); return }

	// store
	effectsJSON, _ := json.Marshal(ev.Effects)
	var condJSON json.RawMessage
	if ev.Condition != nil { condJSON, _ = json.Marshal(ev.Condition) }
	stored, err := s.Store.CreateEvent(c.Request.Context(), store.Event{
		TimelineID: tl.ID, Name: name, Description: strings.TrimSpace(req.Description), Kind: kind,
		TriggerTick: trigger, Condition: condJSON, Effects: effectsJSON, Priority: req.Priority, OneTime: oneTime,
	})
	if err != nil { errJSON(c,500,"internal","could not create event"); return }
	c.JSON(201, gin.H{"event": stored})
}
