package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/engine"
)

// ExportFormat and ExportSchemaVersion identify Chronos export documents.
const (
	ExportFormat        = "chronos.universe"
	ExportSchemaVersion = 1
)

// ExportDocument is a versioned, self-contained universe export.
type ExportDocument struct {
	Format        string           `json:"format"`
	SchemaVersion int              `json:"schema_version"`
	ExportedAt    time.Time        `json:"exported_at"`
	Universe      ExportUniverse   `json:"universe"`
	Timelines     []ExportTimeline `json:"timelines"`
}

// ExportUniverse contains universe-level definition data.
type ExportUniverse struct {
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	Seed          int64               `json:"seed"`
	SchemaVersion int                 `json:"schema_version"`
	Rules         engine.Rules        `json:"rules"`
	Factions      []FactionInput      `json:"factions"`
	Relationships []RelationshipInput `json:"relationships"`
}

// ExportTimeline contains one timeline with snapshots, events and executions.
type ExportTimeline struct {
	Ref         string             `json:"ref"`
	ParentRef   *string            `json:"parent_ref"`
	ForkTick    int64              `json:"fork_tick"`
	BaseTick    int64              `json:"base_tick"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	CurrentTick int64              `json:"current_tick"`
	Config      engine.Rules       `json:"config"`
	Status      string             `json:"status"`
	Events      []engine.Event     `json:"events"`
	Executions  []EventExecution   `json:"executions"`
	Snapshots   []ExportSnapshot   `json:"snapshots"`
}

// ExportSnapshot is a snapshot inside an export document.
type ExportSnapshot struct {
	Tick      int64        `json:"tick"`
	State     engine.State `json:"state"`
	StateHash string       `json:"state_hash"`
}

// ExportUniverse builds a complete export document for a universe.
func (s *Store) ExportUniverse(ctx context.Context, universeID uuid.UUID) (ExportDocument, error) {
	u, err := s.GetUniverse(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	var initCfg InitialConfig
	if err := json.Unmarshal(u.Config, &initCfg); err != nil {
		return ExportDocument{}, err
	}
	factions, err := s.ListFactions(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	rels, err := s.ListRelationships(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	timelines, err := s.ListTimelines(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	doc := ExportDocument{
		Format:        ExportFormat,
		SchemaVersion: ExportSchemaVersion,
		ExportedAt:    time.Now().UTC(),
		Universe: ExportUniverse{
			Name:          u.Name,
			Description:   u.Description,
			Seed:          u.Seed,
			SchemaVersion: u.SchemaVersion,
			Rules:         initCfg.Rules,
			Factions:      make([]FactionInput, 0, len(factions)),
			Relationships: make([]RelationshipInput, 0, len(rels)),
		},
		Timelines: make([]ExportTimeline, 0, len(timelines)),
	}
	for _, f := range factions {
		doc.Universe.Factions = append(doc.Universe.Factions, FactionInput{
			StableID: f.StableID, Name: f.Name, Description: f.Description,
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}
	for _, r := range rels {
		doc.Universe.Relationships = append(doc.Universe.Relationships, RelationshipInput{Source: r.SourceStableID, Target: r.TargetStableID, Score: r.Score})
	}
	refByID := map[uuid.UUID]string{}
	refByIDRoot := ""
	for _, t := range timelines {
		if t.ParentTimelineID == nil {
			refByID[t.ID] = "root"
			refByIDRoot = "root"
		}
	}
	branchCount := 0
	for _, t := range timelines {
		if t.ParentTimelineID == nil {
			continue
		}
		branchCount++
		refByID[t.ID] = fmt.Sprintf("branch-%d", branchCount)
	}
	_ = refByIDRoot
	for _, t := range timelines {
		snaps, err := s.ListSnapshots(ctx, t.ID, 0, 1<<62, 0, true)
		if err != nil {
			return ExportDocument{}, err
		}
		exportSnaps := make([]ExportSnapshot, 0, len(snaps))
		for _, sn := range snaps {
			if sn.State == nil {
				continue
			}
			exportSnaps = append(exportSnaps, ExportSnapshot{Tick: sn.Tick, State: *sn.State, StateHash: sn.StateHash})
		}
		evs, err := s.ListEvents(ctx, t.ID)
		if err != nil {
			return ExportDocument{}, err
		}
		exportEvents := make([]engine.Event, 0, len(evs))
		for _, ev := range evs {
			exportEvents = append(exportEvents, ev.Event)
		}
		execs, err := s.ListExecutions(ctx, t.ID)
		if err != nil {
			return ExportDocument{}, err
		}
		var parentRef *string
		if t.ParentTimelineID != nil {
			ref := refByID[*t.ParentTimelineID]
			parentRef = &ref
		}
		doc.Timelines = append(doc.Timelines, ExportTimeline{
			Ref: refByID[t.ID], ParentRef: parentRef,
			ForkTick: t.ForkTick, BaseTick: t.BaseTick,
			Name: t.Name, Description: t.Description, CurrentTick: t.CurrentTick,
			Config: t.Config, Status: t.Status,
			Events: exportEvents, Executions: execs, Snapshots: exportSnaps,
		})
	}
	// Root timeline first for readability.
	sort.SliceStable(doc.Timelines, func(i, j int) bool {
		if doc.Timelines[i].ParentRef == nil {
			return true
		}
		if doc.Timelines[j].ParentRef == nil {
			return false
		}
		return doc.Timelines[i].Ref < doc.Timelines[j].Ref
	})
	return doc, nil
}

// ValidateExportDocument checks structure, references, values, hashes and event history.
func ValidateExportDocument(doc *ExportDocument) error {
	if doc == nil {
		return fmt.Errorf("%w: document is empty", ErrInvalid)
	}
	if doc.Format != ExportFormat {
		return fmt.Errorf("%w: format must be %q", ErrInvalid, ExportFormat)
	}
	if doc.SchemaVersion != ExportSchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %d", ErrInvalid, doc.SchemaVersion)
	}
	u := doc.Universe
	if len(strings.TrimSpace(u.Name)) < 1 || len(u.Name) > 120 {
		return fmt.Errorf("%w: universe name must be between 1 and 120 characters", ErrInvalid)
	}
	if len(u.Description) > 10000 {
		return fmt.Errorf("%w: universe description is too long", ErrInvalid)
	}
	if u.SchemaVersion != 0 && u.SchemaVersion != engine.SchemaVersion {
		return fmt.Errorf("%w: unsupported universe schema_version %d", ErrInvalid, u.SchemaVersion)
	}
	if len(u.Factions) == 0 {
		return fmt.Errorf("%w: universe must contain at least one faction", ErrInvalid)
	}
	if len(u.Factions) > 100 {
		return fmt.Errorf("%w: too many factions", ErrInvalid)
	}
	if err := engine.ValidateRules(u.Rules); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	initialState := StateFromInputs(u.Factions, u.Relationships, u.Seed)
	if err := engine.ValidateState(&initialState); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	initialHash, err := engine.HashState(initialState)
	if err != nil {
		return err
	}
	if len(doc.Timelines) == 0 {
		return fmt.Errorf("%w: at least one timeline is required", ErrInvalid)
	}
	if len(doc.Timelines) > 100 {
		return fmt.Errorf("%w: too many timelines", ErrInvalid)
	}
	byRef := map[string]*ExportTimeline{}
	roots := 0
	for i := range doc.Timelines {
		t := &doc.Timelines[i]
		if !engine.ValidStableID(t.Ref) {
			return fmt.Errorf("%w: timeline ref %q is invalid", ErrInvalid, t.Ref)
		}
		if _, exists := byRef[t.Ref]; exists {
			return fmt.Errorf("%w: duplicate timeline ref %q", ErrInvalid, t.Ref)
		}
		byRef[t.Ref] = t
		if t.ParentRef == nil {
			roots++
		}
		if len(strings.TrimSpace(t.Name)) < 1 || len(t.Name) > 120 {
			return fmt.Errorf("%w: timeline %q name is invalid", ErrInvalid, t.Ref)
		}
		if t.Status != "" && t.Status != "active" && t.Status != "archived" {
			return fmt.Errorf("%w: timeline %q has invalid status", ErrInvalid, t.Ref)
		}
		if err := engine.ValidateRules(t.Config); err != nil {
			return fmt.Errorf("%w: timeline %q config: %v", ErrInvalid, t.Ref, err)
		}
		if t.CurrentTick < 0 {
			return fmt.Errorf("%w: timeline %q current_tick must be >= 0", ErrInvalid, t.Ref)
		}
		if t.ParentRef == nil {
			if t.ForkTick != 0 || t.BaseTick != 0 {
				return fmt.Errorf("%w: root timeline %q must have fork_tick=0 and base_tick=0", ErrInvalid, t.Ref)
			}
		} else {
			if *t.ParentRef == t.Ref {
				return fmt.Errorf("%w: timeline %q cannot be its own parent", ErrInvalid, t.Ref)
			}
			if _, ok := byRef[*t.ParentRef]; !ok {
				return fmt.Errorf("%w: timeline %q references unknown parent %q", ErrInvalid, t.Ref, *t.ParentRef)
			}
			if t.ForkTick < 0 || t.BaseTick != t.ForkTick {
				return fmt.Errorf("%w: timeline %q has invalid fork_tick/base_tick", ErrInvalid, t.Ref)
			}
		}
		hashByTick := map[int64]string{}
		for j, sn := range t.Snapshots {
			if sn.Tick != int64(j) {
				return fmt.Errorf("%w: timeline %q snapshots must be contiguous from tick 0", ErrInvalid, t.Ref)
			}
			if sn.State.Tick != sn.Tick {
				return fmt.Errorf("%w: timeline %q snapshot tick mismatch at %d", ErrInvalid, t.Ref, sn.Tick)
			}
			if err := engine.ValidateState(&sn.State); err != nil {
				return fmt.Errorf("%w: timeline %q snapshot %d: %v", ErrInvalid, t.Ref, sn.Tick, err)
			}
			h, err := engine.HashState(sn.State)
			if err != nil {
				return err
			}
			if h != sn.StateHash {
				return fmt.Errorf("%w: timeline %q snapshot %d hash mismatch", ErrInvalid, t.Ref, sn.Tick)
			}
			hashByTick[sn.Tick] = h
		}
		if int64(len(t.Snapshots)) != t.CurrentTick+1 {
			return fmt.Errorf("%w: timeline %q must have snapshots for ticks 0..%d", ErrInvalid, t.Ref, t.CurrentTick)
		}
		if hashByTick[0] != initialHash {
			return fmt.Errorf("%w: timeline %q tick 0 does not match universe initial state", ErrInvalid, t.Ref)
		}
		// Events and execution history.
		factionIDs := map[string]bool{}
		for _, f := range u.Factions {
			factionIDs[f.StableID] = true
		}
		eventByID := map[string]engine.Event{}
		for k := range t.Events {
			ev := t.Events[k]
			if err := engine.ValidateEvent(ev, 0); err != nil {
				return fmt.Errorf("%w: timeline %q event %q: %v", ErrInvalid, t.Ref, ev.ID, err)
			}
			if ev.TargetFactionID != "" && ev.TargetFactionID != "*" && !factionIDs[ev.TargetFactionID] {
				return fmt.Errorf("%w: timeline %q event %q targets unknown faction %q", ErrInvalid, t.Ref, ev.ID, ev.TargetFactionID)
			}
			if ev.Condition != nil {
				if err := validateConditionFactions(*ev.Condition, factionIDs); err != nil {
					return fmt.Errorf("%w: timeline %q event %q: %v", ErrInvalid, t.Ref, ev.ID, err)
				}
			}
			if ev.CreatedAtTick < 0 || ev.CreatedAtTick > t.CurrentTick {
				return fmt.Errorf("%w: timeline %q event %q created_at_tick is invalid", ErrInvalid, t.Ref, ev.ID)
			}
			if _, dup := eventByID[ev.ID]; dup {
				return fmt.Errorf("%w: timeline %q has duplicate event id %q", ErrInvalid, t.Ref, ev.ID)
			}
			eventByID[ev.ID] = ev
		}
		seenExec := map[string]bool{}
		onceCount := map[string]int{}
		for _, ex := range t.Executions {
			if ex.Tick < 0 || ex.Tick > t.CurrentTick {
				return fmt.Errorf("%w: timeline %q execution tick out of range", ErrInvalid, t.Ref)
			}
			ev, ok := eventByID[ex.EventStableID]
			if !ok {
				return fmt.Errorf("%w: timeline %q execution references unknown event %q", ErrInvalid, t.Ref, ex.EventStableID)
			}
			key := fmt.Sprintf("%s@%d", ex.EventStableID, ex.Tick)
			if seenExec[key] {
				return fmt.Errorf("%w: timeline %q has duplicate execution %s", ErrInvalid, t.Ref, key)
			}
			seenExec[key] = true
			if ex.Tick <= ev.CreatedAtTick {
				return fmt.Errorf("%w: timeline %q event %q executed before it existed", ErrInvalid, t.Ref, ex.EventStableID)
			}
			if ev.TriggerType == engine.TriggerScheduled {
				if ev.IsOneTime() && ex.Tick != ev.ScheduledTick {
					return fmt.Errorf("%w: timeline %q scheduled event %q executed at wrong tick", ErrInvalid, t.Ref, ex.EventStableID)
				}
			}
			if ev.IsOneTime() {
				onceCount[ex.EventStableID]++
				if onceCount[ex.EventStableID] > 1 {
					return fmt.Errorf("%w: timeline %q one-time event %q executed more than once", ErrInvalid, t.Ref, ex.EventStableID)
				}
			}
		}
	}
	if roots != 1 {
		return fmt.Errorf("%w: exactly one root timeline is required", ErrInvalid)
	}
	// Acyclic parent chain and fork consistency.
	for ref := range byRef {
		seen := map[string]bool{}
		cur := byRef[ref]
		depth := 0
		for cur.ParentRef != nil {
			if seen[cur.Ref] {
				return fmt.Errorf("%w: cyclic timeline reference involving %q", ErrInvalid, ref)
			}
			seen[cur.Ref] = true
			depth++
			if depth > len(byRef) {
				return fmt.Errorf("%w: cyclic timeline reference involving %q", ErrInvalid, ref)
			}
			cur = byRef[*cur.ParentRef]
		}
	}
	// Fork snapshots must match parent history up to fork tick.
	for ref, t := range byRef {
		if t.ParentRef == nil {
			continue
		}
		parent := byRef[*t.ParentRef]
		if t.ForkTick > parent.CurrentTick {
			return fmt.Errorf("%w: timeline %q fork_tick %d exceeds parent current_tick %d", ErrInvalid, ref, t.ForkTick, parent.CurrentTick)
		}
		if t.ForkTick >= int64(len(parent.Snapshots)) {
			return fmt.Errorf("%w: timeline %q fork_tick %d has no parent snapshot", ErrInvalid, ref, t.ForkTick)
		}
		for tick := int64(0); tick <= t.ForkTick; tick++ {
			if t.Snapshots[tick].StateHash != parent.Snapshots[tick].StateHash {
				return fmt.Errorf("%w: timeline %q does not match parent history at tick %d", ErrInvalid, ref, tick)
			}
		}
	}
	return nil
}

func validateConditionFactions(c engine.Condition, factionIDs map[string]bool) error {
	switch c.Type {
	case "comparison":
		if c.Metric == "relationship_score" {
			if !factionIDs[c.Source] {
				return fmt.Errorf("condition references unknown source faction %q", c.Source)
			}
			if !factionIDs[c.Target] {
				return fmt.Errorf("condition references unknown target faction %q", c.Target)
			}
		} else if c.FactionID != "" && c.FactionID != "*" && !factionIDs[c.FactionID] {
			return fmt.Errorf("condition references unknown faction %q", c.FactionID)
		}
	case "group":
		for _, child := range c.Conditions {
			if err := validateConditionFactions(child, factionIDs); err != nil {
				return err
			}
		}
	}
	return nil
}

// ImportUniverse validates and transactionally imports an export document as a new universe.
func (s *Store) ImportUniverse(ctx context.Context, ownerID uuid.UUID, doc *ExportDocument) (Universe, error) {
	if err := ValidateExportDocument(doc); err != nil {
		return Universe{}, err
	}
	var out Universe
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		newID := uuid.New()
		cfgJSON, err := json.Marshal(InitialConfig{Rules: doc.Universe.Rules})
		if err != nil {
			return err
		}
		schemaVersion := doc.Universe.SchemaVersion
		if schemaVersion == 0 {
			schemaVersion = engine.SchemaVersion
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO universes (id, owner_id, name, description, seed, schema_version, initial_config)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING `+universeCols,
			newID, ownerID, doc.Universe.Name, doc.Universe.Description, doc.Universe.Seed, schemaVersion, cfgJSON)
		out, err = scanUniverse(row)
		if err != nil {
			return err
		}
		factionIDs := make(map[string]uuid.UUID, len(doc.Universe.Factions))
		for i, f := range doc.Universe.Factions {
			fid := uuid.New()
			factionIDs[f.StableID] = fid
			prod, _ := json.Marshal(f.ProductionModifiers)
			cons, _ := json.Marshal(f.ConsumptionModifiers)
			if _, err := tx.Exec(ctx, `
				INSERT INTO factions (id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
				fid, newID, f.StableID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, prod, cons, i,
			); err != nil {
				return err
			}
		}
		for _, r := range doc.Universe.Relationships {
			if _, err := tx.Exec(ctx, `
				INSERT INTO relationships (id, universe_id, source_faction_id, target_faction_id, score, status)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.New(), newID, factionIDs[r.Source], factionIDs[r.Target], r.Score, engine.StatusForScore(r.Score),
			); err != nil {
				return err
			}
		}

		byRef := map[string]*ExportTimeline{}
		for i := range doc.Timelines {
			byRef[doc.Timelines[i].Ref] = &doc.Timelines[i]
		}
		// Topological order, root first.
		ordered := make([]*ExportTimeline, 0, len(doc.Timelines))
		added := map[string]bool{}
		for len(ordered) < len(doc.Timelines) {
			progressed := false
			for _, t := range doc.Timelines {
				if added[t.Ref] {
					continue
				}
				if t.ParentRef == nil || added[*t.ParentRef] {
					tt := t
					ordered = append(ordered, &tt)
					added[t.Ref] = true
					progressed = true
				}
			}
			if !progressed {
				return fmt.Errorf("%w: cyclic timeline references", ErrInvalid)
			}
		}
		timelineIDs := map[string]uuid.UUID{}
		for _, t := range ordered {
			tid := uuid.New()
			timelineIDs[t.Ref] = tid
			var parentID *uuid.UUID
			if t.ParentRef != nil {
				pid := timelineIDs[*t.ParentRef]
				parentID = &pid
			}
			cfgJSON, err := json.Marshal(t.Config)
			if err != nil {
				return err
			}
			status := t.Status
			if status == "" {
				status = "active"
			}
			var archivedAt *time.Time
			if status == "archived" {
				now := time.Now().UTC()
				archivedAt = &now
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config, status, archived_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
				tid, newID, parentID, t.ForkTick, t.ForkTick, t.Name, t.Description, t.CurrentTick, cfgJSON, status, archivedAt,
			); err != nil {
				return err
			}
			for _, sn := range t.Snapshots {
				stateJSON, err := json.Marshal(sn.State)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO snapshots (id, timeline_id, tick, state, state_hash) VALUES ($1,$2,$3,$4,$5)`,
					uuid.New(), tid, sn.Tick, stateJSON, sn.StateHash); err != nil {
					return err
				}
			}
			eventIDs := map[string]uuid.UUID{}
			for _, ev := range t.Events {
				eid := uuid.New()
				eventIDs[ev.ID] = eid
				condJSON := []byte(nil)
				if ev.Condition != nil {
					condJSON, _ = json.Marshal(ev.Condition)
				}
				effectsJSON, _ := json.Marshal(ev.Effects)
				chance := ev.ChanceBasisPoints
				if chance == 0 {
					chance = 10000
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO events (id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
					eid, tid, ev.ID, ev.Name, ev.Description, ev.TargetFactionID, ev.TriggerType, ev.ScheduledTick, ev.RepeatEvery,
					ev.IsOneTime(), condJSON, chance, effectsJSON, ev.Enabled, ev.CreatedAtTick); err != nil {
					return err
				}
			}
			for _, ex := range t.Executions {
				eid := eventIDs[ex.EventStableID]
				execAt := ex.ExecutedAt
				if execAt.IsZero() {
					execAt = time.Now().UTC()
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO event_executions (id, timeline_id, event_id, event_stable_id, tick, executed_at)
					VALUES ($1,$2,$3,$4,$5,$6)`,
					uuid.New(), tid, eid, ex.EventStableID, ex.Tick, execAt); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil && errors.Is(err, ErrInvalid) {
		return Universe{}, err
	}
	return out, err
}
