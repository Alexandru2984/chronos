package store

import (
	"context"
	"encoding/json"
	"time"
)

func (s *Store) CreateUniverse(ctx context.Context, ownerID, name, description string, seed int64, initialState, rules json.RawMessage) (Universe, error) {
	var u Universe
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO universes (owner_id,name,description,seed,initial_state,rules)
		 VALUES ($1,$2,$3,$4,$5,$6)
		 RETURNING id,owner_id,name,description,seed,schema_version,initial_state,rules,archived_at,created_at,updated_at`,
		ownerID, name, description, seed, initialState, rules,
	).Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.InitialState, &u.Rules, &u.ArchivedAt, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

func (s *Store) ListUniverses(ctx context.Context, userID string) ([]Universe, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT u.id,u.owner_id,u.name,u.description,u.seed,u.schema_version,u.initial_state,u.rules,u.archived_at,u.created_at,u.updated_at,
		        CASE WHEN u.owner_id=$1 THEN 'owner' ELSE COALESCE(us.permission,'read') END as permission
		 FROM universes u
		 LEFT JOIN universe_shares us ON us.universe_id=u.id AND us.shared_with_user_id=$1
		 WHERE u.owner_id=$1 OR us.shared_with_user_id=$1
		 ORDER BY u.updated_at DESC`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Universe
	for rows.Next() {
		var u Universe
		if err := rows.Scan(&u.ID,&u.OwnerID,&u.Name,&u.Description,&u.Seed,&u.SchemaVersion,&u.InitialState,&u.Rules,&u.ArchivedAt,&u.CreatedAt,&u.UpdatedAt,&u.Permission); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) GetUniverse(ctx context.Context, id string) (Universe, error) {
	var u Universe
	err := s.Pool.QueryRow(ctx,
		`SELECT id,owner_id,name,description,seed,schema_version,initial_state,rules,archived_at,created_at,updated_at
		 FROM universes WHERE id=$1`, id,
	).Scan(&u.ID,&u.OwnerID,&u.Name,&u.Description,&u.Seed,&u.SchemaVersion,&u.InitialState,&u.Rules,&u.ArchivedAt,&u.CreatedAt,&u.UpdatedAt)
	if isNoRows(err) { return Universe{}, ErrNotFound }
	return u, err
}

func (s *Store) GetUniverseForUser(ctx context.Context, universeID, userID string) (Universe, error) {
	var u Universe
	err := s.Pool.QueryRow(ctx,
		`SELECT u.id,u.owner_id,u.name,u.description,u.seed,u.schema_version,u.initial_state,u.rules,u.archived_at,u.created_at,u.updated_at,
		        CASE WHEN u.owner_id=$2 THEN 'owner' ELSE us.permission END
		 FROM universes u
		 LEFT JOIN universe_shares us ON us.universe_id=u.id AND us.shared_with_user_id=$2
		 WHERE u.id=$1 AND (u.owner_id=$2 OR us.shared_with_user_id=$2)`, universeID, userID,
	).Scan(&u.ID,&u.OwnerID,&u.Name,&u.Description,&u.Seed,&u.SchemaVersion,&u.InitialState,&u.Rules,&u.ArchivedAt,&u.CreatedAt,&u.UpdatedAt,&u.Permission)
	if isNoRows(err) {
		// distinguish not found vs forbidden
		_, err2 := s.GetUniverse(ctx, universeID)
		if err2 == nil { return Universe{}, ErrForbidden }
		return Universe{}, ErrNotFound
	}
	return u, err
}

func (s *Store) UpdateUniverse(ctx context.Context, id, name, description string, seed int64, initialState, rules json.RawMessage, archived *bool) (Universe, error) {
	var u Universe
	err := s.Pool.QueryRow(ctx,
		`UPDATE universes SET name=$2, description=$3, seed=$4, initial_state=$5, rules=$6,
		  archived_at=CASE WHEN $7::bool IS NULL THEN archived_at WHEN $7::bool THEN now() ELSE NULL END,
		  updated_at=now()
		 WHERE id=$1
		 RETURNING id,owner_id,name,description,seed,schema_version,initial_state,rules,archived_at,created_at,updated_at`,
		id, name, description, seed, initialState, rules, archived,
	).Scan(&u.ID,&u.OwnerID,&u.Name,&u.Description,&u.Seed,&u.SchemaVersion,&u.InitialState,&u.Rules,&u.ArchivedAt,&u.CreatedAt,&u.UpdatedAt)
	if isNoRows(err) { return Universe{}, ErrNotFound }
	return u, err
}

func (s *Store) DeleteUniverse(ctx context.Context, id string) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM universes WHERE id=$1`, id)
	if err != nil { return err }
	if ct.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (s *Store) CreateShare(ctx context.Context, universeID, userID, permission string) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO universe_shares (universe_id, shared_with_user_id, permission) VALUES ($1,$2,$3)
		 ON CONFLICT (universe_id, shared_with_user_id) DO UPDATE SET permission=EXCLUDED.permission`,
		universeID, userID, permission)
	return err
}

func (s *Store) ListShares(ctx context.Context, universeID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT us.id, us.shared_with_user_id, u.email, us.permission, us.created_at
		 FROM universe_shares us JOIN users u ON u.id=us.shared_with_user_id WHERE us.universe_id=$1 ORDER BY us.created_at DESC`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, uid, email, perm string; var created time.Time
		if err := rows.Scan(&id,&uid,&email,&perm,&created); err != nil { return nil, err }
		out = append(out, map[string]any{"id":id,"user_id":uid,"email":email,"permission":perm,"created_at":created})
	}
	return out, rows.Err()
}
