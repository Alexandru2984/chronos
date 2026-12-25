package httpapi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/simulation"
	"github.com/chronos-lab/chronos/backend/internal/store"
	"github.com/gin-gonic/gin"
)

type exportDoc struct {
	SchemaVersion int             `json:"schema_version"`
	ExportedAt    time.Time       `json:"exported_at"`
	Universe      store.Universe  `json:"universe"`
	Timelines     []store.Timeline `json:"timelines"`
	Snapshots     []store.Snapshot `json:"snapshots"`
	Events        []store.Event    `json:"events"`
}

func (s *Server) exportUniverse(c *gin.Context) {
	u, ok := s.getUniverseAndCheck(c, c.Param("id"), false)
	if !ok { return }
	timelines, err := s.Store.ListTimelines(c.Request.Context(), u.ID)
	if err != nil { errJSON(c,500,"internal","could not list timelines"); return }
	var allSnaps []store.Snapshot
	var allEvents []store.Event
	for _, tl := range timelines {
		snaps, err := s.Store.ListSnapshots(c.Request.Context(), tl.ID, nil, nil, 10000)
		if err != nil { errJSON(c,500,"internal","could not list snapshots"); return }
		allSnaps = append(allSnaps, snaps...)
		evs, err := s.Store.ListEvents(c.Request.Context(), tl.ID)
		if err != nil { errJSON(c,500,"internal","could not list events"); return }
		allEvents = append(allEvents, evs...)
	}
	// scrub owner info
	u.OwnerID = ""
	u.Permission = ""
	doc := exportDoc{SchemaVersion:1, ExportedAt: time.Now().UTC(), Universe:u, Timelines:timelines, Snapshots:allSnaps, Events:allEvents}
	c.JSON(200, doc)
}

type importReq struct {
	Document json.RawMessage `json:"document"`
}

func (s *Server) importUniverse(c *gin.Context) {
	user := currentUser(c)
	// accept either wrapped {document:...} or raw document
	body, err := c.GetRawData()
	if err != nil { errJSON(c,400,"bad_request","could not read body"); return }
	var doc exportDoc
	// try wrapped
	var wrap struct { Document exportDoc `json:"document"` }
	if err := json.Unmarshal(body, &wrap); err == nil && wrap.Document.Universe.Name != "" {
		doc = wrap.Document
	} else if err := json.Unmarshal(body, &doc); err != nil || doc.Universe.Name == "" {
		errJSON(c,400,"bad_request","invalid import document"); return
	}

	name := strings.TrimSpace(doc.Universe.Name)
	if name == "" { errJSON(c,400,"bad_request","universe name is required"); return }
	initial, err := validateInitialState(doc.Universe.InitialState)
	if err != nil { errJSON(c,400,"bad_request","invalid initial_state: "+err.Error()); return }
	rules, err := normalizeRulesJSON(doc.Universe.Rules)
	if err != nil { errJSON(c,400,"bad_request","invalid rules: "+err.Error()); return }

	// validate timelines: no cycles, unique IDs, fork ticks valid
	tlByID := map[string]store.Timeline{}
	for _, tl := range doc.Timelines {
		if tl.ID == "" { errJSON(c,400,"bad_request","timeline id is required"); return }
		if _, exists := tlByID[tl.ID]; exists { errJSON(c,400,"bad_request","duplicate timeline id"); return }
		tlByID[tl.ID] = tl
	}
	// cycle check
	for _, tl := range doc.Timelines {
		seen := map[string]bool{}
		cur := tl.ParentTimelineID
		for cur != nil && *cur != "" {
			if seen[*cur] { errJSON(c,400,"bad_request","cyclic timeline reference"); return }
			seen[*cur] = true
			p, ok := tlByID[*cur]
			if !ok { break } // parent may be missing? reject
			cur = p.ParentTimelineID
		}
	}
	// validate snapshots reference known timelines and have valid state
	for _, sn := range doc.Snapshots {
		if _, ok := tlByID[sn.TimelineID]; !ok { errJSON(c,400,"bad_request","snapshot references unknown timeline"); return }
		var st simulation.State
		if err := json.Unmarshal(sn.State, &st); err != nil { errJSON(c,400,"bad_request","invalid snapshot state"); return }
		// basic validation
		for _, f := range st.Factions {
			if f.Population < 0 || f.Food < 0 || f.Energy < 0 || f.Materials < 0 { errJSON(c,400,"bad_request","snapshot has negative values"); return }
			if f.Technology < 0 || f.Technology > 1000 || f.Stability < 0 || f.Stability > 1000 { errJSON(c,400,"bad_request","snapshot has out-of-range values"); return }
		}
	}
	// validate events
	for _, ev := range doc.Events {
		if _, ok := tlByID[ev.TimelineID]; !ok { errJSON(c,400,"bad_request","event references unknown timeline"); return }
		// basic validation by converting
		se := simulation.Event{ID:"tmp", Name:ev.Name, Kind: simulation.EventKind(ev.Kind), Priority:ev.Priority}
		if ev.TriggerTick != nil { se.Tick = *ev.TriggerTick }
		if len(ev.Condition) > 0 && string(ev.Condition) != "null" { var cond simulation.Condition; if err := json.Unmarshal(ev.Condition, &cond); err!=nil { errJSON(c,400,"bad_request","invalid event condition"); return }; se.Condition=&cond }
		if len(ev.Effects) > 0 { if err := json.Unmarshal(ev.Effects, &se.Effects); err!=nil { errJSON(c,400,"bad_request","invalid event effects"); return } }
		if err := simulation.ValidateEvent(se); err != nil { errJSON(c,400,"bad_request","invalid event: "+err.Error()); return }
	}

	ctx := c.Request.Context()
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil { errJSON(c,500,"internal","could not start import"); return }
	defer func() { _ = tx.Rollback(ctx) }()

	var newUniverseID string
	err = tx.QueryRow(ctx,
		`INSERT INTO universes (owner_id,name,description,seed,schema_version,initial_state,rules)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		user.ID, name, strings.TrimSpace(doc.Universe.Description), doc.Universe.Seed, 1, initial, rules,
	).Scan(&newUniverseID)
	if err != nil { errJSON(c,500,"internal","could not create universe"); return }

	// map old timeline IDs to new
	tlIDMap := map[string]string{}
	// insert timelines in order: parents first (simple multi-pass)
	remaining := make([]store.Timeline, len(doc.Timelines))
	copy(remaining, doc.Timelines)
	inserted := 0
	for len(remaining) > 0 {
		progress := false
		next := []store.Timeline{}
		for _, tl := range remaining {
			if tl.ParentTimelineID != nil && *tl.ParentTimelineID != "" {
				if _, ok := tlIDMap[*tl.ParentTimelineID]; !ok { next = append(next, tl); continue }
			}
			var parentNew *string
			if tl.ParentTimelineID != nil && *tl.ParentTimelineID != "" {
				v := tlIDMap[*tl.ParentTimelineID]
				parentNew = &v
			}
			var newID string
			tlRules, err := normalizeRulesJSON(tl.Rules)
			if err != nil { tlRules = rules }
			err = tx.QueryRow(ctx,
				`INSERT INTO timelines (universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
				newUniverseID, parentNew, tl.ForkTick, tl.Name, tl.Description, tl.CurrentTick, tl.Status, tl.Seed, tlRules,
			).Scan(&newID)
			if err != nil { errJSON(c,500,"internal","could not import timeline: "+err.Error()); return }
			tlIDMap[tl.ID] = newID
			inserted++
			progress = true
		}
		if !progress { errJSON(c,400,"bad_request","could not resolve timeline hierarchy (missing parent or cycle)"); return }
		remaining = next
	}
	_ = inserted

	for _, sn := range doc.Snapshots {
		newTL := tlIDMap[sn.TimelineID]
		var st simulation.State
		_ = json.Unmarshal(sn.State, &st)
		stateJSON, _ := json.Marshal(st)
		hash, _ := st.Hash()
		if _, err := tx.Exec(ctx,
			`INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4) ON CONFLICT (timeline_id,tick) DO NOTHING`,
			newTL, sn.Tick, stateJSON, hash); err != nil { errJSON(c,500,"internal","could not import snapshot"); return }
	}
	for _, ev := range doc.Events {
		newTL := tlIDMap[ev.TimelineID]
		if _, err := tx.Exec(ctx,
			`INSERT INTO events (timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time,executed_at_tick)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			newTL, ev.Name, ev.Description, ev.Kind, ev.TriggerTick, ev.Condition, ev.Effects, ev.Status, ev.Priority, ev.OneTime, ev.ExecutedAtTick); err != nil {
			errJSON(c,500,"internal","could not import event: "+err.Error()); return }
	}

	// if no timelines imported, create a root timeline
	if len(doc.Timelines) == 0 {
		var tlID string
		err = tx.QueryRow(ctx, `INSERT INTO timelines (universe_id,parent_timeline_id,fork_tick,name,description,current_tick,seed,rules) VALUES ($1,NULL,0,'Root Timeline','Imported root',0,$2,$3) RETURNING id`,
			newUniverseID, doc.Universe.Seed, rules).Scan(&tlID)
		if err != nil { errJSON(c,500,"internal","could not create root timeline"); return }
		var st simulation.State
		_ = json.Unmarshal(initial, &st)
		st.Tick = 0
		b,_ := json.Marshal(st); h,_ := st.Hash()
		if _, err := tx.Exec(ctx, `INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,0,$2,$3)`, tlID, b, h); err != nil { errJSON(c,500,"internal","could not create snapshot"); return }
	}

	if err := tx.Commit(ctx); err != nil { errJSON(c,500,"internal","could not commit import"); return }
	c.JSON(201, gin.H{"universe_id": newUniverseID})
}

func (s *Server) shareUniverse(c *gin.Context) {
	u, ok := s.getUniverseAndCheck(c, c.Param("id"), true)
	if !ok { return }
	var req struct { Email string `json:"email"`; Permission string `json:"permission"` }
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	email := strings.TrimSpace(strings.ToLower(req.Email))
	target, err := s.Store.GetUserByEmail(c.Request.Context(), email)
	if err != nil { errJSON(c,404,"not_found","user not found"); return }
	perm := req.Permission
	if perm == "" { perm = "read" }
	if perm != "read" { errJSON(c,400,"bad_request","only read permission is supported"); return }
	if target.ID == u.OwnerID { errJSON(c,400,"bad_request","owner already has access"); return }
	if err := s.Store.CreateShare(c.Request.Context(), u.ID, target.ID, perm); err != nil { errJSON(c,500,"internal","could not share"); return }
	c.JSON(200, gin.H{"status":"shared"})
}

func (s *Server) listShares(c *gin.Context) {
	_, ok := s.getUniverseAndCheck(c, c.Param("id"), true)
	if !ok { return }
	items, err := s.Store.ListShares(c.Request.Context(), c.Param("id"))
	if err != nil { errJSON(c,500,"internal","could not list shares"); return }
	if items == nil { items = []map[string]any{} }
	c.JSON(200, gin.H{"shares": items})
}

func (s *Server) duplicateUniverse(c *gin.Context) {
	u, ok := s.getUniverseAndCheck(c, c.Param("id"), false)
	if !ok { return }
	user := currentUser(c)
	// simple duplicate: new universe with same initial state/rules, one root timeline at tick 0
	name := u.Name + " (Copy)"
	newU, err := s.Store.CreateUniverse(c.Request.Context(), user.ID, name, u.Description, u.Seed, u.InitialState, u.Rules)
	if err != nil { errJSON(c,500,"internal","could not duplicate universe"); return }
	tl, err := s.Store.CreateTimeline(c.Request.Context(), newU.ID, nil, 0, "Root Timeline", "Duplicated root timeline", u.Seed, u.Rules)
	if err != nil { errJSON(c,500,"internal","could not create timeline"); return }
	var st simulation.State
	_ = json.Unmarshal(u.InitialState, &st); st.Tick = 0
	b,_ := json.Marshal(st); h,_ := st.Hash()
	if _, err := s.Store.CreateSnapshot(c.Request.Context(), tl.ID, 0, b, h); err != nil { errJSON(c,500,"internal","could not create snapshot"); return }
	c.JSON(201, gin.H{"universe": newU, "root_timeline": tl})
}
