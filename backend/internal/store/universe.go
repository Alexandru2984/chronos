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

type CreateUniverseParams struct {
	Name              string
	Description       string
	Seed              int64
	InitialConfig     *sim.Config
	Factions          []sim.Faction
	Relationships     []sim.Relationship
	Rules             []sim.Rule
	ScheduledEvents   []sim.ScheduledEvent
	ConditionalEvents []sim.ConditionalEvent
}

type UpdateUniverseParams struct {
	Name          *string
	Description   *string
	Seed          *int64
	Archived      *bool
	InitialConfig *sim.Config
}

func (s *Store) CheckUniverseAccess(ctx context.Context, universeID, userID uuid.UUID) (string, Universe, error) {
	var u Universe
	var cfgBytes []byte
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.owner_id, owner.username, u.name, u.description, u.seed, u.schema_version,
		       u.initial_config, u.archived, u.created_at, u.updated_at,
		       (SELECT t.id FROM timelines t WHERE t.universe_id = u.id AND t.is_root = TRUE LIMIT 1),
		       (SELECT count(*) FROM timelines t WHERE t.universe_id = u.id),
		       CASE
		           WHEN u.owner_id = $2 THEN 'owner'
		           WHEN EXISTS (SELECT 1 FROM universe_shares sh WHERE sh.universe_id = u.id AND sh.shared_with_user_id = $2) THEN 'read'
		           ELSE 'none'
		       END AS access_role
		FROM universes u
		JOIN users owner ON owner.id = u.owner_id
		WHERE u.id = $1
	`, universeID, userID).Scan(
		&u.ID, &u.OwnerID, &u.OwnerUsername, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
		&cfgBytes, &u.Archived, &u.CreatedAt, &u.UpdatedAt, &u.RootTimelineID, &u.TimelineCount, &role,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Universe{}, ErrNotFound
	}
	if err != nil {
		return "", Universe{}, err
	}
	if role == "none" {
		return "", Universe{}, ErrForbidden
	}
	if err := json.Unmarshal(cfgBytes, &u.InitialConfig); err != nil {
		return "", Universe{}, err
	}
	u.AccessRole = role
	return role, u, nil
}

func (s *Store) CreateUniverse(ctx context.Context, ownerID uuid.UUID, p CreateUniverseParams) (Universe, Timeline, error) {
	if strings.TrimSpace(p.Name) == "" {
		return Universe{}, Timeline{}, fmt.Errorf("%w: universe name is required", ErrValidation)
	}
	cfg := sim.DefaultConfig()
	if p.InitialConfig != nil {
		cfg = *p.InitialConfig
	}
	if err := sim.ValidateConfig(cfg); err != nil {
		return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	for i := range p.Factions {
		if p.Factions[i].ProductionModifiers == (sim.ProductionModifiers{}) {
			p.Factions[i].ProductionModifiers = sim.DefaultProductionModifiers()
		}
		if p.Factions[i].ConsumptionModifiers == (sim.ConsumptionModifiers{}) {
			p.Factions[i].ConsumptionModifiers = sim.DefaultConsumptionModifiers()
		}
		if err := sim.ValidateFaction(p.Factions[i]); err != nil {
			return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
	}
	factionKeySet := make(map[string]bool, len(p.Factions))
	for _, f := range p.Factions {
		if factionKeySet[f.StableKey] {
			return Universe{}, Timeline{}, fmt.Errorf("%w: duplicate faction stable_key %q", ErrValidation, f.StableKey)
		}
		factionKeySet[f.StableKey] = true
	}
	for i := range p.Relationships {
		if err := sim.ValidateRelationship(p.Relationships[i]); err != nil {
			return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		if !factionKeySet[p.Relationships[i].SourceFactionKey] || !factionKeySet[p.Relationships[i].TargetFactionKey] {
			return Universe{}, Timeline{}, fmt.Errorf("%w: relationship references unknown faction", ErrValidation)
		}
		if p.Relationships[i].Status == "" {
			p.Relationships[i].Status = sim.DeriveRelationshipStatus(p.Relationships[i].Score)
		}
	}
	for _, r := range p.Rules {
		if err := sim.ValidateRule(r); err != nil {
			return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
	}
	for _, ev := range p.ScheduledEvents {
		if err := sim.ValidateScheduledEvent(ev); err != nil {
			return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
	}
	for _, ev := range p.ConditionalEvents {
		if err := sim.ValidateConditionalEvent(ev); err != nil {
			return Universe{}, Timeline{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
	}

	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return Universe{}, Timeline{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u Universe
	err = tx.QueryRow(ctx, `
		INSERT INTO universes (owner_id, name, description, seed, schema_version, initial_config)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, owner_id, name, description, seed, schema_version, archived, created_at, updated_at
	`, ownerID, strings.TrimSpace(p.Name), strings.TrimSpace(p.Description), p.Seed, sim.SchemaVersion, cfgBytes).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.Archived, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return Universe{}, Timeline{}, err
	}
	u.InitialConfig = cfg
	u.AccessRole = "owner"

	var tl Timeline
	err = tx.QueryRow(ctx, `
		INSERT INTO timelines (universe_id, parent_timeline_id, fork_tick, name, description, is_root, current_tick, simulation_config, status)
		VALUES ($1, NULL, 0, 'Root Timeline', 'Primary canonical timeline', TRUE, 0, $2, 'active')
		RETURNING id, universe_id, parent_timeline_id, fork_tick, name, description, is_root, current_tick, status, created_at, updated_at
	`, u.ID, cfgBytes).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description, &tl.IsRoot, &tl.CurrentTick, &tl.Status, &tl.CreatedAt, &tl.UpdatedAt,
	)
	if err != nil {
		return Universe{}, Timeline{}, err
	}
	tl.SimulationConfig = cfg
	u.RootTimelineID = &tl.ID
	u.TimelineCount = 1

	factionIDs := make(map[string]uuid.UUID, len(p.Factions))
	for _, f := range p.Factions {
		pmBytes, _ := json.Marshal(f.ProductionModifiers)
		cmBytes, _ := json.Marshal(f.ConsumptionModifiers)
		var fid uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO factions (timeline_id, stable_key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id
		`, tl.ID, f.StableKey, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pmBytes, cmBytes).Scan(&fid)
		if err != nil {
			return Universe{}, Timeline{}, err
		}
		factionIDs[f.StableKey] = fid
	}

	for _, r := range p.Relationships {
		_, err = tx.Exec(ctx, `
			INSERT INTO relationships (timeline_id, source_faction_id, target_faction_id, score, status)
			VALUES ($1, $2, $3, $4, $5)
		`, tl.ID, factionIDs[r.SourceFactionKey], factionIDs[r.TargetFactionKey], r.Score, r.Status)
		if err != nil {
			return Universe{}, Timeline{}, err
		}
	}

	for _, rule := range p.Rules {
		var condBytes []byte
		if rule.Condition != nil {
			condBytes, _ = json.Marshal(rule.Condition)
		}
		effBytes, _ := json.Marshal(rule.Effects)
		_, err = tx.Exec(ctx, `
			INSERT INTO simulation_rules (timeline_id, stable_key, name, description, priority, enabled, condition, effects)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, tl.ID, rule.StableKey, rule.Name, rule.Description, rule.Priority, rule.Enabled, condBytes, effBytes)
		if err != nil {
			return Universe{}, Timeline{}, err
		}
	}

	for _, ev := range p.ScheduledEvents {
		effBytes, _ := json.Marshal(ev.Effects)
		_, err = tx.Exec(ctx, `
			INSERT INTO scheduled_events (timeline_id, stable_key, name, description, trigger_tick, effects, status)
			VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		`, tl.ID, ev.StableKey, ev.Name, ev.Description, ev.TriggerTick, effBytes)
		if err != nil {
			return Universe{}, Timeline{}, err
		}
	}

	for _, ev := range p.ConditionalEvents {
		condBytes, _ := json.Marshal(ev.Condition)
		effBytes, _ := json.Marshal(ev.Effects)
		_, err = tx.Exec(ctx, `
			INSERT INTO conditional_events (timeline_id, stable_key, name, description, condition, effects, one_time, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending')
		`, tl.ID, ev.StableKey, ev.Name, ev.Description, condBytes, effBytes, ev.OneTime)
		if err != nil {
			return Universe{}, Timeline{}, err
		}
	}

	initState := sim.State{
		Tick:               0,
		Seed:               u.Seed,
		RNGState:           sim.InitRNG(u.Seed),
		Config:             cfg,
		Factions:           p.Factions,
		Relationships:      p.Relationships,
		Rules:              p.Rules,
		ScheduledEvents:    p.ScheduledEvents,
		ConditionalEvents:  p.ConditionalEvents,
		FiredOneTimeEvents: []string{},
	}
	sim.SortStateDeterministically(&initState)
	if err := insertSnapshotTx(ctx, tx, tl.ID, initState, 0); err != nil {
		return Universe{}, Timeline{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Universe{}, Timeline{}, err
	}
	return u, tl, nil
}

func (s *Store) ListUniverses(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Universe, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.owner_id, owner.username, u.name, u.description, u.seed, u.schema_version,
		       u.initial_config, u.archived, u.created_at, u.updated_at,
		       (SELECT t.id FROM timelines t WHERE t.universe_id = u.id AND t.is_root = TRUE LIMIT 1),
		       (SELECT count(*) FROM timelines t WHERE t.universe_id = u.id),
		       CASE WHEN u.owner_id = $1 THEN 'owner' ELSE 'read' END AS access_role
		FROM universes u
		JOIN users owner ON owner.id = u.owner_id
		WHERE (u.owner_id = $1 OR EXISTS (
			SELECT 1 FROM universe_shares sh WHERE sh.universe_id = u.id AND sh.shared_with_user_id = $1
		))
		AND ($2 OR u.archived = FALSE)
		ORDER BY u.updated_at DESC
	`, userID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Universe, 0)
	for rows.Next() {
		var u Universe
		var cfgBytes []byte
		if err := rows.Scan(
			&u.ID, &u.OwnerID, &u.OwnerUsername, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
			&cfgBytes, &u.Archived, &u.CreatedAt, &u.UpdatedAt, &u.RootTimelineID, &u.TimelineCount, &u.AccessRole,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(cfgBytes, &u.InitialConfig); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUniverse(ctx context.Context, universeID, userID uuid.UUID, p UpdateUniverseParams) (Universe, error) {
	role, cur, err := s.CheckUniverseAccess(ctx, universeID, userID)
	if err != nil {
		return Universe{}, err
	}
	if role != "owner" {
		return Universe{}, ErrForbidden
	}

	if p.Name != nil {
		trimmed := strings.TrimSpace(*p.Name)
		if trimmed == "" {
			return Universe{}, fmt.Errorf("%w: universe name cannot be empty", ErrValidation)
		}
		cur.Name = trimmed
	}
	if p.Description != nil {
		cur.Description = strings.TrimSpace(*p.Description)
	}
	if p.Seed != nil {
		cur.Seed = *p.Seed
	}
	if p.Archived != nil {
		cur.Archived = *p.Archived
	}
	if p.InitialConfig != nil {
		if err := sim.ValidateConfig(*p.InitialConfig); err != nil {
			return Universe{}, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		cur.InitialConfig = *p.InitialConfig
	}

	cfgBytes, err := json.Marshal(cur.InitialConfig)
	if err != nil {
		return Universe{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx, `
		UPDATE universes
		SET name = $2, description = $3, seed = $4, archived = $5, initial_config = $6, updated_at = now()
		WHERE id = $1
		RETURNING updated_at
	`, universeID, cur.Name, cur.Description, cur.Seed, cur.Archived, cfgBytes).Scan(&cur.UpdatedAt)
	if err != nil {
		return Universe{}, err
	}

	// If root timeline is still at tick 0, sync its config/seed snapshot cleanly
	if cur.RootTimelineID != nil {
		var rootTick int64
		if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1`, *cur.RootTimelineID).Scan(&rootTick); err == nil && rootTick == 0 {
			if _, err := tx.Exec(ctx, `UPDATE timelines SET simulation_config = $2, updated_at = now() WHERE id = $1`, *cur.RootTimelineID, cfgBytes); err != nil {
				return Universe{}, err
			}
			if err := rebuildTickZeroSnapshotTx(ctx, tx, *cur.RootTimelineID, cur.Seed, cur.InitialConfig); err != nil {
				return Universe{}, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Universe{}, err
	}
	return cur, nil
}

func (s *Store) DeleteUniverse(ctx context.Context, universeID, userID uuid.UUID) error {
	role, _, err := s.CheckUniverseAccess(ctx, universeID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM universes WHERE id = $1`, universeID)
	return err
}

func (s *Store) DuplicateUniverse(ctx context.Context, universeID, userID uuid.UUID, newName string) (Universe, error) {
	doc, err := s.ExportUniverse(ctx, universeID, userID)
	if err != nil {
		return Universe{}, err
	}
	if strings.TrimSpace(newName) != "" {
		doc.Universe.Name = strings.TrimSpace(newName)
	} else {
		doc.Universe.Name = doc.Universe.Name + " (Copy)"
	}
	return s.ImportUniverse(ctx, userID, doc)
}

func (s *Store) ShareUniverse(ctx context.Context, universeID, ownerID uuid.UUID, targetLogin string) (UniverseShare, error) {
	role, _, err := s.CheckUniverseAccess(ctx, universeID, ownerID)
	if err != nil {
		return UniverseShare{}, err
	}
	if role != "owner" {
		return UniverseShare{}, ErrForbidden
	}

	target, err := s.GetUserByLogin(ctx, targetLogin)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return UniverseShare{}, fmt.Errorf("%w: target user not found", ErrNotFound)
		}
		return UniverseShare{}, err
	}
	if target.ID == ownerID {
		return UniverseShare{}, fmt.Errorf("%w: cannot share universe with yourself", ErrValidation)
	}

	var sh UniverseShare
	err = s.pool.QueryRow(ctx, `
		INSERT INTO universe_shares (universe_id, shared_with_user_id, permission)
		VALUES ($1, $2, 'read')
		ON CONFLICT (universe_id, shared_with_user_id) DO UPDATE SET permission = 'read'
		RETURNING id, universe_id, shared_with_user_id, permission, created_at
	`, universeID, target.ID).Scan(&sh.ID, &sh.UniverseID, &sh.SharedWithUserID, &sh.Permission, &sh.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return UniverseShare{}, ErrConflict
		}
		return UniverseShare{}, err
	}
	sh.Username = target.Username
	sh.Email = target.Email
	return sh, nil
}

func (s *Store) ListUniverseShares(ctx context.Context, universeID, userID uuid.UUID) ([]UniverseShare, error) {
	role, _, err := s.CheckUniverseAccess(ctx, universeID, userID)
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, ErrForbidden
	}

	rows, err := s.pool.Query(ctx, `
		SELECT sh.id, sh.universe_id, sh.shared_with_user_id, u.username, u.email, sh.permission, sh.created_at
		FROM universe_shares sh
		JOIN users u ON u.id = sh.shared_with_user_id
		WHERE sh.universe_id = $1
		ORDER BY sh.created_at DESC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]UniverseShare, 0)
	for rows.Next() {
		var sh UniverseShare
		if err := rows.Scan(&sh.ID, &sh.UniverseID, &sh.SharedWithUserID, &sh.Username, &sh.Email, &sh.Permission, &sh.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) RevokeUniverseShare(ctx context.Context, universeID, ownerID, targetUserID uuid.UUID) error {
	role, _, err := s.CheckUniverseAccess(ctx, universeID, ownerID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM universe_shares WHERE universe_id = $1 AND shared_with_user_id = $2`, universeID, targetUserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
