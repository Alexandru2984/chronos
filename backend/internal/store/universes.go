package store

import (
	"context"
	"errors"
	"fmt"

	"chronos/internal/sim"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func newUUID() string { return uuid.NewString() }

// UniverseWithAccess adds the caller's effective permission to a universe.
type UniverseWithAccess struct {
	Universe
	Access string // "owner" or "read"
}

func (s *Store) CreateUniverse(ctx context.Context, ownerID, name, description string, seed int64, cfg *sim.SimulationConfig) (*Universe, *Timeline, error) {
	if err := sim.ValidateConfig(cfg); err != nil {
		return nil, nil, err
	}
	configJSON, err := encodeConfig(cfg)
	if err != nil {
		return nil, nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u := &Universe{OwnerID: ownerID, Name: name, Description: description, Seed: seed, SchemaVersion: cfg.SchemaVersion, Config: configJSON, Status: "active"}
	const uq = `INSERT INTO universes (id, owner_id, name, description, seed, schema_version, config)
                VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::jsonb)
                RETURNING id::text, created_at, updated_at`
	if err := tx.QueryRow(ctx, uq, newUUID(), ownerID, name, description, seed, cfg.SchemaVersion, string(configJSON)).
		Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, nil, fmt.Errorf("insert universe: %w", err)
	}
	root, err := s.insertRootTimeline(ctx, tx, u, cfg, configJSON)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return u, root, nil
}

func (s *Store) insertRootTimeline(ctx context.Context, tx pgx.Tx, u *Universe, cfg *sim.SimulationConfig, configJSON []byte) (*Timeline, error) {
	state, err := sim.NewState(cfg)
	if err != nil {
		return nil, err
	}
	hash, err := sim.HashCanonicalState(cfg, state, nil)
	if err != nil {
		return nil, err
	}
	stateJSON, err := encodeState(state)
	if err != nil {
		return nil, err
	}
	t := &Timeline{UniverseID: u.ID, ForkTick: 0, Name: "Root", Description: "Root timeline", Seed: u.Seed, Config: configJSON, CurrentTick: 0, StateHash: &hash, Status: "active"}
	const tq = `INSERT INTO timelines (id, universe_id, parent_id, fork_tick, name, description, seed, config, current_tick, state_hash, status)
                VALUES ($1::uuid, $2::uuid, NULL, 0, $3, $4, $5, $6::jsonb, 0, $7, 'active')
                RETURNING id::text, created_at, updated_at`
	if err := tx.QueryRow(ctx, tq, newUUID(), u.ID, t.Name, t.Description, t.Seed, string(configJSON), hash).
		Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, fmt.Errorf("insert root timeline: %w", err)
	}
	const sq = `INSERT INTO snapshots (id, timeline_id, tick, state, state_hash)
                VALUES ($1::uuid, $2::uuid, 0, $3::jsonb, $4)`
	if _, err := tx.Exec(ctx, sq, newUUID(), t.ID, string(stateJSON), hash); err != nil {
		return nil, fmt.Errorf("insert initial snapshot: %w", err)
	}
	return t, nil
}

func (s *Store) GetUniverse(ctx context.Context, id string) (*Universe, error) {
	const q = `SELECT id::text, owner_id::text, name, description, seed, schema_version,
                      config, status, created_at, updated_at
               FROM universes WHERE id=$1::uuid`
	return s.scanUniverse(s.pool.QueryRow(ctx, q, id))
}

func (s *Store) scanUniverse(row pgx.Row) (*Universe, error) {
	var u Universe
	var config []byte
	err := row.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &config, &u.Status, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Config = config
	return &u, nil
}

// ListUniverses returns universes owned by the user plus read-only shared
// universes.
func (s *Store) ListUniverses(ctx context.Context, userID string) ([]UniverseWithAccess, error) {
	const q = `SELECT u.id::text, u.owner_id::text, u.name, u.description, u.seed, u.schema_version,
                      u.config, u.status, u.created_at, u.updated_at,
                      CASE WHEN u.owner_id=$1::uuid THEN 'owner' ELSE 'read' END
               FROM universes u
               LEFT JOIN universe_shares s ON s.universe_id=u.id AND s.grantee_id=$1::uuid
               WHERE u.owner_id=$1::uuid OR s.grantee_id IS NOT NULL
               ORDER BY u.updated_at DESC`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UniverseWithAccess{}
	for rows.Next() {
		var u UniverseWithAccess
		var config []byte
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &config, &u.Status, &u.CreatedAt, &u.UpdatedAt, &u.Access); err != nil {
			return nil, err
		}
		u.Config = config
		out = append(out, u)
	}
	return out, rows.Err()
}

// UniverseAccess returns the effective access level for a user.
func (s *Store) UniverseAccess(ctx context.Context, universeID, userID string) (string, error) {
	const q = `SELECT CASE WHEN u.owner_id=$2::uuid THEN 'owner'
                           WHEN s.grantee_id IS NOT NULL THEN 'read' ELSE '' END
               FROM universes u
               LEFT JOIN universe_shares s ON s.universe_id=u.id AND s.grantee_id=$2::uuid
               WHERE u.id=$1::uuid`
	var access string
	err := s.pool.QueryRow(ctx, q, universeID, userID).Scan(&access)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return access, nil
}

type UniversePatch struct {
	Name        *string
	Description *string
	Seed        *int64
	Config      *sim.SimulationConfig
	Status      *string
}

func (s *Store) UpdateUniverse(ctx context.Context, id string, patch UniversePatch) (*Universe, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var name, description, status string
	var seed int64
	var config []byte
	if err := tx.QueryRow(ctx, `SELECT name, description, seed, status, config FROM universes WHERE id=$1::uuid`, id).
		Scan(&name, &description, &seed, &status, &config); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.Description != nil {
		description = *patch.Description
	}
	if patch.Seed != nil {
		seed = *patch.Seed
	}
	if patch.Status != nil {
		status = *patch.Status
	}
	if patch.Config != nil {
		data, err := encodeConfig(patch.Config)
		if err != nil {
			return nil, err
		}
		config = data
	}
	const q = `UPDATE universes SET name=$2, description=$3, seed=$4, status=$5, config=$6::jsonb, updated_at=now()
               WHERE id=$1::uuid
               RETURNING id::text, owner_id::text, name, description, seed, schema_version, config, status, created_at, updated_at`
	u, err := s.scanUniverse(tx.QueryRow(ctx, q, id, name, description, seed, status, string(config)))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) DeleteUniverse(ctx context.Context, id string) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM universes WHERE id=$1::uuid`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- sharing ------------------------------------------------------------

func (s *Store) AddShare(ctx context.Context, universeID, granteeEmail, permission string) error {
	if permission != "read" {
		return fmt.Errorf("unsupported permission %q", permission)
	}
	var granteeID string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(email)=lower($1)`, granteeEmail).Scan(&granteeID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO universe_shares (universe_id, grantee_id, permission)
        VALUES ($1::uuid, $2::uuid, $3)
        ON CONFLICT (universe_id, grantee_id) DO UPDATE SET permission=EXCLUDED.permission`,
		universeID, granteeID, permission)
	return err
}

func (s *Store) RemoveShare(ctx context.Context, universeID, granteeEmail string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM universe_shares
        WHERE universe_id=$1::uuid AND grantee_id=(SELECT id FROM users WHERE lower(email)=lower($2))`,
		universeID, granteeEmail)
	return err
}

func (s *Store) ListShares(ctx context.Context, universeID string) ([]User, error) {
	const q = `SELECT u.id::text, u.email, u.username, u.display_name, u.password_hash, u.created_at, u.updated_at
               FROM universe_shares s JOIN users u ON u.id=s.grantee_id
               WHERE s.universe_id=$1::uuid ORDER BY u.username`
	rows, err := s.pool.Query(ctx, q, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
