package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UniverseRepository struct {
	pool *pgxpool.Pool
}

func NewUniverseRepository(pool *pgxpool.Pool) *UniverseRepository {
	return &UniverseRepository{pool: pool}
}

type CreateUniverseParams struct {
	Universe      domain.Universe
	Factions      []domain.Faction
	Relationships []domain.Relationship
	Rules         []domain.SimulationRule
	RootName      string
}

func (r *UniverseRepository) CreateUniverseWithRoot(ctx context.Context, p CreateUniverseParams) (domain.Universe, domain.Timeline, error) {
	if p.Universe.ID == uuid.Nil {
		p.Universe.ID = uuid.New()
	}
	if p.Universe.SchemaVersion == 0 {
		p.Universe.SchemaVersion = domain.CurrentSchemaVersion
	}
	rootName := p.RootName
	if rootName == "" {
		rootName = "Prime Timeline"
	}

	initialState, err := engine.BuildInitialState(p.Universe.Seed, p.Factions, p.Relationships)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, fmt.Errorf("build initial state: %w", err)
	}
	stateHash, stateJSON, err := engine.ComputeStateHash(initialState)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, fmt.Errorf("hash initial state: %w", err)
	}
	summary := engine.ComputeSummary(initialState, 0, 0)
	summaryJSON, err := json.Marshal(summary)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	cfgJSON, err := json.Marshal(p.Universe.InitialConfig)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u domain.Universe
	var cfgRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO universes (id, owner_id, name, description, seed, schema_version, initial_config, is_archived)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, owner_id, name, description, seed, schema_version, initial_config, is_archived, created_at, updated_at
	`, p.Universe.ID, p.Universe.OwnerID, p.Universe.Name, p.Universe.Description, p.Universe.Seed, p.Universe.SchemaVersion, cfgJSON, p.Universe.IsArchived).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &cfgRaw, &u.IsArchived, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, fmt.Errorf("insert universe: %w", err)
	}
	_ = json.Unmarshal(cfgRaw, &u.InitialConfig)
	u.AccessRole = "owner"

	if err := insertFactionsTx(ctx, tx, u.ID, p.Factions); err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	if err := insertRelationshipsTx(ctx, tx, u.ID, p.Relationships); err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	rootID := uuid.New()
	var tl domain.Timeline
	var tlCfgRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root)
		VALUES ($1, $2, NULL, 0, $3, 'Root timeline originating at tick 0', 0, $4, 'active', TRUE)
		RETURNING id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
	`, rootID, u.ID, rootName, cfgJSON).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &tlCfgRaw, &tl.Status, &tl.IsRoot, &tl.CreatedAt, &tl.UpdatedAt,
	)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, fmt.Errorf("insert root timeline: %w", err)
	}
	_ = json.Unmarshal(tlCfgRaw, &tl.Config)

	// Persist initial simulation rules at both universe level and root timeline level.
	for _, rule := range p.Rules {
		if err := insertRuleTx(ctx, tx, u.ID, nil, rule); err != nil {
			return domain.Universe{}, domain.Timeline{}, err
		}
		if err := insertRuleTx(ctx, tx, u.ID, &rootID, rule); err != nil {
			return domain.Universe{}, domain.Timeline{}, err
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash, summary)
		VALUES ($1, $2, 0, $3, $4, $5)
	`, uuid.New(), rootID, stateJSON, stateHash, summaryJSON)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, fmt.Errorf("insert tick-0 snapshot: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	return u, tl, nil
}

func insertFactionsTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, factions []domain.Faction) error {
	for _, f := range factions {
		fid := f.ID
		if fid == uuid.Nil {
			fid = uuid.New()
		}
		prodJSON, err := json.Marshal(f.ProductionModifiers)
		if err != nil {
			return err
		}
		consJSON, err := json.Marshal(f.ConsumptionModifiers)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO factions (id, universe_id, key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		`, fid, universeID, f.Key, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, prodJSON, consJSON)
		if err != nil {
			if ok, _ := isUniqueViolation(err); ok {
				return fmt.Errorf("%w: duplicate faction key %q", ErrConflict, f.Key)
			}
			return fmt.Errorf("insert faction %q: %w", f.Key, err)
		}
	}
	return nil
}

func insertRelationshipsTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, rels []domain.Relationship) error {
	for _, rel := range rels {
		rid := rel.ID
		if rid == uuid.Nil {
			rid = uuid.New()
		}
		status := rel.Status
		if status == "" {
			status = domain.RelationshipStatusFromScore(rel.Score)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO relationships (id, universe_id, source_faction_key, target_faction_key, score, status)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, rid, universeID, rel.SourceFactionKey, rel.TargetFactionKey, rel.Score, status)
		if err != nil {
			if ok, _ := isUniqueViolation(err); ok {
				return fmt.Errorf("%w: duplicate relationship %s->%s", ErrConflict, rel.SourceFactionKey, rel.TargetFactionKey)
			}
			return fmt.Errorf("insert relationship: %w", err)
		}
	}
	return nil
}

func insertRuleTx(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, timelineID *uuid.UUID, rule domain.SimulationRule) error {
	condJSON, err := json.Marshal(rule.Condition)
	if err != nil {
		return err
	}
	effJSON, err := json.Marshal(rule.Effect)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO simulation_rules (id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, uuid.New(), universeID, timelineID, rule.Key, rule.Name, rule.Description, rule.Priority, rule.Enabled, condJSON, effJSON)
	if err != nil {
		if ok, _ := isUniqueViolation(err); ok {
			return fmt.Errorf("%w: duplicate rule key %q", ErrConflict, rule.Key)
		}
		return fmt.Errorf("insert rule %q: %w", rule.Key, err)
	}
	return nil
}

func (r *UniverseRepository) ListUniversesForUser(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]domain.Universe, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			u.id, u.owner_id, u.name, u.description, u.seed, u.schema_version, u.initial_config, u.is_archived, u.created_at, u.updated_at,
			CASE WHEN u.owner_id = $1 THEN 'owner' ELSE 'read' END AS access_role
		FROM universes u
		WHERE (
			u.owner_id = $1
			OR EXISTS (
				SELECT 1 FROM universe_shares s
				WHERE s.universe_id = u.id AND s.shared_with_user_id = $1 AND s.revoked_at IS NULL
			)
		)
		AND ($2::boolean = TRUE OR u.is_archived = FALSE)
		ORDER BY u.updated_at DESC
	`, userID, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("list universes: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Universe, 0)
	for rows.Next() {
		var u domain.Universe
		var cfgRaw []byte
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &cfgRaw, &u.IsArchived, &u.CreatedAt, &u.UpdatedAt, &u.AccessRole); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cfgRaw, &u.InitialConfig)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *UniverseRepository) GetUniverseByID(ctx context.Context, id uuid.UUID) (domain.Universe, error) {
	var u domain.Universe
	var cfgRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, owner_id, name, description, seed, schema_version, initial_config, is_archived, created_at, updated_at
		FROM universes
		WHERE id = $1
	`, id).Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &cfgRaw, &u.IsArchived, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Universe{}, ErrNotFound
		}
		return domain.Universe{}, fmt.Errorf("get universe: %w", err)
	}
	_ = json.Unmarshal(cfgRaw, &u.InitialConfig)
	return u, nil
}

// GetUserAccessRole returns "owner", "read", or "" if the user has no access.
func (r *UniverseRepository) GetUserAccessRole(ctx context.Context, universeID, userID uuid.UUID) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx, `
		SELECT
			CASE
				WHEN u.owner_id = $2 THEN 'owner'
				WHEN EXISTS (
					SELECT 1 FROM universe_shares s
					WHERE s.universe_id = u.id AND s.shared_with_user_id = $2 AND s.revoked_at IS NULL
				) THEN 'read'
				ELSE ''
			END
		FROM universes u
		WHERE u.id = $1
	`, universeID, userID).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return role, nil
}

func (r *UniverseRepository) GetUniverseByShareTokenHash(ctx context.Context, tokenHash string) (domain.Universe, error) {
	var u domain.Universe
	var cfgRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.owner_id, u.name, u.description, u.seed, u.schema_version, u.initial_config, u.is_archived, u.created_at, u.updated_at
		FROM universe_shares s
		JOIN universes u ON u.id = s.universe_id
		WHERE s.share_token_hash = $1 AND s.revoked_at IS NULL
	`, tokenHash).Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &cfgRaw, &u.IsArchived, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Universe{}, ErrNotFound
		}
		return domain.Universe{}, err
	}
	_ = json.Unmarshal(cfgRaw, &u.InitialConfig)
	u.AccessRole = "read"
	return u, nil
}

func (r *UniverseRepository) UpdateUniverse(ctx context.Context, u domain.Universe) (domain.Universe, error) {
	cfgJSON, err := json.Marshal(u.InitialConfig)
	if err != nil {
		return domain.Universe{}, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var updated domain.Universe
	var cfgRaw []byte
	err = tx.QueryRow(ctx, `
		UPDATE universes
		SET name = $2, description = $3, seed = $4, initial_config = $5, is_archived = $6, updated_at = NOW()
		WHERE id = $1
		RETURNING id, owner_id, name, description, seed, schema_version, initial_config, is_archived, created_at, updated_at
	`, u.ID, u.Name, u.Description, u.Seed, cfgJSON, u.IsArchived).Scan(
		&updated.ID, &updated.OwnerID, &updated.Name, &updated.Description, &updated.Seed, &updated.SchemaVersion, &cfgRaw, &updated.IsArchived, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Universe{}, ErrNotFound
		}
		return domain.Universe{}, fmt.Errorf("update universe: %w", err)
	}
	_ = json.Unmarshal(cfgRaw, &updated.InitialConfig)
	updated.AccessRole = "owner"

	// If the root timeline is still at tick 0, synchronize its config and tick-0 snapshot seed/hash.
	var rootID uuid.UUID
	var rootTick int64
	err = tx.QueryRow(ctx, `SELECT id, current_tick FROM timelines WHERE universe_id = $1 AND is_root = TRUE`, u.ID).Scan(&rootID, &rootTick)
	if err == nil && rootTick == 0 {
		_, err = tx.Exec(ctx, `UPDATE timelines SET config = $2, updated_at = NOW() WHERE id = $1`, rootID, cfgJSON)
		if err != nil {
			return domain.Universe{}, err
		}
		if err := refreshRootTickZeroTx(ctx, tx, u.ID, rootID, updated.Seed); err != nil {
			return domain.Universe{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, err
	}
	return updated, nil
}

func (r *UniverseRepository) DeleteUniverse(ctx context.Context, id uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM universes WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete universe: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UniverseRepository) ListFactions(ctx context.Context, universeID uuid.UUID) ([]domain.Faction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, universe_id, key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, created_at, updated_at
		FROM factions
		WHERE universe_id = $1
		ORDER BY key ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Faction, 0)
	for rows.Next() {
		var f domain.Faction
		var prodRaw, consRaw []byte
		if err := rows.Scan(&f.ID, &f.UniverseID, &f.Key, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability, &prodRaw, &consRaw, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(prodRaw, &f.ProductionModifiers)
		_ = json.Unmarshal(consRaw, &f.ConsumptionModifiers)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *UniverseRepository) ListRelationships(ctx context.Context, universeID uuid.UUID) ([]domain.Relationship, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, universe_id, source_faction_key, target_faction_key, score, status, created_at, updated_at
		FROM relationships
		WHERE universe_id = $1
		ORDER BY source_faction_key ASC, target_faction_key ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Relationship, 0)
	for rows.Next() {
		var rel domain.Relationship
		if err := rows.Scan(&rel.ID, &rel.UniverseID, &rel.SourceFactionKey, &rel.TargetFactionKey, &rel.Score, &rel.Status, &rel.CreatedAt, &rel.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, rows.Err()
}

func (r *UniverseRepository) ReplaceInitialEntities(ctx context.Context, universeID uuid.UUID, factions []domain.Faction, relationships []domain.Relationship) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var seed int64
	if err := tx.QueryRow(ctx, `SELECT seed FROM universes WHERE id = $1`, universeID).Scan(&seed); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if _, err := engine.BuildInitialState(seed, factions, relationships); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM relationships WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	if err := insertFactionsTx(ctx, tx, universeID, factions); err != nil {
		return err
	}
	if err := insertRelationshipsTx(ctx, tx, universeID, relationships); err != nil {
		return err
	}

	// Update tick-0 snapshot on root timeline if root timeline has not advanced past tick 0.
	var rootID uuid.UUID
	var rootTick int64
	err = tx.QueryRow(ctx, `SELECT id, current_tick FROM timelines WHERE universe_id = $1 AND is_root = TRUE`, universeID).Scan(&rootID, &rootTick)
	if err == nil && rootTick == 0 {
		if err := refreshRootTickZeroTx(ctx, tx, universeID, rootID, seed); err != nil {
			return err
		}
	}

	_, _ = tx.Exec(ctx, `UPDATE universes SET updated_at = NOW() WHERE id = $1`, universeID)
	return tx.Commit(ctx)
}

func refreshRootTickZeroTx(ctx context.Context, tx pgx.Tx, universeID, rootID uuid.UUID, seed int64) error {
	fRows, err := tx.Query(ctx, `
		SELECT id, universe_id, key, name, description, population, food, energy, materials, technology, stability, production_modifiers, consumption_modifiers, created_at, updated_at
		FROM factions WHERE universe_id = $1 ORDER BY key ASC
	`, universeID)
	if err != nil {
		return err
	}
	var factions []domain.Faction
	for fRows.Next() {
		var f domain.Faction
		var prodRaw, consRaw []byte
		if err := fRows.Scan(&f.ID, &f.UniverseID, &f.Key, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability, &prodRaw, &consRaw, &f.CreatedAt, &f.UpdatedAt); err != nil {
			fRows.Close()
			return err
		}
		_ = json.Unmarshal(prodRaw, &f.ProductionModifiers)
		_ = json.Unmarshal(consRaw, &f.ConsumptionModifiers)
		factions = append(factions, f)
	}
	fRows.Close()

	rRows, err := tx.Query(ctx, `
		SELECT id, universe_id, source_faction_key, target_faction_key, score, status, created_at, updated_at
		FROM relationships WHERE universe_id = $1 ORDER BY source_faction_key ASC, target_faction_key ASC
	`, universeID)
	if err != nil {
		return err
	}
	var rels []domain.Relationship
	for rRows.Next() {
		var rel domain.Relationship
		if err := rRows.Scan(&rel.ID, &rel.UniverseID, &rel.SourceFactionKey, &rel.TargetFactionKey, &rel.Score, &rel.Status, &rel.CreatedAt, &rel.UpdatedAt); err != nil {
			rRows.Close()
			return err
		}
		rels = append(rels, rel)
	}
	rRows.Close()

	initialState, err := engine.BuildInitialState(seed, factions, rels)
	if err != nil {
		return err
	}
	stateHash, stateJSON, err := engine.ComputeStateHash(initialState)
	if err != nil {
		return err
	}
	summaryJSON, err := json.Marshal(engine.ComputeSummary(initialState, 0, 0))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE snapshots
		SET state_json = $2, state_hash = $3, summary = $4
		WHERE timeline_id = $1 AND tick = 0
	`, rootID, stateJSON, stateHash, summaryJSON)
	return err
}

func (r *UniverseRepository) CreateShare(ctx context.Context, share domain.UniverseShare) (domain.UniverseShare, error) {
	if share.ID == uuid.Nil {
		share.ID = uuid.New()
	}
	var tokenHashPtr *string
	if share.ShareTokenHash != "" {
		tokenHashPtr = &share.ShareTokenHash
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO universe_shares (id, universe_id, shared_with_user_id, share_token_hash, label, permission, created_by)
		VALUES ($1, $2, $3, $4, $5, 'read', $6)
		RETURNING id, universe_id, shared_with_user_id, label, permission, created_by, created_at, revoked_at
	`, share.ID, share.UniverseID, share.SharedWithUserID, tokenHashPtr, share.Label, share.CreatedBy).Scan(
		&share.ID, &share.UniverseID, &share.SharedWithUserID, &share.Label, &share.Permission, &share.CreatedBy, &share.CreatedAt, &share.RevokedAt,
	)
	if err != nil {
		if ok, _ := isUniqueViolation(err); ok {
			return domain.UniverseShare{}, fmt.Errorf("%w: user already has read access to this universe", ErrConflict)
		}
		return domain.UniverseShare{}, fmt.Errorf("create share: %w", err)
	}
	return share, nil
}

func (r *UniverseRepository) ListShares(ctx context.Context, universeID uuid.UUID) ([]domain.UniverseShare, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.universe_id, s.shared_with_user_id, COALESCE(u.email, ''), COALESCE(u.display_name, ''), s.label, s.permission, s.created_by, s.created_at, s.revoked_at
		FROM universe_shares s
		LEFT JOIN users u ON u.id = s.shared_with_user_id
		WHERE s.universe_id = $1 AND s.revoked_at IS NULL
		ORDER BY s.created_at DESC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.UniverseShare, 0)
	for rows.Next() {
		var s domain.UniverseShare
		if err := rows.Scan(&s.ID, &s.UniverseID, &s.SharedWithUserID, &s.SharedWithEmail, &s.SharedWithName, &s.Label, &s.Permission, &s.CreatedBy, &s.CreatedAt, &s.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *UniverseRepository) RevokeShare(ctx context.Context, universeID, shareID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE universe_shares SET revoked_at = NOW()
		WHERE id = $1 AND universe_id = $2 AND revoked_at IS NULL
	`, shareID, universeID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
