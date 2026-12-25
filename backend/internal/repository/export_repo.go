package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const ExportFormatVersion = 1

type ExportDocument struct {
	FormatVersion int                     `json:"format_version"`
	Universe      ExportUniverse          `json:"universe"`
	Factions      []ExportFaction         `json:"factions"`
	Relationships []ExportRelationship    `json:"relationships"`
	Rules         []ExportRule            `json:"rules"`
	Timelines     []ExportTimeline        `json:"timelines"`
}

type ExportUniverse struct {
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Seed          int64             `json:"seed"`
	SchemaVersion int               `json:"schema_version"`
	InitialConfig domain.RuleConfig `json:"initial_config"`
}

type ExportFaction struct {
	Key                  string                      `json:"key"`
	Name                 string                      `json:"name"`
	Description          string                      `json:"description"`
	Population           int64                       `json:"population"`
	Food                 int64                       `json:"food"`
	Energy               int64                       `json:"energy"`
	Materials            int64                       `json:"materials"`
	Technology           int64                       `json:"technology"`
	Stability            int64                       `json:"stability"`
	ProductionModifiers  domain.ProductionModifiers  `json:"production_modifiers"`
	ConsumptionModifiers domain.ConsumptionModifiers `json:"consumption_modifiers"`
}

type ExportRelationship struct {
	SourceFactionKey string `json:"source_faction_key"`
	TargetFactionKey string `json:"target_faction_key"`
	Score            int64  `json:"score"`
	Status           string `json:"status"`
}

type ExportRule struct {
	Key         string            `json:"key"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Priority    int               `json:"priority"`
	Enabled     bool              `json:"enabled"`
	Condition   domain.Condition  `json:"condition"`
	Effect      domain.RuleEffect `json:"effect"`
}

type ExportEvent struct {
	Key           string               `json:"key"`
	Name          string               `json:"name"`
	Description   string               `json:"description"`
	EventType     string               `json:"event_type"`
	ScheduledTick *int64               `json:"scheduled_tick,omitempty"`
	Condition     *domain.Condition    `json:"condition,omitempty"`
	OneTime       bool                 `json:"one_time"`
	Priority      int                  `json:"priority"`
	Effects       []domain.EventEffect `json:"effects"`
	Status        string               `json:"status"`
	ExecutedTick  *int64               `json:"executed_tick,omitempty"`
}

type ExportEventExecution struct {
	EventKey       string               `json:"event_key"`
	EventName      string               `json:"event_name"`
	EventType      string               `json:"event_type"`
	Tick           int64                `json:"tick"`
	EffectsApplied []domain.EventEffect `json:"effects_applied"`
}

type ExportSnapshot struct {
	Tick      int64                  `json:"tick"`
	State     domain.SimulationState `json:"state"`
	StateHash string                 `json:"state_hash"`
	Summary   domain.SnapshotSummary `json:"summary"`
}

type ExportTimeline struct {
	Ref             string                 `json:"ref"`
	ParentRef       string                 `json:"parent_ref,omitempty"`
	ForkTick        int64                  `json:"fork_tick"`
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	CurrentTick     int64                  `json:"current_tick"`
	Config          domain.RuleConfig      `json:"config"`
	Status          string                 `json:"status"`
	IsRoot          bool                   `json:"is_root"`
	Rules           []ExportRule           `json:"rules"`
	Events          []ExportEvent          `json:"events"`
	EventExecutions []ExportEventExecution `json:"event_executions"`
	Snapshots       []ExportSnapshot       `json:"snapshots"`
}

// ExportUniverse builds a complete, credential-free versioned JSON export of a universe.
func (r *UniverseRepository) ExportUniverse(ctx context.Context, timelineRepo *TimelineRepository, universeID uuid.UUID) (ExportDocument, error) {
	u, err := r.GetUniverseByID(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	factions, err := r.ListFactions(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	rels, err := r.ListRelationships(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	uRules, err := timelineRepo.ListRulesByUniverse(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}
	timelines, err := timelineRepo.ListTimelinesByUniverse(ctx, universeID)
	if err != nil {
		return ExportDocument{}, err
	}

	doc := ExportDocument{
		FormatVersion: ExportFormatVersion,
		Universe: ExportUniverse{
			Name:          u.Name,
			Description:   u.Description,
			Seed:          u.Seed,
			SchemaVersion: u.SchemaVersion,
			InitialConfig: u.InitialConfig,
		},
		Factions:      make([]ExportFaction, 0, len(factions)),
		Relationships: make([]ExportRelationship, 0, len(rels)),
		Rules:         make([]ExportRule, 0, len(uRules)),
		Timelines:     make([]ExportTimeline, 0, len(timelines)),
	}

	for _, f := range factions {
		doc.Factions = append(doc.Factions, ExportFaction{
			Key:                  f.Key,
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
	for _, rel := range rels {
		doc.Relationships = append(doc.Relationships, ExportRelationship{
			SourceFactionKey: rel.SourceFactionKey,
			TargetFactionKey: rel.TargetFactionKey,
			Score:            rel.Score,
			Status:           rel.Status,
		})
	}
	for _, rule := range uRules {
		doc.Rules = append(doc.Rules, ExportRule{
			Key:         rule.Key,
			Name:        rule.Name,
			Description: rule.Description,
			Priority:    rule.Priority,
			Enabled:     rule.Enabled,
			Condition:   rule.Condition,
			Effect:      rule.Effect,
		})
	}

	// Assign stable refs to timelines (tl-0, tl-1, ...) independent of DB UUIDs.
	refByID := make(map[uuid.UUID]string, len(timelines))
	for i, tl := range timelines {
		if tl.IsRoot {
			refByID[tl.ID] = "root"
		} else {
			refByID[tl.ID] = fmt.Sprintf("tl-%d", i)
		}
	}

	// Batch load snapshots for all timelines of this universe (avoiding N+1 snapshot queries).
	snapsByTimeline := make(map[uuid.UUID][]ExportSnapshot, len(timelines))
	snapRows, err := r.pool.Query(ctx, `
		SELECT s.timeline_id, s.tick, s.state_json, s.state_hash, s.summary
		FROM snapshots s
		JOIN timelines t ON t.id = s.timeline_id
		WHERE t.universe_id = $1
		ORDER BY s.timeline_id, s.tick ASC
	`, universeID)
	if err != nil {
		return ExportDocument{}, fmt.Errorf("export snapshots: %w", err)
	}
	for snapRows.Next() {
		var tlID uuid.UUID
		var es ExportSnapshot
		var stateRaw, sumRaw []byte
		if err := snapRows.Scan(&tlID, &es.Tick, &stateRaw, &es.StateHash, &sumRaw); err != nil {
			snapRows.Close()
			return ExportDocument{}, err
		}
		_ = json.Unmarshal(stateRaw, &es.State)
		_ = json.Unmarshal(sumRaw, &es.Summary)
		snapsByTimeline[tlID] = append(snapsByTimeline[tlID], es)
	}
	snapRows.Close()
	if err := snapRows.Err(); err != nil {
		return ExportDocument{}, err
	}

	for _, tl := range timelines {
		tlRules, err := timelineRepo.ListRulesByTimeline(ctx, tl.ID)
		if err != nil {
			return ExportDocument{}, err
		}
		tlEvents, err := timelineRepo.ListEventsByTimeline(ctx, tl.ID)
		if err != nil {
			return ExportDocument{}, err
		}
		tlExecs, err := timelineRepo.ListEventExecutions(ctx, tl.ID)
		if err != nil {
			return ExportDocument{}, err
		}

		parentRef := ""
		if tl.ParentTimelineID != nil {
			parentRef = refByID[*tl.ParentTimelineID]
		}

		expTL := ExportTimeline{
			Ref:             refByID[tl.ID],
			ParentRef:       parentRef,
			ForkTick:        tl.ForkTick,
			Name:            tl.Name,
			Description:     tl.Description,
			CurrentTick:     tl.CurrentTick,
			Config:          tl.Config,
			Status:          tl.Status,
			IsRoot:          tl.IsRoot,
			Rules:           make([]ExportRule, 0, len(tlRules)),
			Events:          make([]ExportEvent, 0, len(tlEvents)),
			EventExecutions: make([]ExportEventExecution, 0, len(tlExecs)),
			Snapshots:       snapsByTimeline[tl.ID],
		}
		for _, rl := range tlRules {
			expTL.Rules = append(expTL.Rules, ExportRule{
				Key: rl.Key, Name: rl.Name, Description: rl.Description,
				Priority: rl.Priority, Enabled: rl.Enabled, Condition: rl.Condition, Effect: rl.Effect,
			})
		}
		for _, ev := range tlEvents {
			expTL.Events = append(expTL.Events, ExportEvent{
				Key: ev.Key, Name: ev.Name, Description: ev.Description, EventType: ev.EventType,
				ScheduledTick: ev.ScheduledTick, Condition: ev.Condition, OneTime: ev.OneTime,
				Priority: ev.Priority, Effects: ev.Effects, Status: ev.Status, ExecutedTick: ev.ExecutedTick,
			})
		}
		for _, ex := range tlExecs {
			expTL.EventExecutions = append(expTL.EventExecutions, ExportEventExecution{
				EventKey: ex.EventKey, EventName: ex.EventName, EventType: ex.EventType,
				Tick: ex.Tick, EffectsApplied: ex.EffectsApplied,
			})
		}
		doc.Timelines = append(doc.Timelines, expTL)
	}

	return doc, nil
}

// ValidateExportDocument validates an imported universe document thoroughly before persistence.
func ValidateExportDocument(doc ExportDocument) ([]ExportTimeline, error) {
	if doc.FormatVersion != ExportFormatVersion {
		return nil, fmt.Errorf("unsupported format_version %d (expected %d)", doc.FormatVersion, ExportFormatVersion)
	}
	if len(doc.Universe.Name) == 0 || len(doc.Universe.Name) > 120 {
		return nil, fmt.Errorf("universe name must be 1-120 characters")
	}
	if err := engine.ValidateRuleConfig(doc.Universe.InitialConfig); err != nil {
		return nil, fmt.Errorf("invalid universe initial_config: %w", err)
	}

	factions := make([]domain.Faction, 0, len(doc.Factions))
	for _, f := range doc.Factions {
		factions = append(factions, domain.Faction{
			Key: f.Key, Name: f.Name, Description: f.Description,
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}
	rels := make([]domain.Relationship, 0, len(doc.Relationships))
	for _, rel := range doc.Relationships {
		rels = append(rels, domain.Relationship{
			SourceFactionKey: rel.SourceFactionKey, TargetFactionKey: rel.TargetFactionKey,
			Score: rel.Score, Status: rel.Status,
		})
	}
	if _, err := engine.BuildInitialState(doc.Universe.Seed, factions, rels); err != nil {
		return nil, fmt.Errorf("invalid initial entities: %w", err)
	}

	for _, rl := range doc.Rules {
		if err := engine.ValidateSimulationRule(domain.SimulationRule{
			Key: rl.Key, Name: rl.Name, Description: rl.Description,
			Priority: rl.Priority, Enabled: rl.Enabled, Condition: rl.Condition, Effect: rl.Effect,
		}); err != nil {
			return nil, fmt.Errorf("invalid universe rule %q: %w", rl.Key, err)
		}
	}

	if len(doc.Timelines) == 0 {
		return nil, fmt.Errorf("import document must contain at least one root timeline")
	}

	byRef := make(map[string]ExportTimeline, len(doc.Timelines))
	rootCount := 0
	for _, tl := range doc.Timelines {
		if tl.Ref == "" {
			return nil, fmt.Errorf("timeline missing ref identifier")
		}
		if _, dup := byRef[tl.Ref]; dup {
			return nil, fmt.Errorf("duplicate timeline ref %q", tl.Ref)
		}
		if tl.Name == "" || len(tl.Name) > 120 {
			return nil, fmt.Errorf("timeline %q name must be 1-120 characters", tl.Ref)
		}
		if err := engine.ValidateRuleConfig(tl.Config); err != nil {
			return nil, fmt.Errorf("timeline %q config invalid: %w", tl.Ref, err)
		}
		if tl.ForkTick < 0 || tl.CurrentTick < tl.ForkTick {
			return nil, fmt.Errorf("timeline %q has invalid fork_tick (%d) or current_tick (%d)", tl.Ref, tl.ForkTick, tl.CurrentTick)
		}
		if tl.Status != "" && tl.Status != "active" && tl.Status != "archived" {
			return nil, fmt.Errorf("timeline %q has invalid status %q", tl.Ref, tl.Status)
		}
		if tl.IsRoot {
			rootCount++
			if tl.ParentRef != "" || tl.ForkTick != 0 {
				return nil, fmt.Errorf("root timeline %q must have no parent and fork_tick 0", tl.Ref)
			}
		} else if tl.ParentRef == "" {
			return nil, fmt.Errorf("non-root timeline %q must specify parent_ref", tl.Ref)
		}
		byRef[tl.Ref] = tl
	}
	if rootCount != 1 {
		return nil, fmt.Errorf("import document must contain exactly 1 root timeline (found %d)", rootCount)
	}

	// Cycle detection + topological ordering (parent before child).
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make(map[string]int, len(byRef))
	ordered := make([]ExportTimeline, 0, len(byRef))

	var dfs func(ref string) error
	dfs = func(ref string) error {
		if color[ref] == visiting {
			return fmt.Errorf("cyclic timeline reference detected involving %q", ref)
		}
		if color[ref] == visited {
			return nil
		}
		color[ref] = visiting
		tl := byRef[ref]
		if tl.ParentRef != "" {
			parent, ok := byRef[tl.ParentRef]
			if !ok {
				return fmt.Errorf("timeline %q references unknown parent_ref %q", ref, tl.ParentRef)
			}
			if tl.ForkTick > parent.CurrentTick {
				return fmt.Errorf("timeline %q fork_tick %d exceeds parent %q current_tick %d", ref, tl.ForkTick, tl.ParentRef, parent.CurrentTick)
			}
			if err := dfs(tl.ParentRef); err != nil {
				return err
			}
		}
		color[ref] = visited
		ordered = append(ordered, tl)
		return nil
	}

	refs := make([]string, 0, len(byRef))
	for ref := range byRef {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for _, ref := range refs {
		if err := dfs(ref); err != nil {
			return nil, err
		}
	}

	// Validate timeline rules, events, and snapshots.
	for _, tl := range ordered {
		for _, rl := range tl.Rules {
			if err := engine.ValidateSimulationRule(domain.SimulationRule{
				Key: rl.Key, Name: rl.Name, Description: rl.Description,
				Priority: rl.Priority, Enabled: rl.Enabled, Condition: rl.Condition, Effect: rl.Effect,
			}); err != nil {
				return nil, fmt.Errorf("timeline %q rule %q invalid: %w", tl.Ref, rl.Key, err)
			}
		}
		evKeys := make(map[string]bool, len(tl.Events))
		for _, ev := range tl.Events {
			if err := engine.ValidateTimelineEvent(domain.TimelineEvent{
				Key: ev.Key, Name: ev.Name, Description: ev.Description, EventType: ev.EventType,
				ScheduledTick: ev.ScheduledTick, Condition: ev.Condition, OneTime: ev.OneTime,
				Priority: ev.Priority, Effects: ev.Effects,
			}); err != nil {
				return nil, fmt.Errorf("timeline %q event %q invalid: %w", tl.Ref, ev.Key, err)
			}
			evKeys[ev.Key] = true
		}
		if len(tl.Snapshots) == 0 {
			return nil, fmt.Errorf("timeline %q must include snapshots", tl.Ref)
		}
		seenTicks := make(map[int64]bool, len(tl.Snapshots))
		for _, snap := range tl.Snapshots {
			if snap.Tick < 0 || snap.Tick > tl.CurrentTick {
				return nil, fmt.Errorf("timeline %q snapshot tick %d out of range [0, %d]", tl.Ref, snap.Tick, tl.CurrentTick)
			}
			if seenTicks[snap.Tick] {
				return nil, fmt.Errorf("timeline %q duplicate snapshot tick %d", tl.Ref, snap.Tick)
			}
			seenTicks[snap.Tick] = true
			for _, f := range snap.State.Factions {
				if err := engine.ValidateFactionValues(f.Key, f.Name, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, f.ProductionModifiers, f.ConsumptionModifiers); err != nil {
					return nil, fmt.Errorf("timeline %q snapshot tick %d faction invalid: %w", tl.Ref, snap.Tick, err)
				}
			}
			computedHash, _, err := engine.ComputeStateHash(snap.State)
			if err != nil {
				return nil, err
			}
			if snap.StateHash != "" && snap.StateHash != computedHash {
				return nil, fmt.Errorf("timeline %q snapshot tick %d hash mismatch (expected %s, got %s)", tl.Ref, snap.Tick, computedHash, snap.StateHash)
			}
		}
		if !seenTicks[tl.CurrentTick] {
			return nil, fmt.Errorf("timeline %q missing snapshot for current_tick %d", tl.Ref, tl.CurrentTick)
		}
	}

	return ordered, nil
}

// ImportUniverse validates and persists an ExportDocument transactionally under ownerID.
func (r *UniverseRepository) ImportUniverse(ctx context.Context, ownerID uuid.UUID, doc ExportDocument) (domain.Universe, error) {
	orderedTimelines, err := ValidateExportDocument(doc)
	if err != nil {
		return domain.Universe{}, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	uID := uuid.New()
	cfgJSON, err := json.Marshal(doc.Universe.InitialConfig)
	if err != nil {
		return domain.Universe{}, err
	}
	schemaVer := doc.Universe.SchemaVersion
	if schemaVer == 0 {
		schemaVer = domain.CurrentSchemaVersion
	}

	var u domain.Universe
	var cfgRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO universes (id, owner_id, name, description, seed, schema_version, initial_config, is_archived)
		VALUES ($1, $2, $3, $4, $5, $6, $7, FALSE)
		RETURNING id, owner_id, name, description, seed, schema_version, initial_config, is_archived, created_at, updated_at
	`, uID, ownerID, doc.Universe.Name, doc.Universe.Description, doc.Universe.Seed, schemaVer, cfgJSON).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &cfgRaw, &u.IsArchived, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return domain.Universe{}, fmt.Errorf("insert imported universe: %w", err)
	}
	_ = json.Unmarshal(cfgRaw, &u.InitialConfig)
	u.AccessRole = "owner"

	factions := make([]domain.Faction, 0, len(doc.Factions))
	for _, f := range doc.Factions {
		factions = append(factions, domain.Faction{
			Key: f.Key, Name: f.Name, Description: f.Description,
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}
	if err := insertFactionsTx(ctx, tx, u.ID, factions); err != nil {
		return domain.Universe{}, err
	}

	rels := make([]domain.Relationship, 0, len(doc.Relationships))
	for _, rel := range doc.Relationships {
		rels = append(rels, domain.Relationship{
			SourceFactionKey: rel.SourceFactionKey, TargetFactionKey: rel.TargetFactionKey,
			Score: rel.Score, Status: rel.Status,
		})
	}
	if err := insertRelationshipsTx(ctx, tx, u.ID, rels); err != nil {
		return domain.Universe{}, err
	}

	for _, rl := range doc.Rules {
		if err := insertRuleTx(ctx, tx, u.ID, nil, domain.SimulationRule{
			Key: rl.Key, Name: rl.Name, Description: rl.Description,
			Priority: rl.Priority, Enabled: rl.Enabled, Condition: rl.Condition, Effect: rl.Effect,
		}); err != nil {
			return domain.Universe{}, err
		}
	}

	idByRef := make(map[string]uuid.UUID, len(orderedTimelines))
	for _, tl := range orderedTimelines {
		tlID := uuid.New()
		idByRef[tl.Ref] = tlID

		var parentID *uuid.UUID
		if tl.ParentRef != "" {
			pid := idByRef[tl.ParentRef]
			parentID = &pid
		}
		tlStatus := tl.Status
		if tlStatus == "" {
			tlStatus = "active"
		}
		tlCfgJSON, err := json.Marshal(tl.Config)
		if err != nil {
			return domain.Universe{}, err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`, tlID, u.ID, parentID, tl.ForkTick, tl.Name, tl.Description, tl.CurrentTick, tlCfgJSON, tlStatus, tl.IsRoot)
		if err != nil {
			return domain.Universe{}, fmt.Errorf("insert imported timeline %q: %w", tl.Ref, err)
		}

		for _, rl := range tl.Rules {
			if err := insertRuleTx(ctx, tx, u.ID, &tlID, domain.SimulationRule{
				Key: rl.Key, Name: rl.Name, Description: rl.Description,
				Priority: rl.Priority, Enabled: rl.Enabled, Condition: rl.Condition, Effect: rl.Effect,
			}); err != nil {
				return domain.Universe{}, err
			}
		}

		eventIDByKey := make(map[string]uuid.UUID, len(tl.Events))
		for _, ev := range tl.Events {
			evID := uuid.New()
			eventIDByKey[ev.Key] = evID
			var condJSON []byte
			if ev.Condition != nil {
				condJSON, err = json.Marshal(ev.Condition)
				if err != nil {
					return domain.Universe{}, err
				}
			}
			effJSON, err := json.Marshal(ev.Effects)
			if err != nil {
				return domain.Universe{}, err
			}
			evStatus := ev.Status
			if evStatus == "" {
				evStatus = "pending"
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO timeline_events (id, timeline_id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status, executed_tick)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			`, evID, tlID, ev.Key, ev.Name, ev.Description, ev.EventType, ev.ScheduledTick, condJSON, ev.OneTime, ev.Priority, effJSON, evStatus, ev.ExecutedTick)
			if err != nil {
				return domain.Universe{}, fmt.Errorf("insert imported event %q: %w", ev.Key, err)
			}
		}

		for _, ex := range tl.EventExecutions {
			evID, ok := eventIDByKey[ex.EventKey]
			if !ok {
				continue
			}
			effJSON, err := json.Marshal(ex.EffectsApplied)
			if err != nil {
				return domain.Universe{}, err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO event_executions (id, timeline_id, event_id, event_key, event_name, event_type, tick, effects_applied)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (timeline_id, event_key, tick) DO NOTHING
			`, uuid.New(), tlID, evID, ex.EventKey, ex.EventName, ex.EventType, ex.Tick, effJSON)
			if err != nil {
				return domain.Universe{}, fmt.Errorf("insert imported event execution: %w", err)
			}
		}

		for _, snap := range tl.Snapshots {
			hash, canonicalBytes, err := engine.ComputeStateHash(snap.State)
			if err != nil {
				return domain.Universe{}, err
			}
			summary := snap.Summary
			if summary.FactionCount == 0 && len(snap.State.Factions) > 0 {
				summary = engine.ComputeSummary(snap.State, 0, 0)
			}
			sumJSON, err := json.Marshal(summary)
			if err != nil {
				return domain.Universe{}, err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash, summary)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, uuid.New(), tlID, snap.Tick, canonicalBytes, hash, sumJSON)
			if err != nil {
				return domain.Universe{}, fmt.Errorf("insert imported snapshot tick %d: %w", snap.Tick, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, err
	}
	return u, nil
}
