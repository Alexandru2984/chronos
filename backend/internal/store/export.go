package store

import (
	"context"
	"encoding/json"
	"fmt"

	"chronos/backend/internal/sim"

)

const ExportFormat = "chronos-universe"
const ExportVersion = 1

type ExportedSnapshot struct {
	Tick      int64     `json:"tick"`
	State     sim.State `json:"state"`
	StateHash string    `json:"state_hash"`
}

type ExportedTimeline struct {
	ExportID     string             `json:"export_id"`
	ParentExportID *string          `json:"parent_export_id,omitempty"`
	ForkTick     int64              `json:"fork_tick"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	CurrentTick  int64              `json:"current_tick"`
	Status       string             `json:"status"`
	Rules        sim.Rules          `json:"rules"`
	Events       []sim.Event        `json:"events"`
	Snapshots    []ExportedSnapshot `json:"snapshots"`
	Executions   []EventExecution   `json:"event_executions"`
}

type ExportDocument struct {
	Format    string               `json:"format"`
	Version   int                  `json:"version"`
	Universe  UniverseDefinition   `json:"universe"`
	Timelines []ExportedTimeline   `json:"timelines"`
}

// ExportUniverse produces a complete, versioned, credential-free JSON document.
func (s *Store) ExportUniverse(ctx context.Context, universeID, userID string) (ExportDocument, error) {
	u, err := s.GetUniverse(ctx, universeID, userID)
	if err != nil {
		return ExportDocument{}, err
	}
	doc := ExportDocument{
		Format: ExportFormat,
		Version: ExportVersion,
		Universe: UniverseDefinition{
			Name: u.Name, Description: u.Description, Seed: u.Seed,
			Factions: u.Factions, Relationships: u.Relationships,
			Rules: u.Rules, Events: u.Events,
		},
		Timelines: []ExportedTimeline{},
	}
	for _, tl := range u.Timelines {
		et := ExportedTimeline{
			ExportID: tl.ID, ParentExportID: tl.ParentTimelineID,
			ForkTick: tl.ForkTick, Name: tl.Name, Description: tl.Description,
			CurrentTick: tl.CurrentTick, Status: tl.Status, Rules: tl.Rules,
			Events: tl.Events, Snapshots: []ExportedSnapshot{}, Executions: []EventExecution{},
		}
		snaps, err := s.ListSnapshots(ctx, tl.ID, 1000, 0)
		if err != nil {
			return ExportDocument{}, err
		}
		for _, sn := range snaps {
			et.Snapshots = append(et.Snapshots, ExportedSnapshot{
				Tick: sn.Tick, State: sn.State, StateHash: sn.StateHash,
			})
		}
		execs, err := s.ListEventExecutions(ctx, tl.ID, 5000)
		if err != nil {
			return ExportDocument{}, err
		}
		et.Executions = execs
		doc.Timelines = append(doc.Timelines, et)
	}
	return doc, nil
}

// ImportUniverse validates and transactionally persists a versioned export document.
func (s *Store) ImportUniverse(ctx context.Context, ownerID string, doc ExportDocument) (Universe, error) {
	if doc.Format != ExportFormat || doc.Version != ExportVersion {
		return Universe{}, fmt.Errorf("%w: unsupported export format or version", ErrInvalid)
	}
	if err := validateDefinition(doc.Universe); err != nil {
		return Universe{}, err
	}
	if len(doc.Timelines) == 0 || len(doc.Timelines) > 128 {
		return Universe{}, fmt.Errorf("%w: document must contain 1..128 timelines", ErrInvalid)
	}
	byExportID := make(map[string]ExportedTimeline, len(doc.Timelines))
	roots := 0
	for _, tl := range doc.Timelines {
		if tl.ExportID == "" || len(tl.ExportID) > 80 {
			return Universe{}, fmt.Errorf("%w: invalid timeline export id", ErrInvalid)
		}
		if _, ok := byExportID[tl.ExportID]; ok {
			return Universe{}, fmt.Errorf("%w: duplicate timeline export id %q", ErrInvalid, tl.ExportID)
		}
		if tl.ParentExportID == nil {
			roots++
			if tl.ForkTick != 0 {
				return Universe{}, fmt.Errorf("%w: root timeline must have fork tick 0", ErrInvalid)
			}
		}
		if tl.Status != "active" && tl.Status != "archived" {
			return Universe{}, fmt.Errorf("%w: invalid timeline status", ErrInvalid)
		}
		if tl.CurrentTick < 0 || tl.CurrentTick > sim.MaxTick || len(tl.Snapshots) > 1000 {
			return Universe{}, fmt.Errorf("%w: invalid timeline tick or snapshot count", ErrInvalid)
		}
		if len(tl.Events) > sim.MaxEvents || len(tl.Executions) > 5000 {
			return Universe{}, fmt.Errorf("%w: too many events or execution records", ErrInvalid)
		}
		byExportID[tl.ExportID] = tl
	}
	if roots == 0 {
		return Universe{}, fmt.Errorf("%w: document has no root timeline", ErrInvalid)
	}
	// Validate parent existence, fork bounds and acyclicity.
	for i, tl := range doc.Timelines {
		if tl.ParentExportID != nil {
			parent, ok := byExportID[*tl.ParentExportID]
			if !ok {
				return Universe{}, fmt.Errorf("%w: unknown parent timeline %q", ErrInvalid, *tl.ParentExportID)
			}
			if tl.ForkTick < 0 || tl.ForkTick > parent.CurrentTick {
				return Universe{}, fmt.Errorf("%w: invalid fork tick for %q", ErrInvalid, tl.ExportID)
			}
			visited := map[string]bool{tl.ExportID: true}
			cur := parent
			for {
				if visited[cur.ExportID] {
					return Universe{}, fmt.Errorf("%w: cyclic timeline ancestry", ErrInvalid)
				}
				visited[cur.ExportID] = true
				if cur.ParentExportID == nil {
					break
				}
				cur = byExportID[*cur.ParentExportID]
			}
		}
		// Snapshots must be consecutive from forkTick through currentTick with
		// exact canonical hashes and valid states.
		if len(tl.Snapshots) != int(tl.CurrentTick-tl.ForkTick)+1 {
			return Universe{}, fmt.Errorf("%w: snapshot sequence incomplete for %q", ErrInvalid, tl.ExportID)
		}
		for i, sp := range tl.Snapshots {
			wantTick := tl.ForkTick + int64(i)
			if sp.Tick != wantTick || sp.State.Tick != wantTick {
				return Universe{}, fmt.Errorf("%w: snapshot tick mismatch for %q", ErrInvalid, tl.ExportID)
			}
			h, err := sim.Hash(sp.State)
			if err != nil {
				return Universe{}, fmt.Errorf("%w: %v", ErrInvalid, err)
			}
			if sp.StateHash != h {
				return Universe{}, fmt.Errorf("%w: snapshot hash mismatch for %q at tick %d", ErrInvalid, tl.ExportID, sp.Tick)
			}
		}
		head := tl.Snapshots[len(tl.Snapshots)-1].State
		events := make([]sim.Event, len(tl.Events))
		for i, e := range tl.Events {
			e.Status = sim.EventStatusPending
			for _, id := range head.ExecutedEventIDs {
				if id == e.ID {
					e.Status = sim.EventStatusExecuted
					break
				}
			}
			events[i] = e
		}
		if err := sim.ValidateConfig(sim.Config{Seed: doc.Universe.Seed, Rules: tl.Rules, Events: events}, head); err != nil {
			return Universe{}, fmt.Errorf("%w: timeline %q config: %v", ErrInvalid, tl.ExportID, err)
		}
		tl.Events = events
		doc.Timelines[i] = tl
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, err
	}
	defer tx.Rollback(ctx)
	universeID, err := NewUUID()
	if err != nil {
		return Universe{}, err
	}
	configJSON, err := json.Marshal(doc.Universe)
	if err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO universes(id, owner_id, name, description, seed, schema_version, initial_config)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		universeID, ownerID, doc.Universe.Name, doc.Universe.Description, doc.Universe.Seed,
		sim.SchemaVersion, configJSON); err != nil {
		return Universe{}, err
	}
	if err := writeBlueprint(ctx, tx, universeID, doc.Universe); err != nil {
		return Universe{}, err
	}
	// Insert timelines in parent-first topological order.
	idMap := make(map[string]string, len(doc.Timelines))
	remaining := append([]ExportedTimeline(nil), doc.Timelines...)
	for len(remaining) > 0 {
		progressed := false
		next := remaining[:0]
		for _, tl := range remaining {
			if tl.ParentExportID != nil && idMap[*tl.ParentExportID] == "" {
				next = append(next, tl)
				continue
			}
			progressed = true
			newID, err := NewUUID()
			if err != nil {
				return Universe{}, err
			}
			idMap[tl.ExportID] = newID
			var parent any
			if tl.ParentExportID != nil {
				parent = idMap[*tl.ParentExportID]
			}
			rulesJSON, err := json.Marshal(tl.Rules)
			if err != nil {
				return Universe{}, err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO timelines(id, universe_id, parent_timeline_id, fork_tick, name, description,
				 current_tick, status, rules)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				newID, universeID, parent, tl.ForkTick, tl.Name, tl.Description,
				tl.CurrentTick, tl.Status, rulesJSON); err != nil {
				return Universe{}, err
			}
			if err := insertEvents(ctx, tx, newID, tl.Events); err != nil {
				return Universe{}, err
			}
			for _, sp := range tl.Snapshots {
				sb, err := json.Marshal(sp.State)
				if err != nil {
					return Universe{}, err
				}
				if _, err := tx.Exec(ctx,
					`INSERT INTO snapshots(timeline_id, tick, state, state_hash) VALUES ($1,$2,$3,$4)`,
					newID, sp.Tick, sb, sp.StateHash); err != nil {
					return Universe{}, err
				}
			}
			for _, ex := range tl.Executions {
				if ex.Tick < tl.ForkTick || ex.Tick > tl.CurrentTick {
					return Universe{}, fmt.Errorf("%w: execution tick out of range", ErrInvalid)
				}
				eff, err := json.Marshal(ex.Effects)
				if err != nil {
					return Universe{}, err
				}
				if _, err := tx.Exec(ctx,
					`INSERT INTO event_executions(timeline_id, tick, event_id, event_name, source, effects)
					 VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
					newID, ex.Tick, ex.EventID, ex.EventName, ex.Source, eff); err != nil {
					return Universe{}, err
				}
			}
		}
		if !progressed {
			return Universe{}, fmt.Errorf("%w: cyclic timeline ancestry", ErrInvalid)
		}
		remaining = next
	}
	if err := tx.Commit(ctx); err != nil {
		return Universe{}, err
	}
	return s.loadUniverse(ctx, universeID, "owner")
}
