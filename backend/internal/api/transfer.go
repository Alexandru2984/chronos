package api

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"chronos/internal/sim"
)

// Export document (versioned JSON). Contains no credentials or tokens.
type exportDoc struct {
	SchemaVersion int `json:"schema_version"`
	Universe      struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Seed        int64  `json:"seed"`
	} `json:"universe"`
	Factions []exportFaction `json:"factions"`
	Relationships []sim.Relationship `json:"relationships"`
	Timelines []exportTimeline `json:"timelines"`
	Events    []exportEvent    `json:"events"`
	Executions []exportExecution `json:"executions"`
	Snapshots []exportSnapshot `json:"snapshots"`
}

type exportFaction struct {
	ID                     string `json:"id"`
	Name                   string `json:"name"`
	Description            string `json:"description"`
	Population             int64  `json:"population"`
	Food                   int64  `json:"food"`
	Energy                 int64  `json:"energy"`
	Materials              int64  `json:"materials"`
	Technology             int64  `json:"technology"`
	Stability              int64  `json:"stability"`
	ProductionModifierBps  int64  `json:"production_modifier_bps"`
	ConsumptionModifierBps int64  `json:"consumption_modifier_bps"`
}

type exportTimeline struct {
	ID          string    `json:"id"`
	ParentID    *string   `json:"parent_id"`
	ForkTick    int64     `json:"fork_tick"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CurrentTick int64     `json:"current_tick"`
	Status      string    `json:"status"`
	Rules       sim.Rules `json:"rules"`
}

type exportEvent struct {
	ID          string          `json:"id"`
	TimelineID  string          `json:"timeline_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Kind        string          `json:"kind"`
	Priority    int64           `json:"priority"`
	Enabled     bool            `json:"enabled"`
	Trigger     sim.EventTrigger `json:"trigger"`
	Effects     []sim.EventEffect `json:"effects"`
}

type exportExecution struct {
	EventID    string `json:"event_id"`
	TimelineID string `json:"timeline_id"`
	Tick       int64  `json:"tick"`
}

type exportSnapshot struct {
	TimelineID string    `json:"timeline_id"`
	Tick       int64     `json:"tick"`
	State      sim.State `json:"state"`
	StateHash  string    `json:"state_hash"`
}

func (s *Server) buildExport(c *gin.Context, universeID string) (exportDoc, bool) {
	u, _, ok := s.universeForUser(c, universeID)
	if !ok {
		return exportDoc{}, false
	}
	ctx := c.Request.Context()
	doc := exportDoc{SchemaVersion: 1}
	doc.Universe.Name = u.Name
	doc.Universe.Description = u.Description
	doc.Universe.Seed = u.Seed

	factions, err := s.Store.ListFactions(ctx, universeID)
	if err != nil {
		internalErr(c, err)
		return doc, false
	}
	for _, f := range factions {
		doc.Factions = append(doc.Factions, exportFaction{
			ID: f.ID, Name: f.Name, Description: f.Description, Population: f.Population, Food: f.Food,
			Energy: f.Energy, Materials: f.Materials, Technology: f.Technology, Stability: f.Stability,
			ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps,
		})
	}
	rels, err := s.Store.ListRelationships(ctx, universeID)
	if err != nil {
		internalErr(c, err)
		return doc, false
	}
	for _, r := range rels {
		doc.Relationships = append(doc.Relationships, sim.Relationship{
			SourceFactionID: r.SourceFactionID, TargetFactionID: r.TargetFactionID, Score: r.Score, Status: r.Status,
		})
	}
	timelines, err := s.Store.ListTimelines(ctx, universeID)
	if err != nil {
		internalErr(c, err)
		return doc, false
	}
	for _, tl := range timelines {
		doc.Timelines = append(doc.Timelines, exportTimeline{
			ID: tl.ID, ParentID: tl.ParentID, ForkTick: tl.ForkTick, Name: tl.Name,
			Description: tl.Description, CurrentTick: tl.CurrentTick, Status: tl.Status, Rules: tl.Rules,
		})
		events, err := s.Store.ListEvents(ctx, tl.ID)
		if err != nil {
			internalErr(c, err)
			return doc, false
		}
		for _, ev := range events {
			doc.Events = append(doc.Events, exportEvent{
				ID: ev.ID, TimelineID: tl.ID, Name: ev.Name, Description: ev.Description, Kind: ev.Kind,
				Priority: ev.Priority, Enabled: ev.Enabled, Trigger: ev.Trigger, Effects: ev.Effects,
			})
		}
		execs, err := s.Store.ListExecutions(ctx, tl.ID)
		if err != nil {
			internalErr(c, err)
			return doc, false
		}
		for _, e := range execs {
			doc.Executions = append(doc.Executions, exportExecution{EventID: e.EventID, TimelineID: tl.ID, Tick: e.Tick})
		}
		ticks, err := s.Store.ListSnapshotTicks(ctx, tl.ID)
		if err != nil {
			internalErr(c, err)
			return doc, false
		}
		for _, t := range ticks {
			sn, err := s.Store.SnapshotAt(ctx, tl.ID, t)
			if err != nil {
				internalErr(c, err)
				return doc, false
			}
			doc.Snapshots = append(doc.Snapshots, exportSnapshot{TimelineID: tl.ID, Tick: t, State: sn.State, StateHash: sn.StateHash})
		}
	}
	if doc.Factions == nil {
		doc.Factions = []exportFaction{}
	}
	if doc.Relationships == nil {
		doc.Relationships = []sim.Relationship{}
	}
	if doc.Timelines == nil {
		doc.Timelines = []exportTimeline{}
	}
	if doc.Events == nil {
		doc.Events = []exportEvent{}
	}
	if doc.Executions == nil {
		doc.Executions = []exportExecution{}
	}
	if doc.Snapshots == nil {
		doc.Snapshots = []exportSnapshot{}
	}
	return doc, true
}

func (s *Server) exportUniverse(c *gin.Context) {
	doc, ok := s.buildExport(c, c.Param("id"))
	if !ok {
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"chronos-universe-%s.json\"", c.Param("id")))
	c.JSON(200, doc)
}

// validateImportDoc checks an import document structurally.
func validateImportDoc(doc exportDoc) error {
	if doc.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema_version %d (expected 1)", doc.SchemaVersion)
	}
	if strings.TrimSpace(doc.Universe.Name) == "" || len(doc.Universe.Name) > 200 {
		return fmt.Errorf("universe name must be 1..200 characters")
	}
	if len(doc.Factions) == 0 {
		return fmt.Errorf("document must contain at least one faction")
	}
	if len(doc.Factions) > 200 {
		return fmt.Errorf("too many factions")
	}
	factionSet := map[string]bool{}
	for _, f := range doc.Factions {
		if f.ID == "" || factionSet[f.ID] {
			return fmt.Errorf("duplicate or missing faction id")
		}
		factionSet[f.ID] = true
		if f.Name == "" || len(f.Name) > 200 {
			return fmt.Errorf("faction name invalid")
		}
		fs := sim.FactionState{ID: f.ID, Population: f.Population, Food: f.Food, Energy: f.Energy,
			Materials: f.Materials, Technology: f.Technology, Stability: f.Stability,
			ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps}
		if err := sim.ValidateFactionState(fs); err != nil {
			return err
		}
	}
	relSeen := map[string]bool{}
	for _, r := range doc.Relationships {
		if !factionSet[r.SourceFactionID] || !factionSet[r.TargetFactionID] {
			return fmt.Errorf("relationship references unknown faction")
		}
		if r.SourceFactionID == r.TargetFactionID {
			return fmt.Errorf("relationship source equals target")
		}
		key := r.SourceFactionID + "->" + r.TargetFactionID
		if relSeen[key] {
			return fmt.Errorf("duplicate relationship")
		}
		relSeen[key] = true
		if r.Score < -100 || r.Score > 100 {
			return fmt.Errorf("relationship score out of range")
		}
	}
	if len(doc.Timelines) == 0 {
		return fmt.Errorf("document must contain at least one timeline")
	}
	tlSet := map[string]exportTimeline{}
	roots := 0
	for _, tl := range doc.Timelines {
		if tl.ID == "" {
			return fmt.Errorf("timeline missing id")
		}
		if _, dup := tlSet[tl.ID]; dup {
			return fmt.Errorf("duplicate timeline id")
		}
		tlSet[tl.ID] = tl
		if tl.ParentID == nil {
			roots++
			if tl.ForkTick != 0 {
				return fmt.Errorf("root timeline fork_tick must be 0")
			}
		}
		if tl.Status != "active" && tl.Status != "archived" {
			return fmt.Errorf("timeline %s: invalid status", tl.ID)
		}
		if tl.CurrentTick < tl.ForkTick {
			return fmt.Errorf("timeline %s: current_tick before fork_tick", tl.ID)
		}
		if err := sim.ValidateRules(tl.Rules); err != nil {
			return fmt.Errorf("timeline %s rules: %w", tl.ID, err)
		}
	}
	if roots == 0 {
		return fmt.Errorf("document has no root timeline")
	}
	// Cycle check + parent existence.
	for _, tl := range doc.Timelines {
		seen := map[string]bool{}
		cur := tl
		for cur.ParentID != nil {
			pid := *cur.ParentID
			if seen[pid] {
				return fmt.Errorf("cyclic timeline parent chain")
			}
			seen[pid] = true
			parent, exists := tlSet[pid]
			if !exists {
				return fmt.Errorf("timeline references unknown parent")
			}
			cur = parent
		}
	}
	// Events.
	eventSet := map[string]bool{}
	for _, ev := range doc.Events {
		if ev.ID == "" || eventSet[ev.ID] {
			return fmt.Errorf("duplicate or missing event id")
		}
		eventSet[ev.ID] = true
		if _, ok := tlSet[ev.TimelineID]; !ok {
			return fmt.Errorf("event references unknown timeline")
		}
		simEv := sim.Event{ID: ev.ID, Name: ev.Name, Description: ev.Description, Kind: ev.Kind,
			Priority: ev.Priority, Enabled: ev.Enabled, Trigger: ev.Trigger, Effects: ev.Effects}
		// Predicate faction refs: validate existence where present.
		for _, cond := range ev.Trigger.Predicate.Conditions {
			if cond.Field != "tick" && cond.FactionID != "" && !factionSet[cond.FactionID] {
				return fmt.Errorf("event %s predicate references unknown faction", ev.ID)
			}
			if cond.Field == "relationship" && cond.TargetFactionID != "" && !factionSet[cond.TargetFactionID] {
				return fmt.Errorf("event %s predicate references unknown target faction", ev.ID)
			}
		}
		if err := sim.ValidateEvent(simEv, factionSet); err != nil {
			return fmt.Errorf("event %s: %w", ev.ID, err)
		}
	}
	for _, ex := range doc.Executions {
		if !eventSet[ex.EventID] {
			return fmt.Errorf("execution references unknown event")
		}
		if _, ok := tlSet[ex.TimelineID]; !ok {
			return fmt.Errorf("execution references unknown timeline")
		}
	}
	// Snapshots: states valid, hashes recompute, required ticks present.
	snapTicks := map[string]map[int64]bool{}
	for _, sn := range doc.Snapshots {
		tl, exists := tlSet[sn.TimelineID]
		if !exists {
			return fmt.Errorf("snapshot references unknown timeline")
		}
		if sn.State.Tick != sn.Tick {
			return fmt.Errorf("snapshot tick mismatch")
		}
		if err := sim.ValidateState(sn.State); err != nil {
			return fmt.Errorf("snapshot %s@%d: %w", sn.TimelineID, sn.Tick, err)
		}
		// Every snapshot faction must be a known faction.
		for _, f := range sn.State.Factions {
			if !factionSet[f.ID] {
				return fmt.Errorf("snapshot references unknown faction %q", f.ID)
			}
		}
		h, err := sim.Hash(sn.State)
		if err != nil {
			return err
		}
		if h != sn.StateHash {
			return fmt.Errorf("snapshot %s@%d state_hash mismatch (tampered document)", sn.TimelineID, sn.Tick)
		}
		if snapTicks[sn.TimelineID] == nil {
			snapTicks[sn.TimelineID] = map[int64]bool{}
		}
		if snapTicks[sn.TimelineID][sn.Tick] {
			return fmt.Errorf("duplicate snapshot")
		}
		snapTicks[sn.TimelineID][sn.Tick] = true
		_ = tl
	}
	for _, tl := range doc.Timelines {
		m := snapTicks[tl.ID]
		if m == nil || !m[tl.ForkTick] {
			return fmt.Errorf("timeline %s missing snapshot at fork_tick", tl.ID)
		}
		if !m[tl.CurrentTick] {
			return fmt.Errorf("timeline %s missing snapshot at current_tick", tl.ID)
		}
	}
	return nil
}

// remapEffect rewrites faction ids in an effect via mapping.
func remapID(old string, m map[string]string) string {
	if v, ok := m[old]; ok {
		return v
	}
	return old
}

func (s *Server) importInto(c *gin.Context, ownerID string, doc exportDoc) (string, string, bool) {
	if err := validateImportDoc(doc); err != nil {
		badRequest(c, err.Error())
		return "", "", false
	}
	ctx := c.Request.Context()
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		internalErr(c, err)
		return "", "", false
	}
	defer tx.Rollback(ctx) //nolint

	var universeID string
	err = tx.QueryRow(ctx,
		`INSERT INTO universes(owner_id,name,description,seed,schema_version) VALUES($1,$2,$3,$4,1) RETURNING id`,
		ownerID, doc.Universe.Name, doc.Universe.Description, doc.Universe.Seed).Scan(&universeID)
	if err != nil {
		internalErr(c, err)
		return "", "", false
	}
	factionMap := map[string]string{}
	for _, f := range doc.Factions {
		var newID string
		err := tx.QueryRow(ctx,
			`INSERT INTO factions(universe_id,name,description,population,food,energy,materials,technology,stability,production_modifier_bps,consumption_modifier_bps)
			 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			universeID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability,
			f.ProductionModifierBps, f.ConsumptionModifierBps).Scan(&newID)
		if err != nil {
			internalErr(c, err)
			return "", "", false
		}
		factionMap[f.ID] = newID
	}
	for _, r := range doc.Relationships {
		if _, err := tx.Exec(ctx,
			`INSERT INTO relationships(universe_id,source_faction_id,target_faction_id,score) VALUES($1,$2,$3,$4)`,
			universeID, factionMap[r.SourceFactionID], factionMap[r.TargetFactionID], r.Score); err != nil {
			internalErr(c, err)
			return "", "", false
		}
	}
	// Timelines in parent-before-child order (BFS layers).
	timelineMap := map[string]string{}
	remaining := append([]exportTimeline(nil), doc.Timelines...)
	inserted := map[string]bool{}
	var rootID string
	for len(remaining) > 0 {
		progress := false
		next := []exportTimeline{}
		for _, tl := range remaining {
			if tl.ParentID != nil && !inserted[*tl.ParentID] {
				next = append(next, tl)
				continue
			}
			rulesJSON, _ := marshalRulesJSON(tl.Rules)
			var parentSQL any
			if tl.ParentID != nil {
				parentSQL = timelineMap[*tl.ParentID]
			}
			var newID string
			err := tx.QueryRow(ctx,
				`INSERT INTO timelines(universe_id,parent_id,fork_tick,name,description,current_tick,status,rules) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
				universeID, parentSQL, tl.ForkTick, tl.Name, tl.Description, tl.CurrentTick, tl.Status, rulesJSON).Scan(&newID)
			if err != nil {
				internalErr(c, err)
				return "", "", false
			}
			timelineMap[tl.ID] = newID
			inserted[tl.ID] = true
			if tl.ParentID == nil && rootID == "" {
				rootID = newID
			}
			progress = true
		}
		if !progress {
			badRequest(c, "cyclic timeline references")
			return "", "", false
		}
		remaining = next
	}
	// Events (remap faction refs inside triggers/effects).
	eventMap := map[string]string{}
	for _, ev := range doc.Events {
		simEv := sim.Event{Name: ev.Name, Description: ev.Description, Kind: ev.Kind, Priority: ev.Priority,
			Enabled: ev.Enabled, Trigger: ev.Trigger, Effects: append([]sim.EventEffect(nil), ev.Effects...)}
		for i := range simEv.Trigger.Predicate.Conditions {
			cond := &simEv.Trigger.Predicate.Conditions[i]
			cond.FactionID = remapID(cond.FactionID, factionMap)
			cond.TargetFactionID = remapID(cond.TargetFactionID, factionMap)
		}
		for i := range simEv.Effects {
			simEv.Effects[i].FactionID = remapID(simEv.Effects[i].FactionID, factionMap)
			simEv.Effects[i].TargetFactionID = remapID(simEv.Effects[i].TargetFactionID, factionMap)
		}
		// Conditional rule predicates inside timeline rules also remap below via snapshot states; embedded def only here.
		defBytes, _ := marshalJSON(simEv)
		var newID string
		err := tx.QueryRow(ctx,
			`INSERT INTO events(timeline_id,universe_id,name,description,kind,priority,enabled,definition) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			timelineMap[ev.TimelineID], universeID, ev.Name, ev.Description, ev.Kind, ev.Priority, ev.Enabled, defBytes).Scan(&newID)
		if err != nil {
			internalErr(c, err)
			return "", "", false
		}
		eventMap[ev.ID] = newID
	}
	// Remap conditional-rule predicate faction refs in timeline rules: rules were
	// inserted with old ids. Fix by updating timelines whose rules reference factions.
	for _, tl := range doc.Timelines {
		changed := false
		rules := tl.Rules
		for i := range rules.ConditionalRules {
			for j := range rules.ConditionalRules[i].Predicate.Conditions {
				cond := &rules.ConditionalRules[i].Predicate.Conditions[j]
				if nv, ok := factionMap[cond.FactionID]; ok {
					cond.FactionID = nv
					changed = true
				}
				if nv, ok := factionMap[cond.TargetFactionID]; ok {
					cond.TargetFactionID = nv
					changed = true
				}
			}
		}
		if changed {
			rulesJSON, _ := marshalRulesJSON(rules)
			if _, err := tx.Exec(ctx, `UPDATE timelines SET rules=$2 WHERE id=$1`, timelineMap[tl.ID], rulesJSON); err != nil {
				internalErr(c, err)
				return "", "", false
			}
		}
	}
	for _, ex := range doc.Executions {
		if _, err := tx.Exec(ctx,
			`INSERT INTO event_executions(event_id,timeline_id,tick) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`,
			eventMap[ex.EventID], timelineMap[ex.TimelineID], ex.Tick); err != nil {
			internalErr(c, err)
			return "", "", false
		}
	}
	for _, sn := range doc.Snapshots {
		st := sn.State
		for i := range st.Factions {
			st.Factions[i].ID = remapID(st.Factions[i].ID, factionMap)
		}
		for i := range st.Relationships {
			st.Relationships[i].SourceFactionID = remapID(st.Relationships[i].SourceFactionID, factionMap)
			st.Relationships[i].TargetFactionID = remapID(st.Relationships[i].TargetFactionID, factionMap)
		}
		// Hash must be recomputed over remapped ids (faction ids are part of canonical state).
		h, _ := sim.Hash(st)
		stateJSON, _ := marshalJSON(st)
		if _, err := tx.Exec(ctx,
			`INSERT INTO snapshots(timeline_id,tick,state,state_hash) VALUES($1,$2,$3,$4)`,
			timelineMap[sn.TimelineID], sn.Tick, stateJSON, h); err != nil {
			internalErr(c, err)
			return "", "", false
		}
	}
	if err := tx.Commit(ctx); err != nil {
		internalErr(c, err)
		return "", "", false
	}
	return universeID, rootID, true
}

func (s *Server) importUniverse(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	var doc exportDoc
	if err := c.ShouldBindJSON(&doc); err != nil {
		badRequest(c, "invalid JSON document")
		return
	}
	universeID, rootID, ok := s.importInto(c, uid, doc)
	if !ok {
		return
	}
	u, err := s.Store.UniverseByID(c.Request.Context(), universeID)
	if err != nil {
		internalErr(c, err)
		return
	}
	u.Role = "owner"
	c.JSON(201, gin.H{"universe": u, "timeline_id": rootID})
}

func (s *Server) duplicateUniverse(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	doc, okB := s.buildExport(c, c.Param("id"))
	if !okB {
		return
	}
	// Only owner may duplicate (reader export is allowed for backup, but
	// duplication creates owned content; require owner).
	role := ""
	if u, r, err := s.Store.UniverseAccess(c.Request.Context(), c.Param("id"), uid); err == nil {
		_ = u
		role = r
	}
	if role != "owner" {
		forbidden(c, "only the owner can duplicate a universe")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.Name) != "" {
		doc.Universe.Name = strings.TrimSpace(req.Name)
	} else {
		doc.Universe.Name = doc.Universe.Name + " (copy)"
	}
	universeID, rootID, okI := s.importInto(c, uid, doc)
	if !okI {
		return
	}
	u, err := s.Store.UniverseByID(c.Request.Context(), universeID)
	if err != nil {
		internalErr(c, err)
		return
	}
	u.Role = "owner"
	c.JSON(201, gin.H{"universe": u, "timeline_id": rootID})
}
