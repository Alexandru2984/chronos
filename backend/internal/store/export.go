package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/google/uuid"
)

type UniverseExportDoc struct {
	SchemaVersion int                    `json:"schema_version"`
	Universe      ExportUniverseMetadata `json:"universe"`
	Timelines     []ExportTimeline       `json:"timelines"`
}

type ExportUniverseMetadata struct {
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Seed          int64      `json:"seed"`
	InitialConfig sim.Config `json:"initial_config"`
	Archived      bool       `json:"archived"`
}

type ExportTimeline struct {
	ExportKey        string                 `json:"export_key"`
	ParentExportKey  *string                `json:"parent_export_key,omitempty"`
	ForkTick         int64                  `json:"fork_tick"`
	Name             string                 `json:"name"`
	Description      string                 `json:"description"`
	IsRoot           bool                   `json:"is_root"`
	CurrentTick      int64                  `json:"current_tick"`
	SimulationConfig sim.Config             `json:"simulation_config"`
	Status           string                 `json:"status"`
	Factions         []sim.Faction          `json:"factions"`
	Relationships    []sim.Relationship     `json:"relationships"`
	Rules            []sim.Rule             `json:"rules"`
	ScheduledEvents  []sim.ScheduledEvent   `json:"scheduled_events"`
	ConditionalEvents []sim.ConditionalEvent `json:"conditional_events"`
	Executions       []sim.ExecutionRecord  `json:"executions"`
	Snapshots        []ExportSnapshot       `json:"snapshots"`
}

type ExportSnapshot struct {
	Tick      int64               `json:"tick"`
	StateHash string              `json:"state_hash"`
	RNGState  uint64              `json:"rng_state"`
	StateData sim.State           `json:"state_data"`
	Summary   sim.SnapshotSummary `json:"summary"`
}

func (s *Store) ExportUniverse(ctx context.Context, universeID, userID uuid.UUID) (UniverseExportDoc, error) {
	_, u, err := s.CheckUniverseAccess(ctx, universeID, userID)
	if err != nil {
		return UniverseExportDoc{}, err
	}

	timelines, err := s.ListTimelines(ctx, universeID, userID)
	if err != nil {
		return UniverseExportDoc{}, err
	}

	keyByID := make(map[uuid.UUID]string, len(timelines))
	for i, tl := range timelines {
		if tl.IsRoot {
			keyByID[tl.ID] = "root"
		} else {
			keyByID[tl.ID] = fmt.Sprintf("tl-%d", i)
		}
	}

	expTimelines := make([]ExportTimeline, 0, len(timelines))
	for _, tl := range timelines {
		var parentKey *string
		if tl.ParentTimelineID != nil {
			if k, ok := keyByID[*tl.ParentTimelineID]; ok {
				pk := k
				parentKey = &pk
			}
		}
		fRecs, err := s.listFactions(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		rRecs, err := s.listRelationships(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		ruleRecs, err := s.listRules(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		schedRecs, err := s.listScheduledEvents(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		condRecs, err := s.listConditionalEvents(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		execRecs, err := s.listEventExecutions(ctx, s.pool, tl.ID)
		if err != nil {
			return UniverseExportDoc{}, err
		}
		snaps, err := s.ListSnapshots(ctx, tl.ID, userID, nil, nil)
		if err != nil {
			return UniverseExportDoc{}, err
		}

		et := ExportTimeline{
			ExportKey:        keyByID[tl.ID],
			ParentExportKey:  parentKey,
			ForkTick:         tl.ForkTick,
			Name:             tl.Name,
			Description:      tl.Description,
			IsRoot:           tl.IsRoot,
			CurrentTick:      tl.CurrentTick,
			SimulationConfig: tl.SimulationConfig,
			Status:           tl.Status,
			Factions:         make([]sim.Faction, 0, len(fRecs)),
			Relationships:    make([]sim.Relationship, 0, len(rRecs)),
			Rules:            make([]sim.Rule, 0, len(ruleRecs)),
			ScheduledEvents:  make([]sim.ScheduledEvent, 0, len(schedRecs)),
			ConditionalEvents: make([]sim.ConditionalEvent, 0, len(condRecs)),
			Executions:       make([]sim.ExecutionRecord, 0, len(execRecs)),
			Snapshots:        make([]ExportSnapshot, 0, len(snaps)),
		}
		for _, f := range fRecs {
			et.Factions = append(et.Factions, sim.Faction{
				StableKey:            f.StableKey,
				Name:                 f.Name,
				Description:          f.Description,
				Population:           f.Population,
				Food:                 f.Food,
				Energy:               f.Energy,
				Materials:            f.Materials,
				Technology:           f.Technology,
				Stability:            f.Stability,
				ProductionModifiers:  f.ProductionModifiers,
				ConsumptionModifiers: f.ConsumptionModifiers,
			})
		}
		for _, r := range rRecs {
			et.Relationships = append(et.Relationships, sim.Relationship{
				SourceFactionKey: r.SourceFactionKey,
				TargetFactionKey: r.TargetFactionKey,
				Score:            r.Score,
				Status:           r.Status,
			})
		}
		for _, r := range ruleRecs {
			et.Rules = append(et.Rules, sim.Rule{
				StableKey:   r.StableKey,
				Name:        r.Name,
				Description: r.Description,
				Priority:    r.Priority,
				Enabled:     r.Enabled,
				Condition:   r.Condition,
				Effects:     r.Effects,
			})
		}
		for _, ev := range schedRecs {
			et.ScheduledEvents = append(et.ScheduledEvents, sim.ScheduledEvent{
				StableKey:     ev.StableKey,
				Name:          ev.Name,
				Description:   ev.Description,
				TriggerTick:   ev.TriggerTick,
				Effects:       ev.Effects,
				Executed:      ev.Status == "executed",
				ExecutionTick: ev.ExecutionTick,
				Cancelled:     ev.Status == "cancelled",
			})
		}
		for _, ev := range condRecs {
			et.ConditionalEvents = append(et.ConditionalEvents, sim.ConditionalEvent{
				StableKey:     ev.StableKey,
				Name:          ev.Name,
				Description:   ev.Description,
				Condition:     ev.Condition,
				Effects:       ev.Effects,
				OneTime:       ev.OneTime,
				Executed:      ev.Status == "executed",
				ExecutionTick: ev.ExecutionTick,
				Cancelled:     ev.Status == "cancelled",
			})
		}
		for _, ex := range execRecs {
			et.Executions = append(et.Executions, sim.ExecutionRecord{
				EventKind:      ex.EventKind,
				EventStableKey: ex.EventStableKey,
				EventName:      ex.EventName,
				ExecutionTick:  ex.ExecutionTick,
				AppliedEffects: ex.AppliedEffects,
			})
		}
		for _, sn := range snaps {
			et.Snapshots = append(et.Snapshots, ExportSnapshot{
				Tick:      sn.Tick,
				StateHash: sn.StateHash,
				RNGState:  uint64(sn.RNGState),
				StateData: sn.StateData,
				Summary:   sn.Summary,
			})
		}
		expTimelines = append(expTimelines, et)
	}

	return UniverseExportDoc{
		SchemaVersion: sim.SchemaVersion,
		Universe: ExportUniverseMetadata{
			Name:          u.Name,
			Description:   u.Description,
			Seed:          u.Seed,
			InitialConfig: u.InitialConfig,
			Archived:      u.Archived,
		},
		Timelines: expTimelines,
	}, nil
}

func ValidateExportDoc(doc UniverseExportDoc) ([]ExportTimeline, error) {
	if doc.SchemaVersion != sim.SchemaVersion {
		return nil, fmt.Errorf("%w: unsupported schema_version %d", ErrValidation, doc.SchemaVersion)
	}
	if strings.TrimSpace(doc.Universe.Name) == "" {
		return nil, fmt.Errorf("%w: universe.name is required", ErrValidation)
	}
	if err := sim.ValidateConfig(doc.Universe.InitialConfig); err != nil {
		return nil, fmt.Errorf("%w: invalid universe.initial_config: %v", ErrValidation, err)
	}
	if len(doc.Timelines) == 0 {
		return nil, fmt.Errorf("%w: at least one timeline is required", ErrValidation)
	}

	byKey := make(map[string]ExportTimeline, len(doc.Timelines))
	rootCount := 0
	for _, tl := range doc.Timelines {
		if strings.TrimSpace(tl.ExportKey) == "" {
			return nil, fmt.Errorf("%w: timeline export_key is required", ErrValidation)
		}
		if _, dup := byKey[tl.ExportKey]; dup {
			return nil, fmt.Errorf("%w: duplicate timeline export_key %q", ErrValidation, tl.ExportKey)
		}
		if strings.TrimSpace(tl.Name) == "" {
			return nil, fmt.Errorf("%w: timeline name is required", ErrValidation)
		}
		if tl.IsRoot {
			rootCount++
			if tl.ParentExportKey != nil {
				return nil, fmt.Errorf("%w: root timeline cannot have parent_export_key", ErrValidation)
			}
		} else if tl.ParentExportKey == nil {
			return nil, fmt.Errorf("%w: non-root timeline %q must specify parent_export_key", ErrValidation, tl.ExportKey)
		}
		if tl.ForkTick < 0 || tl.CurrentTick < tl.ForkTick {
			return nil, fmt.Errorf("%w: timeline %q has invalid ticks (fork=%d, current=%d)", ErrValidation, tl.ExportKey, tl.ForkTick, tl.CurrentTick)
		}
		if tl.Status == "" {
			tl.Status = "active"
		}
		if tl.Status != "active" && tl.Status != "archived" {
			return nil, fmt.Errorf("%w: invalid timeline status %q", ErrValidation, tl.Status)
		}
		if err := sim.ValidateConfig(tl.SimulationConfig); err != nil {
			return nil, fmt.Errorf("%w: timeline %q config invalid: %v", ErrValidation, tl.ExportKey, err)
		}

		fKeys := make(map[string]bool, len(tl.Factions))
		for i := range tl.Factions {
			if tl.Factions[i].ProductionModifiers == (sim.ProductionModifiers{}) {
				tl.Factions[i].ProductionModifiers = sim.DefaultProductionModifiers()
			}
			if tl.Factions[i].ConsumptionModifiers == (sim.ConsumptionModifiers{}) {
				tl.Factions[i].ConsumptionModifiers = sim.DefaultConsumptionModifiers()
			}
			if err := sim.ValidateFaction(tl.Factions[i]); err != nil {
				return nil, fmt.Errorf("%w: timeline %q faction invalid: %v", ErrValidation, tl.ExportKey, err)
			}
			if fKeys[tl.Factions[i].StableKey] {
				return nil, fmt.Errorf("%w: duplicate faction %q in timeline %q", ErrValidation, tl.Factions[i].StableKey, tl.ExportKey)
			}
			fKeys[tl.Factions[i].StableKey] = true
		}
		for _, r := range tl.Relationships {
			if err := sim.ValidateRelationship(r); err != nil {
				return nil, fmt.Errorf("%w: timeline %q relationship invalid: %v", ErrValidation, tl.ExportKey, err)
			}
			if !fKeys[r.SourceFactionKey] || !fKeys[r.TargetFactionKey] {
				return nil, fmt.Errorf("%w: timeline %q relationship references unknown faction", ErrValidation, tl.ExportKey)
			}
		}
		for _, rule := range tl.Rules {
			if err := sim.ValidateRule(rule); err != nil {
				return nil, fmt.Errorf("%w: timeline %q rule invalid: %v", ErrValidation, tl.ExportKey, err)
			}
		}
		for _, ev := range tl.ScheduledEvents {
			if err := sim.ValidateScheduledEvent(ev); err != nil {
				return nil, fmt.Errorf("%w: timeline %q scheduled event invalid: %v", ErrValidation, tl.ExportKey, err)
			}
		}
		for _, ev := range tl.ConditionalEvents {
			if err := sim.ValidateConditionalEvent(ev); err != nil {
				return nil, fmt.Errorf("%w: timeline %q conditional event invalid: %v", ErrValidation, tl.ExportKey, err)
			}
		}
		byKey[tl.ExportKey] = tl
	}

	if rootCount != 1 {
		return nil, fmt.Errorf("%w: document must contain exactly 1 root timeline, found %d", ErrValidation, rootCount)
	}

	// Verify DAG / no cyclic parent references and compute topological insertion order
	state := make(map[string]int, len(byKey)) // 0=unvisited, 1=visiting, 2=visited
	ordered := make([]ExportTimeline, 0, len(byKey))

	var visit func(key string) error
	visit = func(key string) error {
		switch state[key] {
		case 1:
			return fmt.Errorf("%w: cyclic timeline reference detected at %q", ErrValidation, key)
		case 2:
			return nil
		}
		state[key] = 1
		tl := byKey[key]
		if tl.ParentExportKey != nil {
			parent, ok := byKey[*tl.ParentExportKey]
			if !ok {
				return fmt.Errorf("%w: timeline %q references missing parent %q", ErrValidation, key, *tl.ParentExportKey)
			}
			if tl.ForkTick > parent.CurrentTick {
				return fmt.Errorf("%w: timeline %q fork_tick %d exceeds parent current_tick %d", ErrValidation, key, tl.ForkTick, parent.CurrentTick)
			}
			if err := visit(*tl.ParentExportKey); err != nil {
				return err
			}
		}
		state[key] = 2
		ordered = append(ordered, tl)
		return nil
	}

	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := visit(k); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func (s *Store) ImportUniverse(ctx context.Context, userID uuid.UUID, doc UniverseExportDoc) (Universe, error) {
	orderedTimelines, err := ValidateExportDoc(doc)
	if err != nil {
		return Universe{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cfgBytes, _ := json.Marshal(doc.Universe.InitialConfig)
	var u Universe
	err = tx.QueryRow(ctx, `
		INSERT INTO universes (owner_id, name, description, seed, schema_version, initial_config, archived)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, owner_id, name, description, seed, schema_version, archived, created_at, updated_at
	`, userID, strings.TrimSpace(doc.Universe.Name), strings.TrimSpace(doc.Universe.Description),
		doc.Universe.Seed, sim.SchemaVersion, cfgBytes, doc.Universe.Archived).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.Archived, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return Universe{}, err
	}
	u.InitialConfig = doc.Universe.InitialConfig
	u.AccessRole = "owner"
	u.TimelineCount = len(orderedTimelines)

	newIDByExportKey := make(map[string]uuid.UUID, len(orderedTimelines))
	for _, tl := range orderedTimelines {
		var parentID *uuid.UUID
		if tl.ParentExportKey != nil {
			pid := newIDByExportKey[*tl.ParentExportKey]
			parentID = &pid
		}
		tlCfgBytes, _ := json.Marshal(tl.SimulationConfig)
		var tlID uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO timelines (universe_id, parent_timeline_id, fork_tick, name, description, is_root, current_tick, simulation_config, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`, u.ID, parentID, tl.ForkTick, strings.TrimSpace(tl.Name), strings.TrimSpace(tl.Description),
			tl.IsRoot, tl.CurrentTick, tlCfgBytes, tl.Status).Scan(&tlID)
		if err != nil {
			return Universe{}, err
		}
		newIDByExportKey[tl.ExportKey] = tlID
		if tl.IsRoot {
			rid := tlID
			u.RootTimelineID = &rid
		}

		factionIDs := make(map[string]uuid.UUID, len(tl.Factions))
		for _, f := range tl.Factions {
			if f.ProductionModifiers == (sim.ProductionModifiers{}) {
				f.ProductionModifiers = sim.DefaultProductionModifiers()
			}
			if f.ConsumptionModifiers == (sim.ConsumptionModifiers{}) {
				f.ConsumptionModifiers = sim.DefaultConsumptionModifiers()
			}
			pmBytes, _ := json.Marshal(f.ProductionModifiers)
			cmBytes, _ := json.Marshal(f.ConsumptionModifiers)
			var fid uuid.UUID
			err = tx.QueryRow(ctx, `
				INSERT INTO factions (timeline_id, stable_key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
				RETURNING id
			`, tlID, f.StableKey, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pmBytes, cmBytes).Scan(&fid)
			if err != nil {
				return Universe{}, err
			}
			factionIDs[f.StableKey] = fid
		}

		for _, r := range tl.Relationships {
			status := r.Status
			if status == "" {
				status = sim.DeriveRelationshipStatus(r.Score)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO relationships (timeline_id, source_faction_id, target_faction_id, score, status)
				VALUES ($1, $2, $3, $4, $5)
			`, tlID, factionIDs[r.SourceFactionKey], factionIDs[r.TargetFactionKey], r.Score, status)
			if err != nil {
				return Universe{}, err
			}
		}

		for _, rule := range tl.Rules {
			var condBytes []byte
			if rule.Condition != nil {
				condBytes, _ = json.Marshal(rule.Condition)
			}
			effBytes, _ := json.Marshal(rule.Effects)
			_, err = tx.Exec(ctx, `
				INSERT INTO simulation_rules (timeline_id, stable_key, name, description, priority, enabled, condition, effects)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, tlID, rule.StableKey, rule.Name, rule.Description, rule.Priority, rule.Enabled, condBytes, effBytes)
			if err != nil {
				return Universe{}, err
			}
		}

		schedIDs := make(map[string]uuid.UUID, len(tl.ScheduledEvents))
		for _, ev := range tl.ScheduledEvents {
			status := "pending"
			if ev.Cancelled {
				status = "cancelled"
			} else if ev.Executed {
				status = "executed"
			}
			effBytes, _ := json.Marshal(ev.Effects)
			var eid uuid.UUID
			err = tx.QueryRow(ctx, `
				INSERT INTO scheduled_events (timeline_id, stable_key, name, description, trigger_tick, effects, status, execution_tick)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				RETURNING id
			`, tlID, ev.StableKey, ev.Name, ev.Description, ev.TriggerTick, effBytes, status, ev.ExecutionTick).Scan(&eid)
			if err != nil {
				return Universe{}, err
			}
			schedIDs[ev.StableKey] = eid
		}

		condIDs := make(map[string]uuid.UUID, len(tl.ConditionalEvents))
		for _, ev := range tl.ConditionalEvents {
			status := "pending"
			if ev.Cancelled {
				status = "cancelled"
			} else if ev.Executed {
				status = "executed"
			}
			condBytes, _ := json.Marshal(ev.Condition)
			effBytes, _ := json.Marshal(ev.Effects)
			var eid uuid.UUID
			err = tx.QueryRow(ctx, `
				INSERT INTO conditional_events (timeline_id, stable_key, name, description, condition, effects, one_time, status, execution_tick)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				RETURNING id
			`, tlID, ev.StableKey, ev.Name, ev.Description, condBytes, effBytes, ev.OneTime, status, ev.ExecutionTick).Scan(&eid)
			if err != nil {
				return Universe{}, err
			}
			condIDs[ev.StableKey] = eid
		}

		for _, ex := range tl.Executions {
			evID := uuid.New()
			if ex.EventKind == "scheduled" {
				if id, ok := schedIDs[ex.EventStableKey]; ok {
					evID = id
				}
			} else if id, ok := condIDs[ex.EventStableKey]; ok {
				evID = id
			}
			effBytes, _ := json.Marshal(ex.AppliedEffects)
			_, err = tx.Exec(ctx, `
				INSERT INTO event_executions (timeline_id, event_kind, event_id, event_stable_key, event_name, execution_tick, applied_effects)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT DO NOTHING
			`, tlID, ex.EventKind, evID, ex.EventStableKey, ex.EventName, ex.ExecutionTick, effBytes)
			if err != nil {
				return Universe{}, err
			}
		}

		if len(tl.Snapshots) > 0 {
			for _, sn := range tl.Snapshots {
				hash, err := sim.ComputeStateHash(sn.StateData)
				if err != nil {
					return Universe{}, err
				}
				stateBytes, _ := json.Marshal(sn.StateData)
				sumBytes, _ := json.Marshal(sn.Summary)
				_, err = tx.Exec(ctx, `
					INSERT INTO snapshots (timeline_id, tick, state_hash, rng_state, state_data, summary)
					VALUES ($1, $2, $3, $4, $5, $6)
				`, tlID, sn.Tick, hash, int64(sn.RNGState), stateBytes, sumBytes)
				if err != nil {
					return Universe{}, err
				}
			}
		} else {
			if err := rebuildTickZeroSnapshotTx(ctx, tx, tlID, doc.Universe.Seed, tl.SimulationConfig); err != nil {
				return Universe{}, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Universe{}, err
	}
	return u, nil
}
