package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type TimelineDetail struct {
	Timeline      Timeline               `json:"timeline"`
	Factions      []FactionRecord        `json:"factions"`
	Relationships []RelationshipRecord   `json:"relationships"`
	Rules         []RuleRecord           `json:"rules"`
	AccessRole    string                 `json:"access_role"`
}

func (s *Store) CheckTimelineAccess(ctx context.Context, timelineID, userID uuid.UUID) (string, Timeline, int64, error) {
	var tl Timeline
	var cfgBytes []byte
	var seed int64
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.universe_id, t.parent_timeline_id, t.fork_tick, t.name, t.description,
		       t.is_root, t.current_tick, t.simulation_config, t.status, t.created_at, t.updated_at,
		       u.seed,
		       CASE
		           WHEN u.owner_id = $2 THEN 'owner'
		           WHEN EXISTS (SELECT 1 FROM universe_shares sh WHERE sh.universe_id = u.id AND sh.shared_with_user_id = $2) THEN 'read'
		           ELSE 'none'
		       END AS access_role
		FROM timelines t
		JOIN universes u ON u.id = t.universe_id
		WHERE t.id = $1
	`, timelineID, userID).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description,
		&tl.IsRoot, &tl.CurrentTick, &cfgBytes, &tl.Status, &tl.CreatedAt, &tl.UpdatedAt,
		&seed, &role,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Timeline{}, 0, ErrNotFound
	}
	if err != nil {
		return "", Timeline{}, 0, err
	}
	if role == "none" {
		return "", Timeline{}, 0, ErrForbidden
	}
	if err := json.Unmarshal(cfgBytes, &tl.SimulationConfig); err != nil {
		return "", Timeline{}, 0, err
	}
	return role, tl, seed, nil
}

func (s *Store) ListTimelines(ctx context.Context, universeID, userID uuid.UUID) ([]Timeline, error) {
	if _, _, err := s.CheckUniverseAccess(ctx, universeID, userID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, universe_id, parent_timeline_id, fork_tick, name, description,
		       is_root, current_tick, simulation_config, status, created_at, updated_at
		FROM timelines
		WHERE universe_id = $1
		ORDER BY is_root DESC, fork_tick ASC, created_at ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Timeline, 0)
	for rows.Next() {
		var tl Timeline
		var cfgBytes []byte
		if err := rows.Scan(
			&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description,
			&tl.IsRoot, &tl.CurrentTick, &cfgBytes, &tl.Status, &tl.CreatedAt, &tl.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(cfgBytes, &tl.SimulationConfig); err != nil {
			return nil, err
		}
		out = append(out, tl)
	}
	return out, rows.Err()
}

func (s *Store) GetTimelineDetail(ctx context.Context, timelineID, userID uuid.UUID) (TimelineDetail, error) {
	role, tl, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return TimelineDetail{}, err
	}
	factions, err := s.listFactions(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineDetail{}, err
	}
	rels, err := s.listRelationships(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineDetail{}, err
	}
	rules, err := s.listRules(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineDetail{}, err
	}
	return TimelineDetail{
		Timeline:      tl,
		Factions:      factions,
		Relationships: rels,
		Rules:         rules,
		AccessRole:    role,
	}, nil
}

type UpdateTimelineParams struct {
	Name             *string
	Description      *string
	Status           *string
	SimulationConfig *sim.Config
}

func (s *Store) UpdateTimeline(ctx context.Context, timelineID, userID uuid.UUID, p UpdateTimelineParams) (Timeline, error) {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return Timeline{}, err
	}
	if role != "owner" {
		return Timeline{}, ErrForbidden
	}

	if p.Name != nil {
		trimmed := strings.TrimSpace(*p.Name)
		if trimmed == "" {
			return Timeline{}, fmt.Errorf("%w: timeline name cannot be empty", ErrValidation)
		}
		tl.Name = trimmed
	}
	if p.Description != nil {
		tl.Description = strings.TrimSpace(*p.Description)
	}
	if p.Status != nil {
		if *p.Status != "active" && *p.Status != "archived" {
			return Timeline{}, fmt.Errorf("%w: invalid timeline status", ErrValidation)
		}
		tl.Status = *p.Status
	}
	if p.SimulationConfig != nil {
		if err := sim.ValidateConfig(*p.SimulationConfig); err != nil {
			return Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		tl.SimulationConfig = *p.SimulationConfig
	}

	cfgBytes, _ := json.Marshal(tl.SimulationConfig)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx, `
		UPDATE timelines
		SET name = $2, description = $3, status = $4, simulation_config = $5, updated_at = now()
		WHERE id = $1
		RETURNING updated_at
	`, timelineID, tl.Name, tl.Description, tl.Status, cfgBytes).Scan(&tl.UpdatedAt)
	if err != nil {
		return Timeline{}, err
	}

	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, tl.ID, seed, tl.SimulationConfig); err != nil {
			return Timeline{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return tl, nil
}

func (s *Store) DeleteTimeline(ctx context.Context, timelineID, userID uuid.UUID) error {
	role, tl, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}
	if tl.IsRoot {
		return fmt.Errorf("%w: cannot delete root timeline", ErrConflict)
	}

	var childCount int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE parent_timeline_id = $1`, timelineID).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("%w: cannot delete timeline with existing child branches", ErrConflict)
	}

	_, err = s.pool.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, timelineID)
	return err
}

type ForkTimelineParams struct {
	Name             string
	Description      string
	ForkTick         *int64
	SimulationConfig *sim.Config
}

func (s *Store) ForkTimeline(ctx context.Context, parentTimelineID, userID uuid.UUID, p ForkTimelineParams) (Timeline, error) {
	role, parent, _, err := s.CheckTimelineAccess(ctx, parentTimelineID, userID)
	if err != nil {
		return Timeline{}, err
	}
	if role != "owner" {
		return Timeline{}, ErrForbidden
	}
	if strings.TrimSpace(p.Name) == "" {
		return Timeline{}, fmt.Errorf("%w: branch name is required", ErrValidation)
	}
	forkTick := parent.CurrentTick
	if p.ForkTick != nil {
		forkTick = *p.ForkTick
	}
	if forkTick < 0 || forkTick > parent.CurrentTick {
		return Timeline{}, fmt.Errorf("%w: fork_tick %d out of range [0, %d]", ErrValidation, forkTick, parent.CurrentTick)
	}

	cfg := parent.SimulationConfig
	if p.SimulationConfig != nil {
		if err := sim.ValidateConfig(*p.SimulationConfig); err != nil {
			return Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		cfg = *p.SimulationConfig
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Load parent snapshot at forkTick
	var stateBytes []byte
	var rngState int64
	err = tx.QueryRow(ctx, `
		SELECT state_data, rng_state FROM snapshots
		WHERE timeline_id = $1 AND tick = $2
	`, parentTimelineID, forkTick).Scan(&stateBytes, &rngState)
	if errors.Is(err, pgx.ErrNoRows) {
		return Timeline{}, fmt.Errorf("%w: parent snapshot at tick %d not found", ErrValidation, forkTick)
	}
	if err != nil {
		return Timeline{}, err
	}

	var snapState sim.State
	if err := json.Unmarshal(stateBytes, &snapState); err != nil {
		return Timeline{}, err
	}
	snapState.Config = cfg

	cfgBytes, _ := json.Marshal(cfg)
	var child Timeline
	err = tx.QueryRow(ctx, `
		INSERT INTO timelines (universe_id, parent_timeline_id, fork_tick, name, description, is_root, current_tick, simulation_config, status)
		VALUES ($1, $2, $3, $4, $5, FALSE, $3, $6, 'active')
		RETURNING id, universe_id, parent_timeline_id, fork_tick, name, description, is_root, current_tick, status, created_at, updated_at
	`, parent.UniverseID, parentTimelineID, forkTick, strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), cfgBytes).Scan(
		&child.ID, &child.UniverseID, &child.ParentTimelineID, &child.ForkTick, &child.Name, &child.Description,
		&child.IsRoot, &child.CurrentTick, &child.Status, &child.CreatedAt, &child.UpdatedAt,
	)
	if err != nil {
		return Timeline{}, err
	}
	child.SimulationConfig = cfg

	// Insert isolated faction rows from parent's exact snapshot at forkTick
	factionIDs := make(map[string]uuid.UUID, len(snapState.Factions))
	for _, f := range snapState.Factions {
		pmBytes, _ := json.Marshal(f.ProductionModifiers)
		cmBytes, _ := json.Marshal(f.ConsumptionModifiers)
		var fid uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO factions (timeline_id, stable_key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id
		`, child.ID, f.StableKey, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pmBytes, cmBytes).Scan(&fid)
		if err != nil {
			return Timeline{}, err
		}
		factionIDs[f.StableKey] = fid
	}

	for _, r := range snapState.Relationships {
		srcID, ok1 := factionIDs[r.SourceFactionKey]
		dstID, ok2 := factionIDs[r.TargetFactionKey]
		if !ok1 || !ok2 {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO relationships (timeline_id, source_faction_id, target_faction_id, score, status)
			VALUES ($1, $2, $3, $4, $5)
		`, child.ID, srcID, dstID, r.Score, r.Status)
		if err != nil {
			return Timeline{}, err
		}
	}

	// Copy rules from parent's snapshot at forkTick (or current rules if forkTick == parent.CurrentTick)
	for _, rule := range snapState.Rules {
		var condBytes []byte
		if rule.Condition != nil {
			condBytes, _ = json.Marshal(rule.Condition)
		}
		effBytes, _ := json.Marshal(rule.Effects)
		_, err = tx.Exec(ctx, `
			INSERT INTO simulation_rules (timeline_id, stable_key, name, description, priority, enabled, condition, effects)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, child.ID, rule.StableKey, rule.Name, rule.Description, rule.Priority, rule.Enabled, condBytes, effBytes)
		if err != nil {
			return Timeline{}, err
		}
	}

	// Copy event executions from parent up to forkTick so historical record & one-time event idempotency are preserved
	firedSet := make(map[string]int64)
	execRows, err := tx.Query(ctx, `
		SELECT event_kind, event_id, event_stable_key, event_name, execution_tick, applied_effects
		FROM event_executions
		WHERE timeline_id = $1 AND execution_tick <= $2
		ORDER BY execution_tick ASC, event_stable_key ASC
	`, parentTimelineID, forkTick)
	if err != nil {
		return Timeline{}, err
	}
	type execCopy struct {
		kind, key, name string
		id              uuid.UUID
		tick            int64
		effects         []byte
	}
	var copiedExecs []execCopy
	for execRows.Next() {
		var ec execCopy
		if err := execRows.Scan(&ec.kind, &ec.id, &ec.key, &ec.name, &ec.tick, &ec.effects); err != nil {
			execRows.Close()
			return Timeline{}, err
		}
		copiedExecs = append(copiedExecs, ec)
		firedSet[ec.kind+":"+ec.key] = ec.tick
	}
	execRows.Close()

	// Clone scheduled events from parent, preserving execution only if <= forkTick
	schedRows, err := tx.Query(ctx, `
		SELECT stable_key, name, description, trigger_tick, effects, status
		FROM scheduled_events
		WHERE timeline_id = $1
		ORDER BY stable_key ASC
	`, parentTimelineID)
	if err != nil {
		return Timeline{}, err
	}
	type schedRow struct {
		key, name, desc, status string
		triggerTick             int64
		effects                 []byte
	}
	var schedList []schedRow
	for schedRows.Next() {
		var sr schedRow
		if err := schedRows.Scan(&sr.key, &sr.name, &sr.desc, &sr.triggerTick, &sr.effects, &sr.status); err != nil {
			schedRows.Close()
			return Timeline{}, err
		}
		schedList = append(schedList, sr)
	}
	schedRows.Close()

	schedIDMap := make(map[string]uuid.UUID)
	for _, sr := range schedList {
		status := "pending"
		var execTick *int64
		if sr.status == "cancelled" {
			status = "cancelled"
		} else if t, ok := firedSet["scheduled:"+sr.key]; ok {
			status = "executed"
			execTick = &t
		}
		var newID uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO scheduled_events (timeline_id, stable_key, name, description, trigger_tick, effects, status, execution_tick)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, child.ID, sr.key, sr.name, sr.desc, sr.triggerTick, sr.effects, status, execTick).Scan(&newID)
		if err != nil {
			return Timeline{}, err
		}
		schedIDMap[sr.key] = newID
	}

	// Clone conditional events from parent, preserving execution only if <= forkTick
	condRows, err := tx.Query(ctx, `
		SELECT stable_key, name, description, condition, effects, one_time, status
		FROM conditional_events
		WHERE timeline_id = $1
		ORDER BY stable_key ASC
	`, parentTimelineID)
	if err != nil {
		return Timeline{}, err
	}
	type condRow struct {
		key, name, desc, status string
		oneTime                 bool
		cond, effects           []byte
	}
	var condList []condRow
	for condRows.Next() {
		var cr condRow
		if err := condRows.Scan(&cr.key, &cr.name, &cr.desc, &cr.cond, &cr.effects, &cr.oneTime, &cr.status); err != nil {
			condRows.Close()
			return Timeline{}, err
		}
		condList = append(condList, cr)
	}
	condRows.Close()

	condIDMap := make(map[string]uuid.UUID)
	for _, cr := range condList {
		status := "pending"
		var execTick *int64
		if cr.status == "cancelled" {
			status = "cancelled"
		} else if t, ok := firedSet["conditional:"+cr.key]; ok && cr.oneTime {
			status = "executed"
			execTick = &t
		}
		var newID uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO conditional_events (timeline_id, stable_key, name, description, condition, effects, one_time, status, execution_tick)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`, child.ID, cr.key, cr.name, cr.desc, cr.cond, cr.effects, cr.oneTime, status, execTick).Scan(&newID)
		if err != nil {
			return Timeline{}, err
		}
		condIDMap[cr.key] = newID
	}

	for _, ec := range copiedExecs {
		evID := ec.id
		if ec.kind == "scheduled" {
			if id, ok := schedIDMap[ec.key]; ok {
				evID = id
			}
		} else if id, ok := condIDMap[ec.key]; ok {
			evID = id
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO event_executions (timeline_id, event_kind, event_id, event_stable_key, event_name, execution_tick, applied_effects)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, child.ID, ec.kind, evID, ec.key, ec.name, ec.tick, ec.effects)
		if err != nil {
			return Timeline{}, err
		}
	}

	if err := insertSnapshotTx(ctx, tx, child.ID, snapState, 0); err != nil {
		return Timeline{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return child, nil
}

// Factions & Relationships CRUD on a timeline
func (s *Store) UpsertFaction(ctx context.Context, timelineID, userID uuid.UUID, f sim.Faction) (FactionRecord, error) {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return FactionRecord{}, err
	}
	if role != "owner" {
		return FactionRecord{}, ErrForbidden
	}
	if f.ProductionModifiers == (sim.ProductionModifiers{}) {
		f.ProductionModifiers = sim.DefaultProductionModifiers()
	}
	if f.ConsumptionModifiers == (sim.ConsumptionModifiers{}) {
		f.ConsumptionModifiers = sim.DefaultConsumptionModifiers()
	}
	if err := sim.ValidateFaction(f); err != nil {
		return FactionRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}

	pmBytes, _ := json.Marshal(f.ProductionModifiers)
	cmBytes, _ := json.Marshal(f.ConsumptionModifiers)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FactionRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rec FactionRecord
	var pmOut, cmOut []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO factions (timeline_id, stable_key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (timeline_id, stable_key) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			population = EXCLUDED.population,
			food = EXCLUDED.food,
			energy = EXCLUDED.energy,
			materials = EXCLUDED.materials,
			technology = EXCLUDED.technology,
			stability = EXCLUDED.stability,
			production_modifiers = EXCLUDED.production_modifiers,
			consumption_modifiers = EXCLUDED.consumption_modifiers,
			updated_at = now()
		RETURNING id, timeline_id, stable_key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, created_at, updated_at
	`, timelineID, f.StableKey, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pmBytes, cmBytes).Scan(
		&rec.ID, &rec.TimelineID, &rec.StableKey, &rec.Name, &rec.Description, &rec.Population, &rec.Food, &rec.Energy,
		&rec.Materials, &rec.Technology, &rec.Stability, &pmOut, &cmOut, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return FactionRecord{}, err
	}
	_ = json.Unmarshal(pmOut, &rec.ProductionModifiers)
	_ = json.Unmarshal(cmOut, &rec.ConsumptionModifiers)

	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return FactionRecord{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return FactionRecord{}, err
	}
	return rec, nil
}

func (s *Store) DeleteFaction(ctx context.Context, timelineID, userID uuid.UUID, stableKey string) error {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `DELETE FROM factions WHERE timeline_id = $1 AND stable_key = $2`, timelineID, stableKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) UpsertRelationship(ctx context.Context, timelineID, userID uuid.UUID, r sim.Relationship) (RelationshipRecord, error) {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return RelationshipRecord{}, err
	}
	if role != "owner" {
		return RelationshipRecord{}, ErrForbidden
	}
	if err := sim.ValidateRelationship(r); err != nil {
		return RelationshipRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	if r.Status == "" {
		r.Status = sim.DeriveRelationshipStatus(r.Score)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RelationshipRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var srcID, dstID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM factions WHERE timeline_id = $1 AND stable_key = $2`, timelineID, r.SourceFactionKey).Scan(&srcID); err != nil {
		return RelationshipRecord{}, fmt.Errorf("%w: source faction not found", ErrValidation)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM factions WHERE timeline_id = $1 AND stable_key = $2`, timelineID, r.TargetFactionKey).Scan(&dstID); err != nil {
		return RelationshipRecord{}, fmt.Errorf("%w: target faction not found", ErrValidation)
	}

	var rec RelationshipRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO relationships (timeline_id, source_faction_id, target_faction_id, score, status)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (timeline_id, source_faction_id, target_faction_id) DO UPDATE SET
			score = EXCLUDED.score,
			status = EXCLUDED.status,
			updated_at = now()
		RETURNING id, timeline_id, source_faction_id, target_faction_id, score, status, created_at, updated_at
	`, timelineID, srcID, dstID, r.Score, r.Status).Scan(
		&rec.ID, &rec.TimelineID, &rec.SourceFactionID, &rec.TargetFactionID, &rec.Score, &rec.Status, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return RelationshipRecord{}, err
	}
	rec.SourceFactionKey = r.SourceFactionKey
	rec.TargetFactionKey = r.TargetFactionKey

	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return RelationshipRecord{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RelationshipRecord{}, err
	}
	return rec, nil
}

func (s *Store) DeleteRelationship(ctx context.Context, timelineID, userID, relID uuid.UUID) error {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `DELETE FROM relationships WHERE timeline_id = $1 AND id = $2`, timelineID, relID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Rules CRUD
func (s *Store) UpsertRule(ctx context.Context, timelineID, userID uuid.UUID, r sim.Rule) (RuleRecord, error) {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return RuleRecord{}, err
	}
	if role != "owner" {
		return RuleRecord{}, ErrForbidden
	}
	if err := sim.ValidateRule(r); err != nil {
		return RuleRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}

	var condBytes []byte
	if r.Condition != nil {
		condBytes, _ = json.Marshal(r.Condition)
	}
	effBytes, _ := json.Marshal(r.Effects)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RuleRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rec RuleRecord
	var condOut, effOut []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO simulation_rules (timeline_id, stable_key, name, description, priority, enabled, condition, effects)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (timeline_id, stable_key) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			priority = EXCLUDED.priority,
			enabled = EXCLUDED.enabled,
			condition = EXCLUDED.condition,
			effects = EXCLUDED.effects,
			updated_at = now()
		RETURNING id, timeline_id, stable_key, name, description, priority, enabled, condition, effects, created_at, updated_at
	`, timelineID, r.StableKey, r.Name, r.Description, r.Priority, r.Enabled, condBytes, effBytes).Scan(
		&rec.ID, &rec.TimelineID, &rec.StableKey, &rec.Name, &rec.Description, &rec.Priority, &rec.Enabled,
		&condOut, &effOut, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return RuleRecord{}, err
	}
	if len(condOut) > 0 {
		var c sim.Condition
		if err := json.Unmarshal(condOut, &c); err == nil {
			rec.Condition = &c
		}
	}
	_ = json.Unmarshal(effOut, &rec.Effects)

	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return RuleRecord{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RuleRecord{}, err
	}
	return rec, nil
}

func (s *Store) DeleteRule(ctx context.Context, timelineID, userID uuid.UUID, stableKey string) error {
	role, tl, seed, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `DELETE FROM simulation_rules WHERE timeline_id = $1 AND stable_key = $2`, timelineID, stableKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if tl.CurrentTick == 0 {
		if err := rebuildTickZeroSnapshotTx(ctx, tx, timelineID, seed, tl.SimulationConfig); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Events CRUD & Listing
func (s *Store) CreateScheduledEvent(ctx context.Context, timelineID, userID uuid.UUID, ev sim.ScheduledEvent) (ScheduledEventRecord, error) {
	role, tl, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return ScheduledEventRecord{}, err
	}
	if role != "owner" {
		return ScheduledEventRecord{}, ErrForbidden
	}
	if err := sim.ValidateScheduledEvent(ev); err != nil {
		return ScheduledEventRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	if ev.TriggerTick <= tl.CurrentTick {
		return ScheduledEventRecord{}, fmt.Errorf("%w: trigger_tick must be greater than current_tick (%d)", ErrValidation, tl.CurrentTick)
	}

	effBytes, _ := json.Marshal(ev.Effects)
	var rec ScheduledEventRecord
	var effOut []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO scheduled_events (timeline_id, stable_key, name, description, trigger_tick, effects, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		RETURNING id, timeline_id, stable_key, name, description, trigger_tick, effects, status, execution_tick, created_at, updated_at
	`, timelineID, ev.StableKey, ev.Name, ev.Description, ev.TriggerTick, effBytes).Scan(
		&rec.ID, &rec.TimelineID, &rec.StableKey, &rec.Name, &rec.Description, &rec.TriggerTick,
		&effOut, &rec.Status, &rec.ExecutionTick, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ScheduledEventRecord{}, fmt.Errorf("%w: scheduled event stable_key already exists on timeline", ErrConflict)
		}
		return ScheduledEventRecord{}, err
	}
	_ = json.Unmarshal(effOut, &rec.Effects)
	return rec, nil
}

func (s *Store) CreateConditionalEvent(ctx context.Context, timelineID, userID uuid.UUID, ev sim.ConditionalEvent) (ConditionalEventRecord, error) {
	role, _, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return ConditionalEventRecord{}, err
	}
	if role != "owner" {
		return ConditionalEventRecord{}, ErrForbidden
	}
	if err := sim.ValidateConditionalEvent(ev); err != nil {
		return ConditionalEventRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}

	condBytes, _ := json.Marshal(ev.Condition)
	effBytes, _ := json.Marshal(ev.Effects)
	var rec ConditionalEventRecord
	var condOut, effOut []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO conditional_events (timeline_id, stable_key, name, description, condition, effects, one_time, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending')
		RETURNING id, timeline_id, stable_key, name, description, condition, effects, one_time, status, execution_tick, created_at, updated_at
	`, timelineID, ev.StableKey, ev.Name, ev.Description, condBytes, effBytes, ev.OneTime).Scan(
		&rec.ID, &rec.TimelineID, &rec.StableKey, &rec.Name, &rec.Description, &condOut,
		&effOut, &rec.OneTime, &rec.Status, &rec.ExecutionTick, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ConditionalEventRecord{}, fmt.Errorf("%w: conditional event stable_key already exists on timeline", ErrConflict)
		}
		return ConditionalEventRecord{}, err
	}
	_ = json.Unmarshal(condOut, &rec.Condition)
	_ = json.Unmarshal(effOut, &rec.Effects)
	return rec, nil
}

type TimelineEvents struct {
	Scheduled   []ScheduledEventRecord   `json:"scheduled_events"`
	Conditional []ConditionalEventRecord `json:"conditional_events"`
	Executions  []EventExecutionRecord   `json:"executions"`
}

func (s *Store) ListTimelineEvents(ctx context.Context, timelineID, userID uuid.UUID) (TimelineEvents, error) {
	if _, _, _, err := s.CheckTimelineAccess(ctx, timelineID, userID); err != nil {
		return TimelineEvents{}, err
	}

	sched, err := s.listScheduledEvents(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineEvents{}, err
	}
	cond, err := s.listConditionalEvents(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineEvents{}, err
	}
	execs, err := s.listEventExecutions(ctx, s.pool, timelineID)
	if err != nil {
		return TimelineEvents{}, err
	}

	return TimelineEvents{
		Scheduled:   sched,
		Conditional: cond,
		Executions:  execs,
	}, nil
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID, userID uuid.UUID, fromTick, toTick *int64) ([]SnapshotRecord, error) {
	if _, _, _, err := s.CheckTimelineAccess(ctx, timelineID, userID); err != nil {
		return nil, err
	}

	query := `
		SELECT id, timeline_id, tick, state_hash, rng_state, state_data, summary, created_at
		FROM snapshots
		WHERE timeline_id = $1
	`
	args := []any{timelineID}
	if fromTick != nil {
		args = append(args, *fromTick)
		query += fmt.Sprintf(" AND tick >= $%d", len(args))
	}
	if toTick != nil {
		args = append(args, *toTick)
		query += fmt.Sprintf(" AND tick <= $%d", len(args))
	}
	query += " ORDER BY tick ASC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SnapshotRecord, 0)
	for rows.Next() {
		var rec SnapshotRecord
		var stateBytes, sumBytes []byte
		if err := rows.Scan(&rec.ID, &rec.TimelineID, &rec.Tick, &rec.StateHash, &rec.RNGState, &stateBytes, &sumBytes, &rec.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(stateBytes, &rec.StateData)
		_ = json.Unmarshal(sumBytes, &rec.Summary)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) GetSnapshot(ctx context.Context, timelineID, userID uuid.UUID, tick int64) (SnapshotRecord, error) {
	if _, _, _, err := s.CheckTimelineAccess(ctx, timelineID, userID); err != nil {
		return SnapshotRecord{}, err
	}

	var rec SnapshotRecord
	var stateBytes, sumBytes []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, timeline_id, tick, state_hash, rng_state, state_data, summary, created_at
		FROM snapshots
		WHERE timeline_id = $1 AND tick = $2
	`, timelineID, tick).Scan(&rec.ID, &rec.TimelineID, &rec.Tick, &rec.StateHash, &rec.RNGState, &stateBytes, &sumBytes, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SnapshotRecord{}, ErrNotFound
	}
	if err != nil {
		return SnapshotRecord{}, err
	}
	_ = json.Unmarshal(stateBytes, &rec.StateData)
	_ = json.Unmarshal(sumBytes, &rec.Summary)
	return rec, nil
}

type ReplayVerification struct {
	TimelineID      uuid.UUID `json:"timeline_id"`
	StartTick       int64     `json:"start_tick"`
	EndTick         int64     `json:"end_tick"`
	TicksVerified   int64     `json:"ticks_verified"`
	Consistent      bool      `json:"consistent"`
	MismatchTick    *int64    `json:"mismatch_tick,omitempty"`
	StoredHash      string    `json:"stored_hash,omitempty"`
	ReplayedHash    string    `json:"replayed_hash,omitempty"`
	FinalStateHash  string    `json:"final_state_hash"`
}

func (s *Store) ReplayAndVerifyTimeline(ctx context.Context, timelineID, userID uuid.UUID) (ReplayVerification, error) {
	_, tl, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return ReplayVerification{}, err
	}
	snaps, err := s.ListSnapshots(ctx, timelineID, userID, nil, nil)
	if err != nil {
		return ReplayVerification{}, err
	}
	if len(snaps) == 0 {
		return ReplayVerification{}, ErrNotFound
	}

	sched, err := s.listScheduledEvents(ctx, s.pool, timelineID)
	if err != nil {
		return ReplayVerification{}, err
	}
	cond, err := s.listConditionalEvents(ctx, s.pool, timelineID)
	if err != nil {
		return ReplayVerification{}, err
	}

	startSnap := snaps[0]
	initial := startSnap.StateData
	// Ensure scheduled & conditional events from timeline are loaded with pre-start execution flags
	initial.ScheduledEvents = make([]sim.ScheduledEvent, 0, len(sched))
	for _, ev := range sched {
		if ev.TriggerTick > startSnap.Tick {
			initial.ScheduledEvents = append(initial.ScheduledEvents, sim.ScheduledEvent{
				StableKey:   ev.StableKey,
				Name:        ev.Name,
				Description: ev.Description,
				TriggerTick: ev.TriggerTick,
				Effects:     ev.Effects,
				Cancelled:   ev.Status == "cancelled",
			})
		}
	}
	firedBeforeStart := make(map[string]bool)
	for _, k := range initial.FiredOneTimeEvents {
		firedBeforeStart[k] = true
	}
	initial.ConditionalEvents = make([]sim.ConditionalEvent, 0, len(cond))
	for _, ev := range cond {
		executed := ev.OneTime && firedBeforeStart[ev.StableKey]
		initial.ConditionalEvents = append(initial.ConditionalEvents, sim.ConditionalEvent{
			StableKey:   ev.StableKey,
			Name:        ev.Name,
			Description: ev.Description,
			Condition:   ev.Condition,
			Effects:     ev.Effects,
			OneTime:     ev.OneTime,
			Executed:    executed,
			Cancelled:   ev.Status == "cancelled",
		})
	}

	ticksToRun := tl.CurrentTick - startSnap.Tick
	results, err := sim.Run(initial, ticksToRun)
	if err != nil {
		return ReplayVerification{}, err
	}

	out := ReplayVerification{
		TimelineID:     timelineID,
		StartTick:      startSnap.Tick,
		EndTick:        tl.CurrentTick,
		TicksVerified:  int64(len(results)),
		Consistent:     true,
		FinalStateHash: startSnap.StateHash,
	}

	snapByTick := make(map[int64]SnapshotRecord, len(snaps))
	for _, sn := range snaps {
		snapByTick[sn.Tick] = sn
	}
	for _, res := range results {
		out.FinalStateHash = res.StateHash
		if stored, ok := snapByTick[res.State.Tick]; ok {
			if stored.StateHash != res.StateHash {
				t := res.State.Tick
				out.Consistent = false
				out.MismatchTick = &t
				out.StoredHash = stored.StateHash
				out.ReplayedHash = res.StateHash
				break
			}
		}
	}
	return out, nil
}

// Internal query helpers
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (s *Store) listFactions(ctx context.Context, q querier, timelineID uuid.UUID) ([]FactionRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, timeline_id, stable_key, name, description, population, food, energy, materials,
		       technology, stability, production_modifiers, consumption_modifiers, created_at, updated_at
		FROM factions
		WHERE timeline_id = $1
		ORDER BY stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FactionRecord, 0)
	for rows.Next() {
		var f FactionRecord
		var pm, cm []byte
		if err := rows.Scan(
			&f.ID, &f.TimelineID, &f.StableKey, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy,
			&f.Materials, &f.Technology, &f.Stability, &pm, &cm, &f.CreatedAt, &f.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(pm, &f.ProductionModifiers)
		_ = json.Unmarshal(cm, &f.ConsumptionModifiers)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) listRelationships(ctx context.Context, q querier, timelineID uuid.UUID) ([]RelationshipRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT r.id, r.timeline_id, r.source_faction_id, r.target_faction_id,
		       sf.stable_key, tf.stable_key, r.score, r.status, r.created_at, r.updated_at
		FROM relationships r
		JOIN factions sf ON sf.id = r.source_faction_id
		JOIN factions tf ON tf.id = r.target_faction_id
		WHERE r.timeline_id = $1
		ORDER BY sf.stable_key ASC, tf.stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RelationshipRecord, 0)
	for rows.Next() {
		var r RelationshipRecord
		if err := rows.Scan(
			&r.ID, &r.TimelineID, &r.SourceFactionID, &r.TargetFactionID,
			&r.SourceFactionKey, &r.TargetFactionKey, &r.Score, &r.Status, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) listRules(ctx context.Context, q querier, timelineID uuid.UUID) ([]RuleRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, timeline_id, stable_key, name, description, priority, enabled, condition, effects, created_at, updated_at
		FROM simulation_rules
		WHERE timeline_id = $1
		ORDER BY priority ASC, stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RuleRecord, 0)
	for rows.Next() {
		var r RuleRecord
		var condOut, effOut []byte
		if err := rows.Scan(
			&r.ID, &r.TimelineID, &r.StableKey, &r.Name, &r.Description, &r.Priority, &r.Enabled,
			&condOut, &effOut, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if len(condOut) > 0 {
			var c sim.Condition
			if err := json.Unmarshal(condOut, &c); err == nil {
				r.Condition = &c
			}
		}
		_ = json.Unmarshal(effOut, &r.Effects)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) listScheduledEvents(ctx context.Context, q querier, timelineID uuid.UUID) ([]ScheduledEventRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, timeline_id, stable_key, name, description, trigger_tick, effects, status, execution_tick, created_at, updated_at
		FROM scheduled_events
		WHERE timeline_id = $1
		ORDER BY trigger_tick ASC, stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ScheduledEventRecord, 0)
	for rows.Next() {
		var ev ScheduledEventRecord
		var effOut []byte
		if err := rows.Scan(
			&ev.ID, &ev.TimelineID, &ev.StableKey, &ev.Name, &ev.Description, &ev.TriggerTick,
			&effOut, &ev.Status, &ev.ExecutionTick, &ev.CreatedAt, &ev.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(effOut, &ev.Effects)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) listConditionalEvents(ctx context.Context, q querier, timelineID uuid.UUID) ([]ConditionalEventRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, timeline_id, stable_key, name, description, condition, effects, one_time, status, execution_tick, created_at, updated_at
		FROM conditional_events
		WHERE timeline_id = $1
		ORDER BY stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConditionalEventRecord, 0)
	for rows.Next() {
		var ev ConditionalEventRecord
		var condOut, effOut []byte
		if err := rows.Scan(
			&ev.ID, &ev.TimelineID, &ev.StableKey, &ev.Name, &ev.Description, &condOut,
			&effOut, &ev.OneTime, &ev.Status, &ev.ExecutionTick, &ev.CreatedAt, &ev.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(condOut, &ev.Condition)
		_ = json.Unmarshal(effOut, &ev.Effects)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) listEventExecutions(ctx context.Context, q querier, timelineID uuid.UUID) ([]EventExecutionRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT id, timeline_id, event_kind, event_id, event_stable_key, event_name, execution_tick, applied_effects, created_at
		FROM event_executions
		WHERE timeline_id = $1
		ORDER BY execution_tick ASC, event_stable_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]EventExecutionRecord, 0)
	for rows.Next() {
		var rec EventExecutionRecord
		var effOut []byte
		if err := rows.Scan(
			&rec.ID, &rec.TimelineID, &rec.EventKind, &rec.EventID, &rec.EventStableKey,
			&rec.EventName, &rec.ExecutionTick, &effOut, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(effOut, &rec.AppliedEffects)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func insertSnapshotTx(ctx context.Context, tx pgx.Tx, timelineID uuid.UUID, state sim.State, shortageCount int) error {
	hash, err := sim.ComputeStateHash(state)
	if err != nil {
		return err
	}
	summary := sim.ComputeSummary(state, shortageCount)
	stateBytes, err := json.Marshal(state)
	if err != nil {
		return err
	}
	sumBytes, err := json.Marshal(summary)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO snapshots (timeline_id, tick, state_hash, rng_state, state_data, summary)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (timeline_id, tick) DO UPDATE SET
			state_hash = EXCLUDED.state_hash,
			rng_state = EXCLUDED.rng_state,
			state_data = EXCLUDED.state_data,
			summary = EXCLUDED.summary
	`, timelineID, state.Tick, hash, int64(state.RNGState), stateBytes, sumBytes)
	return err
}

func rebuildTickZeroSnapshotTx(ctx context.Context, tx pgx.Tx, timelineID uuid.UUID, seed int64, cfg sim.Config) error {
	st := &Store{}
	fRecs, err := st.listFactions(ctx, tx, timelineID)
	if err != nil {
		return err
	}
	rRecs, err := st.listRelationships(ctx, tx, timelineID)
	if err != nil {
		return err
	}
	ruleRecs, err := st.listRules(ctx, tx, timelineID)
	if err != nil {
		return err
	}
	schedRecs, err := st.listScheduledEvents(ctx, tx, timelineID)
	if err != nil {
		return err
	}
	condRecs, err := st.listConditionalEvents(ctx, tx, timelineID)
	if err != nil {
		return err
	}

	state := sim.State{
		Tick:               0,
		Seed:               seed,
		RNGState:           sim.InitRNG(seed),
		Config:             cfg,
		Factions:           make([]sim.Faction, 0, len(fRecs)),
		Relationships:      make([]sim.Relationship, 0, len(rRecs)),
		Rules:              make([]sim.Rule, 0, len(ruleRecs)),
		ScheduledEvents:    make([]sim.ScheduledEvent, 0, len(schedRecs)),
		ConditionalEvents:  make([]sim.ConditionalEvent, 0, len(condRecs)),
		FiredOneTimeEvents: []string{},
	}
	for _, f := range fRecs {
		state.Factions = append(state.Factions, sim.Faction{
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
		state.Relationships = append(state.Relationships, sim.Relationship{
			SourceFactionKey: r.SourceFactionKey,
			TargetFactionKey: r.TargetFactionKey,
			Score:            r.Score,
			Status:           r.Status,
		})
	}
	for _, r := range ruleRecs {
		state.Rules = append(state.Rules, sim.Rule{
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
		state.ScheduledEvents = append(state.ScheduledEvents, sim.ScheduledEvent{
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
		state.ConditionalEvents = append(state.ConditionalEvents, sim.ConditionalEvent{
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
	sim.SortStateDeterministically(&state)
	return insertSnapshotTx(ctx, tx, timelineID, state, 0)
}
