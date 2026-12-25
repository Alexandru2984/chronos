package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"chronos/internal/sim"
)

const ExportFormat = "chronos-universe"
const ExportVersion = 1

type ExportDocument struct {
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	ExportedAt time.Time         `json:"exported_at"`
	Universe   ExportUniverse    `json:"universe"`
	Timelines  []ExportTimeline  `json:"timelines"`
	Snapshots  []ExportSnapshot  `json:"snapshots"`
	Events     []ExportEvent     `json:"events"`
	Executions []ExportExecution `json:"executions"`
	Shares     []ExportShare     `json:"shares"`
}

type ExportUniverse struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schema_version"`
	Config        json.RawMessage `json:"config"`
	Status        string          `json:"status"`
}

type ExportTimeline struct {
	ID          string          `json:"id"`
	ParentID    *string         `json:"parent_id"`
	ForkTick    int64           `json:"fork_tick"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        int64           `json:"seed"`
	Config      json.RawMessage `json:"config"`
	CurrentTick int64           `json:"current_tick"`
	Status      string          `json:"status"`
}

type ExportSnapshot struct {
	TimelineID string          `json:"timeline_id"`
	Tick       int64           `json:"tick"`
	State      json.RawMessage `json:"state"`
	StateHash  string          `json:"state_hash"`
}

type ExportEvent struct {
	TimelineID    string          `json:"timeline_id"`
	EventID       string          `json:"event_id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Trigger       json.RawMessage `json:"trigger"`
	Effects       json.RawMessage `json:"effects"`
	Enabled       bool            `json:"enabled"`
	Status        string          `json:"status"`
	ExecutionTick *int64          `json:"execution_tick"`
}

type ExportExecution struct {
	TimelineID string `json:"timeline_id"`
	EventID    string `json:"event_id"`
	Tick       int64  `json:"tick"`
}

type ExportShare struct {
	GranteeEmail string `json:"grantee_email"`
	Permission   string `json:"permission"`
}

// ExportUniverse gathers a complete, versioned universe document.
func (s *Store) ExportUniverse(ctx context.Context, universeID string) (*ExportDocument, error) {
	u, err := s.GetUniverse(ctx, universeID)
	if err != nil {
		return nil, err
	}
	timelines, err := s.ListTimelines(ctx, universeID)
	if err != nil {
		return nil, err
	}
	doc := &ExportDocument{
		Format:     ExportFormat,
		Version:    ExportVersion,
		ExportedAt: time.Now().UTC(),
		Universe: ExportUniverse{
			ID: u.ID, Name: u.Name, Description: u.Description, Seed: u.Seed,
			SchemaVersion: u.SchemaVersion, Config: u.Config, Status: u.Status,
		},
		Timelines:  []ExportTimeline{},
		Snapshots:  []ExportSnapshot{},
		Events:     []ExportEvent{},
		Executions: []ExportExecution{},
	}
	for _, t := range timelines {
		et := ExportTimeline{
			ID: t.ID, ParentID: t.ParentID, ForkTick: t.ForkTick, Name: t.Name,
			Description: t.Description, Seed: t.Seed, Config: t.Config,
			CurrentTick: t.CurrentTick, Status: t.Status,
		}
		doc.Timelines = append(doc.Timelines, et)
		snaps, err := s.listAllSnapshots(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		doc.Snapshots = append(doc.Snapshots, snaps...)
		events, err := s.ListEvents(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			doc.Events = append(doc.Events, ExportEvent{
				TimelineID: t.ID, EventID: e.EventID, Name: e.Name, Description: e.Description,
				Trigger: e.Trigger, Effects: e.Effects, Enabled: e.Enabled, Status: e.Status,
				ExecutionTick: e.ExecutionTick,
			})
		}
		execs, err := s.ListExecutions(ctx, t.ID, t.CurrentTick)
		if err != nil {
			return nil, err
		}
		for _, x := range execs {
			doc.Executions = append(doc.Executions, ExportExecution{TimelineID: t.ID, EventID: x.EventID, Tick: x.Tick})
		}
	}
	shares, err := s.ListShares(ctx, universeID)
	if err != nil {
		return nil, err
	}
	for _, sh := range shares {
		doc.Shares = append(doc.Shares, ExportShare{GranteeEmail: sh.Email, Permission: "read"})
	}
	return doc, nil
}

func (s *Store) listAllSnapshots(ctx context.Context, timelineID string) ([]ExportSnapshot, error) {
	const q = `SELECT id::text, timeline_id::text, tick, state, state_hash FROM snapshots
               WHERE timeline_id=$1::uuid ORDER BY tick ASC`
	rows, err := s.pool.Query(ctx, q, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExportSnapshot{}
	for rows.Next() {
		var sn ExportSnapshot
		var id string
		var state []byte
		if err := rows.Scan(&id, &sn.TimelineID, &sn.Tick, &state, &sn.StateHash); err != nil {
			return nil, err
		}
		sn.State = state
		out = append(out, sn)
	}
	return out, rows.Err()
}

// ImportUniverse validates an export document and persists it transactionally
// under new identifiers owned by userID. Sharing grants are intentionally not
// imported.
func (s *Store) ImportUniverse(ctx context.Context, userID string, doc *ExportDocument) (*Universe, error) {
	if doc == nil {
		return nil, fmt.Errorf("document is required")
	}
	if doc.Format != ExportFormat || doc.Version != ExportVersion {
		return nil, fmt.Errorf("unsupported document format/version %q/%d", doc.Format, doc.Version)
	}
	cfg, err := decodeConfig(doc.Universe.Config)
	if err != nil {
		return nil, fmt.Errorf("invalid universe config: %w", err)
	}
	if cfg.Seed != doc.Universe.Seed {
		return nil, fmt.Errorf("universe seed does not match its configuration")
	}
	if len(doc.Universe.Name) == 0 || len(doc.Universe.Name) > 200 {
		return nil, fmt.Errorf("universe name must be 1..200 characters")
	}
	if len(doc.Universe.Description) > 5000 {
		return nil, fmt.Errorf("universe description too long")
	}
	if doc.Universe.SchemaVersion != sim.SchemaVersion {
		return nil, fmt.Errorf("unsupported universe schema_version %d", doc.Universe.SchemaVersion)
	}
	if len(doc.Timelines) == 0 {
		return nil, fmt.Errorf("document contains no timelines")
	}
	rootCount := 0
	idMap := make(map[string]string, len(doc.Timelines))
	for _, t := range doc.Timelines {
		if t.ID == "" {
			return nil, fmt.Errorf("timeline id is required")
		}
		if _, dup := idMap[t.ID]; dup {
			return nil, fmt.Errorf("duplicate timeline id %q", t.ID)
		}
		if t.ParentID != nil {
			if _, ok := findTimeline(doc.Timelines, *t.ParentID); !ok {
				return nil, fmt.Errorf("timeline %q references unknown parent", t.ID)
			}
		} else {
			rootCount++
		}
		tcfg, err := decodeConfig(t.Config)
		if err != nil {
			return nil, fmt.Errorf("timeline %q invalid config: %w", t.ID, err)
		}
		if t.CurrentTick < 0 || t.ForkTick < 0 || t.ForkTick > t.CurrentTick {
			return nil, fmt.Errorf("timeline %q has invalid tick range", t.ID)
		}
		if tcfg.Seed != t.Seed {
			return nil, fmt.Errorf("timeline %q seed does not match config", t.ID)
		}
	}
	if rootCount != 1 {
		return nil, fmt.Errorf("document must contain exactly one root timeline, found %d", rootCount)
	}
	if err := detectCycle(doc.Timelines); err != nil {
		return nil, err
	}

	type snapKey struct {
		timeline string
		tick     int64
	}
	snaps := map[snapKey]ExportSnapshot{}
	for _, sn := range doc.Snapshots {
		k := snapKey{sn.TimelineID, sn.Tick}
		if _, dup := snaps[k]; dup {
			return nil, fmt.Errorf("duplicate snapshot timeline=%s tick=%d", sn.TimelineID, sn.Tick)
		}
		st, err := decodeState(sn.State)
		if err != nil {
			return nil, fmt.Errorf("snapshot tick %d invalid: %w", sn.Tick, err)
		}
		if st.Tick != sn.Tick {
			return nil, fmt.Errorf("snapshot tick mismatch: header %d state %d", sn.Tick, st.Tick)
		}
		if sn.StateHash == "" {
			return nil, fmt.Errorf("snapshot tick %d missing hash", sn.Tick)
		}
		snaps[k] = sn
	}

	// Event definitions must reference factions in their own timeline config.
	eventsByTimeline := map[string][]ExportEvent{}
	for _, ev := range doc.Events {
		t, ok := findTimeline(doc.Timelines, ev.TimelineID)
		if !ok {
			return nil, fmt.Errorf("event %q references unknown timeline", ev.EventID)
		}
		tcfg, _ := decodeConfig(t.Config)
		def := sim.EventDefinition{ID: ev.EventID, Name: ev.Name, Description: ev.Description, Enabled: ev.Enabled}
		if err := json.Unmarshal(ev.Trigger, &def.Trigger); err != nil {
			return nil, fmt.Errorf("event %q invalid trigger: %w", ev.EventID, err)
		}
		if err := json.Unmarshal(ev.Effects, &def.Effects); err != nil {
			return nil, fmt.Errorf("event %q invalid effects: %w", ev.EventID, err)
		}
		if err := sim.ValidateEvent(&def, tcfg); err != nil {
			return nil, fmt.Errorf("event %q invalid: %w", ev.EventID, err)
		}
		var conds []sim.Condition
		if def.Trigger.Kind == sim.TriggerConditional {
			conds = def.Trigger.Conditions
		}
		if err := sim.ValidateReferences(tcfg, conds, def.Effects); err != nil {
			return nil, fmt.Errorf("event %q: %w", ev.EventID, err)
		}
		if ev.ExecutionTick != nil && ev.Status != "executed" {
			return nil, fmt.Errorf("event %q has execution tick but status %q", ev.EventID, ev.Status)
		}
		eventsByTimeline[ev.TimelineID] = append(eventsByTimeline[ev.TimelineID], ev)
	}
	execsByTimeline := map[string][]ExportExecution{}
	for _, ex := range doc.Executions {
		if _, ok := findTimeline(doc.Timelines, ex.TimelineID); !ok {
			return nil, fmt.Errorf("execution references unknown timeline")
		}
		if ex.Tick < 1 {
			return nil, fmt.Errorf("invalid execution tick %d", ex.Tick)
		}
		found := false
		for _, ev := range eventsByTimeline[ex.TimelineID] {
			if ev.EventID == ex.EventID {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("execution references unknown event %q", ex.EventID)
		}
		execsByTimeline[ex.TimelineID] = append(execsByTimeline[ex.TimelineID], ex)
	}
	for _, exs := range execsByTimeline {
		sort.Slice(exs, func(i, j int) bool { return exs[i].Tick < exs[j].Tick })
		seen := map[string]int64{}
		for _, ex := range exs {
			key := ex.EventID
			if prev, ok := seen[key]; ok && prev == ex.Tick {
				return nil, fmt.Errorf("duplicate execution record %s@%d", ex.EventID, ex.Tick)
			}
			seen[key] = ex.Tick
		}
	}

	// Verify canonical hashes using the inherited execution history.
	for _, t := range doc.Timelines {
		tcfg, _ := decodeConfig(t.Config)
		exs := execsByTimeline[t.ID]
		historyByTick := map[int64][]sim.Execution{}
		for _, ex := range exs {
			historyByTick[ex.Tick] = append(historyByTick[ex.Tick], sim.Execution{EventID: ex.EventID, Tick: ex.Tick})
		}
		for _, sn := range doc.Snapshots {
			if sn.TimelineID != t.ID {
				continue
			}
			st, _ := decodeState(sn.State)
			var hist []sim.Execution
			for tk, list := range historyByTick {
				if tk <= sn.Tick {
					hist = append(hist, list...)
				}
			}
			hash, err := sim.HashCanonicalState(tcfg, st, hist)
			if err != nil {
				return nil, err
			}
			if hash != sn.StateHash {
				return nil, fmt.Errorf("snapshot tick %d failed hash verification", sn.Tick)
			}
		}
		head, ok := snaps[snapKey{t.ID, t.CurrentTick}]
		if !ok {
			return nil, fmt.Errorf("timeline %q is missing its head snapshot at tick %d", t.ID, t.CurrentTick)
		}
		_ = head
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	newUniverseID := newUUID()
	configJSON, err := encodeConfig(cfg)
	if err != nil {
		return nil, err
	}
	status := doc.Universe.Status
	if status != "active" && status != "archived" {
		status = "active"
	}
	const uq = `INSERT INTO universes (id, owner_id, name, description, seed, schema_version, config, status)
                VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::jsonb, $8)`
	if _, err := tx.Exec(ctx, uq, newUniverseID, userID, doc.Universe.Name, doc.Universe.Description,
		doc.Universe.Seed, cfg.SchemaVersion, string(configJSON), status); err != nil {
		return nil, fmt.Errorf("insert universe: %w", err)
	}
	for _, t := range doc.Timelines {
		idMap[t.ID] = newUUID()
	}
	inserted := map[string]bool{}
	// Insert parents before children so foreign keys resolve.
	remaining := make([]ExportTimeline, len(doc.Timelines))
	copy(remaining, doc.Timelines)
	for len(remaining) > 0 {
		progressed := false
		next := remaining[:0]
		for _, t := range remaining {
			if inserted[t.ID] {
				continue
			}
			if t.ParentID != nil && !inserted[*t.ParentID] {
				next = append(next, t)
				continue
			}
			parentID := any(nil)
			if t.ParentID != nil {
				pid := idMap[*t.ParentID]
				parentID = pid
			}
			tcfg, _ := decodeConfig(t.Config)
			tj, err := encodeConfig(tcfg)
			if err != nil {
				return nil, err
			}
			var headHash *string
			if hs, ok := snaps[snapKey{t.ID, t.CurrentTick}]; ok {
				h := hs.StateHash
				headHash = &h
			}
			const tq = `INSERT INTO timelines (id, universe_id, parent_id, fork_tick, name, description, seed, config, current_tick, state_hash, status)
                        VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::jsonb, $9, $10, $11)`
			if _, err := tx.Exec(ctx, tq, idMap[t.ID], newUniverseID, parentID, t.ForkTick, t.Name, t.Description,
				t.Seed, string(tj), t.CurrentTick, headHash, t.Status); err != nil {
				return nil, fmt.Errorf("insert timeline: %w", err)
			}
			inserted[t.ID] = true
			progressed = true
		}
		remaining = next
		if !progressed {
			return nil, fmt.Errorf("timeline parent graph could not be resolved")
		}
	}
	for _, sn := range doc.Snapshots {
		st, _ := decodeState(sn.State)
		stateJSON, err := encodeState(st)
		if err != nil {
			return nil, err
		}
		const sq = `INSERT INTO snapshots (id, timeline_id, tick, state, state_hash)
                    VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5)`
		if _, err := tx.Exec(ctx, sq, newUUID(), idMap[sn.TimelineID], sn.Tick, string(stateJSON), sn.StateHash); err != nil {
			return nil, fmt.Errorf("insert snapshot: %w", err)
		}
	}
	for _, ev := range doc.Events {
		tcfg, _ := decodeConfig(mustTimelineConfig(doc.Timelines, ev.TimelineID))
		def := sim.EventDefinition{ID: ev.EventID, Name: ev.Name, Description: ev.Description, Enabled: ev.Enabled}
		_ = json.Unmarshal(ev.Trigger, &def.Trigger)
		_ = json.Unmarshal(ev.Effects, &def.Effects)
		triggerJSON, _ := json.Marshal(def.Trigger)
		effectsJSON, _ := json.Marshal(def.Effects)
		evStatus := ev.Status
		if evStatus == "" {
			evStatus = "pending"
		}
		const eq = `INSERT INTO events (id, timeline_id, event_id, name, description, trigger, effects, enabled, status, execution_tick)
                    VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10)`
		if _, err := tx.Exec(ctx, eq, newUUID(), idMap[ev.TimelineID], ev.EventID, ev.Name, ev.Description,
			string(triggerJSON), string(effectsJSON), ev.Enabled, evStatus, ev.ExecutionTick); err != nil {
			return nil, fmt.Errorf("insert event: %w", err)
		}
		_ = tcfg
	}
	for _, ex := range doc.Executions {
		const xq = `INSERT INTO event_executions (id, timeline_id, event_id, tick)
                    VALUES ($1::uuid, $2::uuid, $3, $4)`
		if _, err := tx.Exec(ctx, xq, newUUID(), idMap[ex.TimelineID], ex.EventID, ex.Tick); err != nil {
			return nil, fmt.Errorf("insert execution: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetUniverse(ctx, newUniverseID)
}

func findTimeline(ts []ExportTimeline, id string) (ExportTimeline, bool) {
	for _, t := range ts {
		if t.ID == id {
			return t, true
		}
	}
	return ExportTimeline{}, false
}

func mustTimelineConfig(ts []ExportTimeline, id string) json.RawMessage {
	t, ok := findTimeline(ts, id)
	if !ok {
		return json.RawMessage("{}")
	}
	return t.Config
}

func detectCycle(ts []ExportTimeline) error {
	byID := map[string]ExportTimeline{}
	for _, t := range ts {
		byID[t.ID] = t
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var visit func(id string) error
	visit = func(id string) error {
		switch color[id] {
		case gray:
			return fmt.Errorf("cyclic timeline reference detected at %q", id)
		case black:
			return nil
		}
		color[id] = gray
		t := byID[id]
		if t.ParentID != nil {
			if err := visit(*t.ParentID); err != nil {
				return err
			}
		}
		color[id] = black
		return nil
	}
	for _, t := range ts {
		if err := visit(t.ID); err != nil {
			return err
		}
	}
	return nil
}
