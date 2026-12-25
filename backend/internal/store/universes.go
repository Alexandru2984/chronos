package store

import (
	"context"
	"encoding/json"
	"fmt"

	"chronos/backend/internal/sim"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UniverseDefinition struct {
	Name          string               `json:"name"`
	Description   string               `json:"description"`
	Seed          int64                `json:"seed"`
	Factions      []sim.Faction        `json:"factions"`
	Relationships []sim.Relationship   `json:"relationships"`
	Rules         sim.Rules            `json:"rules"`
	Events        []sim.Event          `json:"events"`
}

// GetAccess resolves the caller's permission on a universe: "owner", "read", or ErrForbidden.
func (s *Store) GetAccess(ctx context.Context, userID, universeID string) (string, error) {
	var ownerID string
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM universes WHERE id = $1`, universeID).Scan(&ownerID)
	if err != nil {
		return "", mapErr(err)
	}
	if ownerID == userID {
		return "owner", nil
	}
	var perm string
	err = s.pool.QueryRow(ctx,
		`SELECT permission FROM universe_shares WHERE universe_id = $1 AND user_id = $2`, universeID, userID,
	).Scan(&perm)
	if err != nil {
		return "", ErrForbidden
	}
	return perm, nil
}

func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func validateDefinition(def UniverseDefinition) error {
	if def.Name == "" || len(def.Name) > 160 {
		return fmt.Errorf("%w: invalid universe name", ErrInvalid)
	}
	if len(def.Description) > 4000 {
		return fmt.Errorf("%w: description too long", ErrInvalid)
	}
	if len(def.Factions) > sim.MaxFactions || len(def.Relationships) > sim.MaxRelationships || len(def.Events) > sim.MaxEvents {
		return fmt.Errorf("%w: entity or event limit exceeded", ErrInvalid)
	}
	state := sim.InitialState(def.Seed, def.Factions, def.Relationships)
	if err := sim.ValidateState(state); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	events := make([]sim.Event, len(def.Events))
	for i, e := range def.Events {
		e.Status = sim.EventStatusPending
		e.ExecutionTick = nil
		events[i] = e
	}
	cfg := sim.Config{Seed: def.Seed, Rules: def.Rules, Events: events}
	if err := sim.ValidateConfig(cfg, state); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

func writeBlueprint(ctx context.Context, tx pgx.Tx, universeID string, def UniverseDefinition) error {
	if _, err := tx.Exec(ctx, `DELETE FROM relationships WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	for _, f := range def.Factions {
		pm, err := json.Marshal(f.ProductionModifiers)
		if err != nil {
			return err
		}
		cm, err := json.Marshal(f.ConsumptionModifiers)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO factions(universe_id, id, name, description, population, food, energy, materials,
			 technology, stability, production_modifiers, consumption_modifiers)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			universeID, f.ID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials,
			f.Technology, f.Stability, pm, cm); err != nil {
			return err
		}
	}
	for _, r := range def.Relationships {
		if _, err := tx.Exec(ctx,
			`INSERT INTO relationships(universe_id, source_faction_id, target_faction_id, score, status)
			 VALUES ($1,$2,$3,$4,$5)`,
			universeID, r.SourceFactionID, r.TargetFactionID, r.Score, r.Status); err != nil {
			return err
		}
	}
	rb, err := json.Marshal(def.Rules)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO rules(universe_id, rules) VALUES ($1, $2)
		 ON CONFLICT (universe_id) DO UPDATE SET rules = EXCLUDED.rules`, universeID, rb); err != nil {
		return err
	}
	return nil
}

func readBlueprint(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}, universeID string) ([]sim.Faction, []sim.Relationship, sim.Rules, []sim.Event, error) {
	factions := []sim.Faction{}
	rows, err := q.Query(ctx,
		`SELECT id, name, description, population, food, energy, materials, technology, stability,
		        production_modifiers, consumption_modifiers
		 FROM factions WHERE universe_id = $1 ORDER BY id`, universeID)
	if err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}
	for rows.Next() {
		var f sim.Faction
		var pm, cm []byte
		if err := rows.Scan(&f.ID, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy,
			&f.Materials, &f.Technology, &f.Stability, &pm, &cm); err != nil {
			rows.Close()
			return nil, nil, sim.Rules{}, nil, err
		}
		if err := json.Unmarshal(pm, &f.ProductionModifiers); err != nil {
			rows.Close()
			return nil, nil, sim.Rules{}, nil, err
		}
		if err := json.Unmarshal(cm, &f.ConsumptionModifiers); err != nil {
			rows.Close()
			return nil, nil, sim.Rules{}, nil, err
		}
		factions = append(factions, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}

	relationships := []sim.Relationship{}
	rows, err = q.Query(ctx,
		`SELECT source_faction_id, target_faction_id, score, status
		 FROM relationships WHERE universe_id = $1 ORDER BY source_faction_id, target_faction_id`, universeID)
	if err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}
	for rows.Next() {
		var r sim.Relationship
		if err := rows.Scan(&r.SourceFactionID, &r.TargetFactionID, &r.Score, &r.Status); err != nil {
			rows.Close()
			return nil, nil, sim.Rules{}, nil, err
		}
		relationships = append(relationships, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}

	var rulesJSON []byte
	if err := q.QueryRow(ctx, `SELECT rules FROM rules WHERE universe_id = $1`, universeID).Scan(&rulesJSON); err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}
	rules := sim.DefaultRules()
	if err := json.Unmarshal(rulesJSON, &rules); err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}

	events, err := readEvents(ctx, q, "", universeID)
	if err != nil {
		return nil, nil, sim.Rules{}, nil, err
	}
	return factions, relationships, rules, events, nil
}

// readEvents reads events for a timeline (timelineID != "") or the universe blueprint
// (when timelineID == ""), which stores blueprint events on the root timeline.
func readEvents(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, timelineID, universeID string) ([]sim.Event, error) {
	var rows pgx.Rows
	var err error
	if timelineID != "" {
		rows, err = q.Query(ctx,
			`SELECT e.id, e.name, e.description, e.trigger, e.effects, e.status, e.execution_tick
			 FROM timeline_events e WHERE e.timeline_id = $1 ORDER BY e.id`, timelineID)
	} else {
		rows, err = q.Query(ctx,
			`SELECT e.id, e.name, e.description, e.trigger, e.effects, e.status, e.execution_tick
			 FROM timeline_events e JOIN timelines t ON t.id = e.timeline_id
			 WHERE t.universe_id = $1 AND t.parent_timeline_id IS NULL ORDER BY e.id`, universeID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []sim.Event{}
	for rows.Next() {
		var e sim.Event
		var trigJSON, effJSON []byte
		if err := rows.Scan(&e.ID, &e.Name, &e.Description, &trigJSON, &effJSON, &e.Status, &e.ExecutionTick); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(trigJSON, &e.Trigger); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(effJSON, &e.Effects); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func writeEvents(ctx context.Context, tx pgx.Tx, timelineID string, events []sim.Event) error {
	if _, err := tx.Exec(ctx, `DELETE FROM timeline_events WHERE timeline_id = $1`, timelineID); err != nil {
		return err
	}
	return insertEvents(ctx, tx, timelineID, events)
}

func insertEvents(ctx context.Context, tx pgx.Tx, timelineID string, events []sim.Event) error {
	for _, e := range events {
		tb, err := json.Marshal(e.Trigger)
		if err != nil {
			return err
		}
		eb, err := json.Marshal(e.Effects)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO timeline_events(timeline_id, id, name, description, trigger, effects, status, execution_tick)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			timelineID, e.ID, e.Name, e.Description, tb, eb, e.Status, e.ExecutionTick); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateUniverse(ctx context.Context, ownerID string, def UniverseDefinition) (Universe, error) {
	if err := validateDefinition(def); err != nil {
		return Universe{}, err
	}
	universeID, err := NewUUID()
	if err != nil {
		return Universe{}, err
	}
	rootID, err := NewUUID()
	if err != nil {
		return Universe{}, err
	}
	state := sim.InitialState(def.Seed, def.Factions, def.Relationships)
	hash, err := sim.Hash(state)
	if err != nil {
		return Universe{}, err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return Universe{}, err
	}
	events := make([]sim.Event, len(def.Events))
	for i, e := range def.Events {
		e.Status = sim.EventStatusPending
		e.ExecutionTick = nil
		events[i] = e
	}
	configJSON, err := json.Marshal(def)
	if err != nil {
		return Universe{}, err
	}
	rulesJSON, err := json.Marshal(def.Rules)
	if err != nil {
		return Universe{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`INSERT INTO universes(id, owner_id, name, description, seed, schema_version, initial_config)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		universeID, ownerID, def.Name, def.Description, def.Seed, sim.SchemaVersion, configJSON); err != nil {
		return Universe{}, err
	}
	if err := writeBlueprint(ctx, tx, universeID, def); err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO timelines(id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, status, rules)
		 VALUES ($1,$2,NULL,0,'Root Timeline','Initial timeline',0,'active',$3)`,
		rootID, universeID, rulesJSON); err != nil {
		return Universe{}, err
	}
	if err := insertEvents(ctx, tx, rootID, events); err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO snapshots(timeline_id, tick, state, state_hash) VALUES ($1, 0, $2, $3)`,
		rootID, stateJSON, hash); err != nil {
		return Universe{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Universe{}, err
	}
	return s.loadUniverse(ctx, universeID, "owner")
}

func (s *Store) GetUniverse(ctx context.Context, universeID, userID string) (Universe, error) {
	access, err := s.GetAccess(ctx, userID, universeID)
	if err != nil {
		return Universe{}, err
	}
	return s.loadUniverse(ctx, universeID, access)
}

func (s *Store) loadUniverse(ctx context.Context, universeID, access string) (Universe, error) {
	var u Universe
	var initialJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, owner_id, name, description, seed, schema_version, archived, created_at, updated_at, initial_config
		 FROM universes WHERE id = $1`, universeID,
	).Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
		&u.Archived, &u.CreatedAt, &u.UpdatedAt, &initialJSON)
	if err != nil {
		return Universe{}, mapErr(err)
	}
	u.Access = access
	factions, relationships, rules, events, err := readBlueprint(ctx, s.pool, universeID)
	if err != nil {
		return Universe{}, err
	}
	u.Factions, u.Relationships, u.Rules, u.Events = factions, relationships, rules, events
	timelines, err := s.ListTimelines(ctx, universeID)
	if err != nil {
		return Universe{}, err
	}
	u.Timelines = timelines
	if access == "owner" {
		shares, err := s.ListShares(ctx, universeID)
		if err != nil {
			return Universe{}, err
		}
		u.Shares = shares
	}
	return u, nil
}

func (s *Store) ListUniverses(ctx context.Context, userID string, includeArchived bool) ([]Universe, error) {
	query := `SELECT u.id, u.owner_id, u.name, u.description, u.seed, u.schema_version, u.archived,
	                 u.created_at, u.updated_at,
	                 CASE WHEN u.owner_id = $1 THEN 'owner' ELSE s.permission END AS access,
	                 (SELECT count(*) FROM timelines t WHERE t.universe_id = u.id) AS timeline_count,
	                 (SELECT count(*) FROM factions f WHERE f.universe_id = u.id) AS faction_count
	          FROM universes u
	          LEFT JOIN universe_shares s ON s.universe_id = u.id AND s.user_id = $1
	          WHERE (u.owner_id = $1 OR s.user_id = $1)`
	if !includeArchived {
		query += ` AND NOT u.archived`
	}
	query += ` ORDER BY u.updated_at DESC`
	rows, err := s.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Universe{}
	for rows.Next() {
		var u Universe
		var count int
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
			&u.Archived, &u.CreatedAt, &u.UpdatedAt, &u.Access, &count, &u.FactionCount); err != nil {
			return nil, err
		}
		u.TimelineCount = count
		u.Factions = []sim.Faction{}
		u.Relationships = []sim.Relationship{}
		u.Rules = sim.DefaultRules()
		u.Events = []sim.Event{}
		u.Timelines = []Timeline{}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUniverseMetadata(ctx context.Context, universeID, name, description string, seed *int64) (Universe, error) {
	var seedVal any
	if seed != nil {
		seedVal = *seed
	}
	var id string
	err := s.pool.QueryRow(ctx,
		`UPDATE universes SET name = COALESCE($2, name), description = COALESCE($3, description),
		 seed = COALESCE($4, seed), updated_at = now() WHERE id = $1 RETURNING id`,
		universeID, nullableString(name), nullableString(description), seedVal).Scan(&id)
	if err != nil {
		return Universe{}, mapErr(err)
	}
	return Universe{ID: id}, nil
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) SetArchived(ctx context.Context, universeID string, archived bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE universes SET archived = $2, updated_at = now() WHERE id = $1`, universeID, archived)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUniverse(ctx context.Context, universeID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM universes WHERE id = $1`, universeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceBlueprint updates factions, relationships, rules and events and refreshes
// the root timeline if and only if it is still at tick 0 with no active jobs.
func (s *Store) ReplaceBlueprint(ctx context.Context, universeID string, def UniverseDefinition) (Universe, error) {
	if err := validateDefinition(def); err != nil {
		return Universe{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Universe{}, err
	}
	defer tx.Rollback(ctx)
	var rootID string
	var rootTick int64
	err = tx.QueryRow(ctx,
		`SELECT t.id, t.current_tick FROM timelines t
		 WHERE t.universe_id = $1 AND t.parent_timeline_id IS NULL ORDER BY t.created_at LIMIT 1
		 FOR UPDATE`, universeID).Scan(&rootID, &rootTick)
	if err != nil {
		return Universe{}, mapErr(err)
	}
	if rootTick != 0 {
		return Universe{}, fmt.Errorf("%w: cannot edit blueprint after root timeline advanced past tick 0", ErrConflict)
	}
	var active int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued','running')`, rootID,
	).Scan(&active); err != nil {
		return Universe{}, err
	}
	if active > 0 {
		return Universe{}, ErrJobActive
	}
	events := make([]sim.Event, len(def.Events))
	for i, e := range def.Events {
		e.Status = sim.EventStatusPending
		e.ExecutionTick = nil
		events[i] = e
	}
	def2 := def
	def2.Events = events
	configJSON, err := json.Marshal(def2)
	if err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE universes SET name = $2, description = $3, seed = $4, schema_version = $5,
		 initial_config = $6, updated_at = now() WHERE id = $1`,
		universeID, def.Name, def.Description, def.Seed, sim.SchemaVersion, configJSON); err != nil {
		return Universe{}, err
	}
	if err := writeBlueprint(ctx, tx, universeID, def2); err != nil {
		return Universe{}, err
	}
	rulesJSON, err := json.Marshal(def.Rules)
	if err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET rules = $2, updated_at = now() WHERE id = $1`, rootID, rulesJSON); err != nil {
		return Universe{}, err
	}
	if err := writeEvents(ctx, tx, rootID, events); err != nil {
		return Universe{}, err
	}
	state := sim.InitialState(def.Seed, def.Factions, def.Relationships)
	hash, err := sim.Hash(state)
	if err != nil {
		return Universe{}, err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return Universe{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE snapshots SET state = $3, state_hash = $4 WHERE timeline_id = $1 AND tick = 0`,
		rootID, stateJSON, hash); err != nil {
		return Universe{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Universe{}, err
	}
	return s.loadUniverse(ctx, universeID, "owner")
}

func (s *Store) ListShares(ctx context.Context, universeID string) ([]Share, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT s.user_id, u.email, u.display_name, s.permission, s.created_at
		 FROM universe_shares s JOIN users u ON u.id = s.user_id
		 WHERE s.universe_id = $1 ORDER BY u.email`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var sh Share
		if err := rows.Scan(&sh.UserID, &sh.Email, &sh.DisplayName, &sh.Permission, &sh.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) AddShare(ctx context.Context, universeID, userID string) (Share, error) {
	var sh Share
	err := s.pool.QueryRow(ctx,
		`INSERT INTO universe_shares(universe_id, user_id, permission) VALUES ($1, $2, 'read')
		 ON CONFLICT (universe_id, user_id) DO UPDATE SET permission = 'read'
		 RETURNING user_id, permission, created_at`, universeID, userID,
	).Scan(&sh.UserID, &sh.Permission, &sh.CreatedAt)
	if isForeignKeyViolation(err) {
		return Share{}, fmt.Errorf("%w: user not found", ErrInvalid)
	}
	if err != nil {
		return Share{}, err
	}
	var u User
	if err := s.pool.QueryRow(ctx, `SELECT email, display_name FROM users WHERE id = $1`, userID).Scan(&u.Email, &u.DisplayName); err != nil {
		return Share{}, err
	}
	sh.Email, sh.DisplayName = u.Email, u.DisplayName
	return sh, nil
}

func (s *Store) RemoveShare(ctx context.Context, universeID, userID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM universe_shares WHERE universe_id = $1 AND user_id = $2`, universeID, userID)
	return err
}

func (s *Store) GetUserByEmailOrID(ctx context.Context, value string) (User, error) {
	if validUUID(value) {
		u, err := s.GetUserByID(ctx, value)
		if err == nil {
			return u, nil
		}
	}
	return s.GetUserByEmail(ctx, value)
}

func (s *Store) DuplicateUniverse(ctx context.Context, universeID, ownerID, newName string) (Universe, error) {
	src, err := s.GetUniverse(ctx, universeID, ownerID)
	if err != nil {
		return Universe{}, err
	}
	def := UniverseDefinition{
		Name:          newName,
		Description:   src.Description,
		Seed:          src.Seed,
		Factions:      src.Factions,
		Relationships: src.Relationships,
		Rules:         src.Rules,
		Events:        src.Events,
	}
	return s.CreateUniverse(ctx, ownerID, def)
}

// DBPool exposes the underlying pool for transactional job operations.
func (s *Store) DBPool() *pgxpool.Pool { return s.pool }
