package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"chronos/internal/engine"
)

// InitialConfig is the persisted JSON structure of universes.initial_config.
type InitialConfig struct {
	Rules engine.Rules `json:"rules"`
}

// FactionInput is used when creating factions through the API or import.
type FactionInput struct {
	StableID             string           `json:"stable_id"`
	Name                 string           `json:"name"`
	Description          string           `json:"description"`
	Population           int64            `json:"population"`
	Food                 int64            `json:"food"`
	Energy               int64            `json:"energy"`
	Materials            int64            `json:"materials"`
	Technology           int64            `json:"technology"`
	Stability            int64            `json:"stability"`
	ProductionModifiers  engine.Modifiers `json:"production_modifiers"`
	ConsumptionModifiers engine.Modifiers `json:"consumption_modifiers"`
}

// RelationshipInput is used when creating relationships.
type RelationshipInput struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Score  int64  `json:"score"`
}

// CreateUniverseInput contains a complete validated universe definition.
type CreateUniverseInput struct {
	Name          string
	Description   string
	Seed          int64
	SchemaVersion int
	Rules         engine.Rules
	Factions      []FactionInput
	Relationships []RelationshipInput
	Events        []engine.Event
}

// StateFromInputs builds the canonical initial tick-zero state.
func StateFromInputs(factions []FactionInput, relationships []RelationshipInput, seed int64) engine.State {
	fs := make([]engine.FactionState, len(factions))
	for i, f := range factions {
		fs[i] = engine.FactionState{
			ID: f.StableID, Name: f.Name, Description: f.Description,
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		}
	}
	rs := make([]engine.RelationshipState, len(relationships))
	for i, r := range relationships {
		rs[i] = engine.RelationshipState{Source: r.Source, Target: r.Target, Score: r.Score, Status: engine.StatusForScore(r.Score)}
	}
	return engine.InitialState(fs, rs, seed)
}

func scanUniverse(row pgx.Row) (Universe, error) {
	var u Universe
	err := row.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.Config, &u.ArchivedAt, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

const universeCols = `id, owner_id, name, description, seed, schema_version, initial_config, archived_at, created_at, updated_at`

// CreateUniverse creates a universe, its root timeline, tick-zero snapshot and initial events in one transaction.
func (s *Store) CreateUniverse(ctx context.Context, ownerID uuid.UUID, in CreateUniverseInput) (Universe, error) {
	if in.SchemaVersion == 0 {
		in.SchemaVersion = engine.SchemaVersion
	}
	var out Universe
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		id := uuid.New()
		cfgJSON, err := json.Marshal(InitialConfig{Rules: in.Rules})
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO universes (id, owner_id, name, description, seed, schema_version, initial_config)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING `+universeCols,
			id, ownerID, in.Name, in.Description, in.Seed, in.SchemaVersion, cfgJSON)
		out, err = scanUniverse(row)
		if err != nil {
			return err
		}

		factionIDs := make(map[string]uuid.UUID, len(in.Factions))
		for i, f := range in.Factions {
			fid := uuid.New()
			factionIDs[f.StableID] = fid
			prod, err := json.Marshal(modifiersOrZero(f.ProductionModifiers))
			if err != nil {
				return err
			}
			cons, err := json.Marshal(modifiersOrZero(f.ConsumptionModifiers))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO factions (id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
				fid, id, f.StableID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, prod, cons, i,
			); err != nil {
				return err
			}
		}
		for _, r := range in.Relationships {
			src, ok := factionIDs[r.Source]
			if !ok {
				return fmt.Errorf("%w: unknown source faction %q", ErrInvalid, r.Source)
			}
			tgt, ok := factionIDs[r.Target]
			if !ok {
				return fmt.Errorf("%w: unknown target faction %q", ErrInvalid, r.Target)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO relationships (id, universe_id, source_faction_id, target_faction_id, score, status)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.New(), id, src, tgt, r.Score, engine.StatusForScore(r.Score),
			); err != nil {
				return err
			}
		}

		rootID := uuid.New()
		rulesJSON, err := json.Marshal(in.Rules)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config)
			VALUES ($1,$2,NULL,0,0,'Root Timeline','Initial timeline',0,$3)`,
			rootID, id, rulesJSON,
		); err != nil {
			return err
		}
		state := StateFromInputs(in.Factions, in.Relationships, in.Seed)
		hash, err := engine.HashState(state)
		if err != nil {
			return err
		}
		stateJSON, err := json.Marshal(state)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO snapshots (id, timeline_id, tick, state, state_hash) VALUES ($1,$2,0,$3,$4)`,
			uuid.New(), rootID, stateJSON, hash,
		); err != nil {
			return err
		}
		for _, ev := range in.Events {
			ev.CreatedAtTick = 0
			if err := insertEventTx(ctx, tx, rootID, ev); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func modifiersOrZero(m engine.Modifiers) engine.Modifiers { return m }

func insertEventTx(ctx context.Context, tx pgx.Tx, timelineID uuid.UUID, ev engine.Event) error {
	condJSON := []byte(nil)
	if ev.Condition != nil {
		b, err := json.Marshal(ev.Condition)
		if err != nil {
			return err
		}
		condJSON = b
	}
	effectsJSON, err := json.Marshal(ev.Effects)
	if err != nil {
		return err
	}
	chance := ev.ChanceBasisPoints
	if chance == 0 {
		chance = 10000
	}
	oneTime := ev.IsOneTime()
	_, err = tx.Exec(ctx, `
		INSERT INTO events (id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		uuid.New(), timelineID, ev.ID, ev.Name, ev.Description, ev.TargetFactionID, ev.TriggerType,
		ev.ScheduledTick, ev.RepeatEvery, oneTime, condJSON, chance, effectsJSON, ev.Enabled, ev.CreatedAtTick,
	)
	return err
}

// GetUniverse loads a universe by ID.
func (s *Store) GetUniverse(ctx context.Context, id uuid.UUID) (Universe, error) {
	u, err := scanUniverse(s.Pool.QueryRow(ctx, `SELECT `+universeCols+` FROM universes WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Universe{}, ErrNotFound
	}
	return u, err
}

// ListUniverses lists universes owned by a user.
func (s *Store) ListUniverses(ctx context.Context, ownerID uuid.UUID, includeArchived bool) ([]Universe, error) {
	q := `SELECT ` + universeCols + ` FROM universes WHERE owner_id = $1`
	if !includeArchived {
		q += ` AND archived_at IS NULL`
	}
	q += ` ORDER BY updated_at DESC, id ASC`
	rows, err := s.Pool.Query(ctx, q, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Universe{}
	for rows.Next() {
		u, err := scanUniverse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// PatchUniverse applies optional metadata changes.
func (s *Store) PatchUniverse(ctx context.Context, id uuid.UUID, name, description *string, seed *int64, archived *bool, rules *engine.Rules) (Universe, error) {
	var out Universe
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		u, err := lockUniverseTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if name != nil {
			if err := validateUniverseName(*name); err != nil {
				return err
			}
			u.Name = *name
		}
		if description != nil {
			u.Description = *description
		}
		seedChanged := false
		if seed != nil && *seed != u.Seed {
			editable, err := initialEditableTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if !editable {
				return fmt.Errorf("%w: seed is locked after simulation starts", ErrConflict)
			}
			u.Seed = *seed
			seedChanged = true
		}
		if archived != nil {
			if *archived && u.ArchivedAt == nil {
				now := time.Now().UTC()
				u.ArchivedAt = &now
			} else if !*archived {
				u.ArchivedAt = nil
			}
		}
		if rules != nil {
			// Updating initial rules is only valid before any simulation occurred.
			editable, err := initialEditableTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if !editable {
				return fmt.Errorf("%w: initial state is locked after simulation starts; edit timeline rules instead", ErrConflict)
			}
			cfgJSON, err := json.Marshal(InitialConfig{Rules: *rules})
			if err != nil {
				return err
			}
			u.Config = cfgJSON
			rulesJSON, err := json.Marshal(*rules)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE timelines SET config = $2, updated_at = now() WHERE universe_id = $1 AND parent_timeline_id IS NULL`, id, rulesJSON); err != nil {
				return err
			}
		}
		row := tx.QueryRow(ctx, `
			UPDATE universes SET name=$2, description=$3, seed=$4, initial_config=$5, archived_at=$6, updated_at=now()
			WHERE id=$1 RETURNING `+universeCols,
			id, u.Name, u.Description, u.Seed, u.Config, u.ArchivedAt)
		out, err = scanUniverse(row)
		if err != nil {
			return err
		}
		if seedChanged || rules != nil {
			factions, err := listFactionsTx(ctx, tx, id)
			if err != nil {
				return err
			}
			rels, err := listRelationshipRowsTx(ctx, tx, id)
			if err != nil {
				return err
			}
			state := buildStateFromFactions(factions, u.Seed)
			for _, r := range rels {
				state.Relationships = append(state.Relationships, engine.RelationshipState{
					Source: r.SourceStableID, Target: r.TargetStableID, Score: r.Score, Status: engine.StatusForScore(r.Score),
				})
			}
			engine.NormalizeState(&state)
			hash, err := engine.HashState(state)
			if err != nil {
				return err
			}
			stateJSON, err := json.Marshal(state)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE snapshots SET state=$2, state_hash=$3
				WHERE timeline_id = (SELECT id FROM timelines WHERE universe_id=$1 AND parent_timeline_id IS NULL) AND tick = 0`,
				id, stateJSON, hash); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func validateUniverseName(name string) error {
	if len(name) < 1 || len(name) > 120 {
		return fmt.Errorf("%w: name must be between 1 and 120 characters", ErrInvalid)
	}
	return nil
}

func lockUniverseTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Universe, error) {
	u, err := scanUniverse(tx.QueryRow(ctx, `SELECT `+universeCols+` FROM universes WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Universe{}, ErrNotFound
	}
	return u, err
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func initialEditableTx(ctx context.Context, q rowQuerier, universeID uuid.UUID) (bool, error) {
	var count int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE universe_id = $1`, universeID).Scan(&count); err != nil {
		return false, err
	}
	if count != 1 {
		return false, nil
	}
	var tick int64
	if err := q.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE universe_id = $1 AND parent_timeline_id IS NULL`, universeID).Scan(&tick); err != nil {
		return false, err
	}
	return tick == 0, nil
}

// InitialEditable reports whether the initial universe definition can still be edited.
func (s *Store) InitialEditable(ctx context.Context, universeID uuid.UUID) (bool, error) {
	return initialEditableTx(ctx, s.Pool, universeID)
}

// GetUniverseDetail loads a universe with factions, relationships and timelines.
func (s *Store) GetUniverseDetail(ctx context.Context, id uuid.UUID) (UniverseDetail, error) {
	u, err := s.GetUniverse(ctx, id)
	if err != nil {
		return UniverseDetail{}, err
	}
	factions, err := s.ListFactions(ctx, id)
	if err != nil {
		return UniverseDetail{}, err
	}
	rels, err := s.ListRelationships(ctx, id)
	if err != nil {
		return UniverseDetail{}, err
	}
	timelines, err := s.ListTimelines(ctx, id)
	if err != nil {
		return UniverseDetail{}, err
	}
	return UniverseDetail{Universe: u, Factions: factions, Relationships: rels, Timelines: timelines}, nil
}

// DeleteUniverse deletes a universe and all dependent data.
func (s *Store) DeleteUniverse(ctx context.Context, id uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM universes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListFactions returns factions sorted by position and stable id.
func (s *Store) ListFactions(ctx context.Context, universeID uuid.UUID) ([]Faction, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability,
		       production_modifiers, consumption_modifiers, position, created_at, updated_at
		FROM factions WHERE universe_id = $1 ORDER BY position ASC, stable_id ASC`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Faction{}
	for rows.Next() {
		f, err := scanFaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanFaction(row pgx.Row) (Faction, error) {
	var f Faction
	var prod, cons []byte
	err := row.Scan(&f.ID, &f.UniverseID, &f.StableID, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability, &prod, &cons, &f.Position, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return Faction{}, err
	}
	if len(prod) > 0 {
		_ = json.Unmarshal(prod, &f.ProductionModifiers)
	}
	if len(cons) > 0 {
		_ = json.Unmarshal(cons, &f.ConsumptionModifiers)
	}
	return f, nil
}

// GetFaction loads one faction.
func (s *Store) GetFaction(ctx context.Context, id uuid.UUID) (Faction, error) {
	f, err := scanFaction(s.Pool.QueryRow(ctx, `
		SELECT id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability,
		       production_modifiers, consumption_modifiers, position, created_at, updated_at
		FROM factions WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Faction{}, ErrNotFound
	}
	return f, err
}

// CreateFaction adds a faction to a universe while its initial definition is editable.
func (s *Store) CreateFaction(ctx context.Context, universeID uuid.UUID, in FactionInput) (Faction, error) {
	var out Faction
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		u, err := lockUniverseTx(ctx, tx, universeID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, universeID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		// Validate the resulting state to catch duplicates and range errors.
		existing, err := listFactionsTx(ctx, tx, universeID)
		if err != nil {
			return err
		}
		if len(existing) >= 100 {
			return fmt.Errorf("%w: maximum of 100 factions per universe", ErrInvalid)
		}
		state := buildStateFromFactions(existing, u.Seed)
		state.Factions = append(state.Factions, engine.FactionState{
			ID: in.StableID, Name: in.Name, Description: in.Description,
			Population: in.Population, Food: in.Food, Energy: in.Energy, Materials: in.Materials,
			Technology: in.Technology, Stability: in.Stability,
			ProductionModifiers: in.ProductionModifiers, ConsumptionModifiers: in.ConsumptionModifiers,
		})
		if err := engine.ValidateState(&state); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		prod, _ := json.Marshal(in.ProductionModifiers)
		cons, _ := json.Marshal(in.ConsumptionModifiers)
		row := tx.QueryRow(ctx, `
			INSERT INTO factions (id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
			RETURNING id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position, created_at, updated_at`,
			uuid.New(), universeID, in.StableID, in.Name, in.Description, in.Population, in.Food, in.Energy, in.Materials, in.Technology, in.Stability, prod, cons, len(existing))
		out, err = scanFaction(row)
		if err != nil {
			if IsUniqueViolation(err) {
				return fmt.Errorf("%w: faction stable_id %q already exists", ErrInvalid, in.StableID)
			}
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, universeID)
		return err
	})
	return out, err
}

// UpdateFaction updates a faction's initial values.
func (s *Store) UpdateFaction(ctx context.Context, factionID uuid.UUID, in FactionInput) (Faction, error) {
	var out Faction
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		existing, err := getFactionTx(ctx, tx, factionID)
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		factions, err := listFactionsTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		rels, err := listRelationshipsTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		state := buildStateFromFactions(factions, u.Seed)
		state.Relationships = rels
		// Stable id cannot be changed after creation.
		in.StableID = existing.StableID
		for i := range state.Factions {
			if state.Factions[i].ID == existing.StableID {
				state.Factions[i] = engine.FactionState{
					ID: in.StableID, Name: in.Name, Description: in.Description,
					Population: in.Population, Food: in.Food, Energy: in.Energy, Materials: in.Materials,
					Technology: in.Technology, Stability: in.Stability,
					ProductionModifiers: in.ProductionModifiers, ConsumptionModifiers: in.ConsumptionModifiers,
				}
			}
		}
		if err := engine.ValidateState(&state); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		prod, _ := json.Marshal(in.ProductionModifiers)
		cons, _ := json.Marshal(in.ConsumptionModifiers)
		row := tx.QueryRow(ctx, `
			UPDATE factions SET name=$2, description=$3, population=$4, food=$5, energy=$6, materials=$7, technology=$8, stability=$9,
			       production_modifiers=$10, consumption_modifiers=$11, updated_at=now()
			WHERE id=$1
			RETURNING id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position, created_at, updated_at`,
			factionID, in.Name, in.Description, in.Population, in.Food, in.Energy, in.Materials, in.Technology, in.Stability, prod, cons)
		out, err = scanFaction(row)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, existing.UniverseID)
		return err
	})
	return out, err
}

// DeleteFaction removes a faction while initial state is editable.
func (s *Store) DeleteFaction(ctx context.Context, factionID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		existing, err := getFactionTx(ctx, tx, factionID)
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, existing.UniverseID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE id = $1`, factionID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, existing.UniverseID)
		return err
	})
}

func getFactionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Faction, error) {
	f, err := scanFaction(tx.QueryRow(ctx, `
		SELECT id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability,
		       production_modifiers, consumption_modifiers, position, created_at, updated_at
		FROM factions WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Faction{}, ErrNotFound
	}
	return f, err
}

func listFactionsTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID) ([]Faction, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability,
		       production_modifiers, consumption_modifiers, position, created_at, updated_at
		FROM factions WHERE universe_id = $1 ORDER BY position ASC, stable_id ASC`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Faction
	for rows.Next() {
		f, err := scanFaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func buildStateFromFactions(factions []Faction, seed int64) engine.State {
	fs := make([]engine.FactionState, len(factions))
	for i, f := range factions {
		fs[i] = engine.FactionState{
			ID: f.StableID, Name: f.Name, Description: f.Description,
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		}
	}
	return engine.InitialState(fs, nil, seed)
}

// ListRelationships returns relationships with stable faction identifiers.
func (s *Store) ListRelationships(ctx context.Context, universeID uuid.UUID) ([]Relationship, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.universe_id, r.source_faction_id, r.target_faction_id, sf.stable_id, tf.stable_id, r.score, r.status, r.created_at, r.updated_at
		FROM relationships r
		JOIN factions sf ON sf.id = r.source_faction_id
		JOIN factions tf ON tf.id = r.target_faction_id
		WHERE r.universe_id = $1
		ORDER BY sf.stable_id ASC, tf.stable_id ASC`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Relationship{}
	for rows.Next() {
		r, err := scanRelationship(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanRelationship(row pgx.Row) (Relationship, error) {
	var r Relationship
	err := row.Scan(&r.ID, &r.UniverseID, &r.SourceFactionID, &r.TargetFactionID, &r.SourceStableID, &r.TargetStableID, &r.Score, &r.Status, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

const relationshipSelect = `
	SELECT r.id, r.universe_id, r.source_faction_id, r.target_faction_id, sf.stable_id, tf.stable_id, r.score, r.status, r.created_at, r.updated_at
	FROM relationships r
	JOIN factions sf ON sf.id = r.source_faction_id
	JOIN factions tf ON tf.id = r.target_faction_id`

func listRelationshipsTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID) ([]engine.RelationshipState, error) {
	rels, err := listRelationshipRowsTx(ctx, tx, universeID)
	if err != nil {
		return nil, err
	}
	out := make([]engine.RelationshipState, len(rels))
	for i, r := range rels {
		out[i] = engine.RelationshipState{Source: r.SourceStableID, Target: r.TargetStableID, Score: r.Score, Status: r.Status}
	}
	return out, nil
}

func listRelationshipRowsTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID) ([]Relationship, error) {
	rows, err := tx.Query(ctx, relationshipSelect+` WHERE r.universe_id = $1 ORDER BY sf.stable_id, tf.stable_id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Relationship
	for rows.Next() {
		r, err := scanRelationship(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRelationship loads one relationship.
func (s *Store) GetRelationship(ctx context.Context, id uuid.UUID) (Relationship, error) {
	r, err := scanRelationship(s.Pool.QueryRow(ctx, relationshipSelect+` WHERE r.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Relationship{}, ErrNotFound
	}
	return r, err
}

// CreateRelationship adds a directed relationship while initial state is editable.
func (s *Store) CreateRelationship(ctx context.Context, universeID uuid.UUID, in RelationshipInput) (Relationship, error) {
	var out Relationship
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		u, err := lockUniverseTx(ctx, tx, universeID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, universeID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		var srcID, tgtID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM factions WHERE universe_id=$1 AND stable_id=$2`, universeID, in.Source).Scan(&srcID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: unknown source faction %q", ErrInvalid, in.Source)
			}
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM factions WHERE universe_id=$1 AND stable_id=$2`, universeID, in.Target).Scan(&tgtID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: unknown target faction %q", ErrInvalid, in.Target)
			}
			return err
		}
		if srcID == tgtID {
			return fmt.Errorf("%w: source and target must differ", ErrInvalid)
		}
		if in.Score < -100 || in.Score > 100 {
			return fmt.Errorf("%w: score must be between -100 and 100", ErrInvalid)
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO relationships (id, universe_id, source_faction_id, target_faction_id, score, status)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			uuid.New(), universeID, srcID, tgtID, in.Score, engine.StatusForScore(in.Score))
		if err != nil {
			if IsUniqueViolation(err) {
				return fmt.Errorf("%w: relationship already exists", ErrConflict)
			}
			return err
		}
		_ = tag
		if _, err := tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, universeID); err != nil {
			return err
		}
		r, err := scanRelationship(tx.QueryRow(ctx, relationshipSelect+` WHERE r.universe_id=$1 AND r.source_faction_id=$2 AND r.target_faction_id=$3`, universeID, srcID, tgtID))
		if err != nil {
			return err
		}
		out = r
		return nil
	})
	return out, err
}

// UpdateRelationship updates the score of a relationship.
func (s *Store) UpdateRelationship(ctx context.Context, id uuid.UUID, score int64) (Relationship, error) {
	var out Relationship
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := scanRelationship(tx.QueryRow(ctx, relationshipSelect+` WHERE r.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, r.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, r.UniverseID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		if score < -100 || score > 100 {
			return fmt.Errorf("%w: score must be between -100 and 100", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `UPDATE relationships SET score=$2, status=$3, updated_at=now() WHERE id=$1`, id, score, engine.StatusForScore(score)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, r.UniverseID); err != nil {
			return err
		}
		out, err = scanRelationship(tx.QueryRow(ctx, relationshipSelect+` WHERE r.id = $1`, id))
		return err
	})
	return out, err
}

// DeleteRelationship removes a relationship while initial state is editable.
func (s *Store) DeleteRelationship(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := scanRelationship(tx.QueryRow(ctx, relationshipSelect+` WHERE r.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, r.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		editable, err := initialEditableTx(ctx, tx, r.UniverseID)
		if err != nil {
			return err
		}
		if !editable {
			return fmt.Errorf("%w: initial state is locked after simulation starts", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM relationships WHERE id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, r.UniverseID)
		return err
	})
}

// DuplicateUniverse creates a deep copy of a universe including timelines, snapshots, events and executions.
func (s *Store) DuplicateUniverse(ctx context.Context, sourceID, ownerID uuid.UUID, newName string) (Universe, error) {
	if err := validateUniverseName(newName); err != nil {
		return Universe{}, err
	}
	var out Universe
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		src, err := lockUniverseTx(ctx, tx, sourceID)
		if err != nil {
			return err
		}
		newID := uuid.New()
		row := tx.QueryRow(ctx, `
			INSERT INTO universes (id, owner_id, name, description, seed, schema_version, initial_config)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			RETURNING `+universeCols,
			newID, ownerID, newName, src.Description, src.Seed, src.SchemaVersion, src.Config)
		out, err = scanUniverse(row)
		if err != nil {
			return err
		}

		// Copy factions and map old -> new IDs.
		oldFactions, err := listFactionsTx(ctx, tx, sourceID)
		if err != nil {
			return err
		}
		factionMap := make(map[uuid.UUID]uuid.UUID, len(oldFactions))
		for _, f := range oldFactions {
			nid := uuid.New()
			factionMap[f.ID] = nid
			prod, _ := json.Marshal(f.ProductionModifiers)
			cons, _ := json.Marshal(f.ConsumptionModifiers)
			if _, err := tx.Exec(ctx, `
				INSERT INTO factions (id, universe_id, stable_id, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, position)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
				nid, newID, f.StableID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, prod, cons, f.Position,
			); err != nil {
				return err
			}
		}
		oldRels, err := listRelationshipRowsTx(ctx, tx, sourceID)
		if err != nil {
			return err
		}
		for _, r := range oldRels {
			if _, err := tx.Exec(ctx, `
				INSERT INTO relationships (id, universe_id, source_faction_id, target_faction_id, score, status)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.New(), newID, factionMap[r.SourceFactionID], factionMap[r.TargetFactionID], r.Score, r.Status,
			); err != nil {
				return err
			}
		}

		// Copy timelines ordered so parents come before children.
		rows, err := tx.Query(ctx, `SELECT id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config, status, archived_at FROM timelines WHERE universe_id=$1 ORDER BY created_at ASC, id ASC`, sourceID)
		if err != nil {
			return err
		}
		type oldTimeline struct {
			id               uuid.UUID
			parent           *uuid.UUID
			forkTick         int64
			baseTick         int64
			name             string
			description      string
			currentTick      int64
			config           []byte
			status           string
			archivedAt       *time.Time
		}
		var timelines []oldTimeline
		for rows.Next() {
			var t oldTimeline
			if err := rows.Scan(&t.id, &t.parent, &t.forkTick, &t.baseTick, &t.name, &t.description, &t.currentTick, &t.config, &t.status, &t.archivedAt); err != nil {
				rows.Close()
				return err
			}
			timelines = append(timelines, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// Parent-before-child ordering.
		ordered := make([]oldTimeline, 0, len(timelines))
		added := map[uuid.UUID]bool{}
		for len(ordered) < len(timelines) {
			progressed := false
			for _, t := range timelines {
				if added[t.id] {
					continue
				}
				if t.parent == nil || added[*t.parent] {
					ordered = append(ordered, t)
					added[t.id] = true
					progressed = true
				}
			}
			if !progressed {
				return fmt.Errorf("%w: cyclic timeline graph", ErrInvalid)
			}
		}
		timelineMap := make(map[uuid.UUID]uuid.UUID, len(ordered))
		for _, t := range ordered {
			nid := uuid.New()
			timelineMap[t.id] = nid
			var parent *uuid.UUID
			if t.parent != nil {
				pid := timelineMap[*t.parent]
				parent = &pid
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config, status, archived_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
				nid, newID, parent, t.forkTick, t.baseTick, t.name, t.description, t.currentTick, t.config, t.status, t.archivedAt,
			); err != nil {
				return err
			}
			// Snapshots.
			if err := copySnapshotsTx(ctx, tx, t.id, nid); err != nil {
				return err
			}
			// Events and executions.
			eventMap, err := copyEventsTx(ctx, tx, t.id, nid)
			if err != nil {
				return err
			}
			execRows, err := tx.Query(ctx, `SELECT event_id, event_stable_id, tick, executed_at FROM event_executions WHERE timeline_id=$1`, t.id)
			if err != nil {
				return err
			}
			type execRow struct {
				eventID uuid.UUID
				stable  string
				tick    int64
				at      time.Time
			}
			var execs []execRow
			for execRows.Next() {
				var e execRow
				if err := execRows.Scan(&e.eventID, &e.stable, &e.tick, &e.at); err != nil {
					execRows.Close()
					return err
				}
				execs = append(execs, e)
			}
			execRows.Close()
			if err := execRows.Err(); err != nil {
				return err
			}
			for _, e := range execs {
				newEventID, ok := eventMap[e.eventID]
				if !ok {
					continue
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO event_executions (id, timeline_id, event_id, event_stable_id, tick, executed_at)
					VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
					uuid.New(), nid, newEventID, e.stable, e.tick, e.at); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return out, err
}

func copySnapshotsTx(ctx context.Context, tx pgx.Tx, oldTimelineID, newTimelineID uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT tick, state, state_hash, created_at FROM snapshots WHERE timeline_id=$1 ORDER BY tick ASC`, oldTimelineID)
	if err != nil {
		return err
	}
	type snap struct {
		tick  int64
		state []byte
		hash  string
		at    time.Time
	}
	var snaps []snap
	for rows.Next() {
		var s snap
		if err := rows.Scan(&s.tick, &s.state, &s.hash, &s.at); err != nil {
			rows.Close()
			return err
		}
		snaps = append(snaps, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, s := range snaps {
		if _, err := tx.Exec(ctx, `
			INSERT INTO snapshots (id, timeline_id, tick, state, state_hash, created_at) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (timeline_id, tick) DO NOTHING`,
			uuid.New(), newTimelineID, s.tick, s.state, s.hash, s.at); err != nil {
			return err
		}
	}
	return nil
}

func copyEventsTx(ctx context.Context, tx pgx.Tx, oldTimelineID, newTimelineID uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
		FROM events WHERE timeline_id=$1 ORDER BY stable_id ASC`, oldTimelineID)
	if err != nil {
		return nil, err
	}
	type evRow struct {
		id         uuid.UUID
		stableID   string
		name       string
		desc       string
		target     string
		trigger    string
		schedTick  int64
		repeat     int64
		oneTime    bool
		condition  []byte
		chance     int
		effects    []byte
		enabled    bool
		createdAt  int64
		created    time.Time
		updated    time.Time
	}
	var evs []evRow
	for rows.Next() {
		var e evRow
		if err := rows.Scan(&e.id, &e.stableID, &e.name, &e.desc, &e.target, &e.trigger, &e.schedTick, &e.repeat, &e.oneTime, &e.condition, &e.chance, &e.effects, &e.enabled, &e.createdAt, &e.created, &e.updated); err != nil {
			rows.Close()
			return nil, err
		}
		evs = append(evs, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	m := make(map[uuid.UUID]uuid.UUID, len(evs))
	for _, e := range evs {
		nid := uuid.New()
		m[e.id] = nid
		if _, err := tx.Exec(ctx, `
			INSERT INTO events (id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
			nid, newTimelineID, e.stableID, e.name, e.desc, e.target, e.trigger, e.schedTick, e.repeat, e.oneTime, e.condition, e.chance, e.effects, e.enabled, e.createdAt, e.created, e.updated); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// IsUniqueErr is a helper exposed for API error mapping.
func IsUniqueErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
