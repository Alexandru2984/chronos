package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrForbidden     = errors.New("forbidden")
	ErrConflict      = errors.New("conflict")
	ErrInvalidInput  = errors.New("invalid input")
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateUser(ctx context.Context, email, displayName, passwordHash string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `INSERT INTO users (email, display_name, password_hash) VALUES ($1,$2,$3)
		RETURNING id,email,display_name,password_hash,created_at,updated_at`, email, displayName, passwordHash).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil { return User{}, err }
	return u, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `SELECT id,email,display_name,password_hash,created_at,updated_at FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return User{}, ErrNotFound }
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `SELECT id,email,display_name,password_hash,created_at,updated_at FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return User{}, ErrNotFound }
	return u, err
}

func (s *Store) CreateSession(ctx context.Context, userID uuid.UUID, token string, ttl time.Duration) (Session, error) {
	var sess Session
	h := hashToken(token)
	expires := time.Now().UTC().Add(ttl)
	err := s.pool.QueryRow(ctx, `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1,$2,$3)
		RETURNING id,user_id,token_hash,created_at,expires_at,revoked_at`, userID, h, expires).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CreatedAt, &sess.ExpiresAt, &sess.RevokedAt)
	return sess, err
}

func (s *Store) GetSessionByToken(ctx context.Context, token string) (Session, error) {
	var sess Session
	h := hashToken(token)
	err := s.pool.QueryRow(ctx, `SELECT id,user_id,token_hash,created_at,expires_at,revoked_at FROM sessions WHERE token_hash=$1`, h).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CreatedAt, &sess.ExpiresAt, &sess.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Session{}, ErrNotFound }
	if err != nil { return Session{}, err }
	if sess.RevokedAt != nil || time.Now().UTC().After(sess.ExpiresAt) {
		return Session{}, ErrUnauthorized
	}
	return sess, nil
}

func (s *Store) RevokeSessionByToken(ctx context.Context, token string) error {
	h := hashToken(token)
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, h)
	return err
}

func (s *Store) CreateUniverse(ctx context.Context, u Universe) (Universe, error) {
	if u.Config == nil { u.Config = json.RawMessage(`{}`) }
	err := s.pool.QueryRow(ctx, `INSERT INTO universes (owner_id,name,description,seed,schema_version,is_archived,config)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id,owner_id,name,description,seed,schema_version,is_archived,config,created_at,updated_at`,
		u.OwnerID, u.Name, u.Description, u.Seed, 1, u.IsArchived, u.Config).
		Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.Config, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

func (s *Store) ListUniverses(ctx context.Context, userID uuid.UUID) ([]Universe, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,owner_id,name,description,seed,schema_version,is_archived,config,created_at,updated_at
		FROM universes WHERE owner_id=$1 ORDER BY updated_at DESC`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Universe
	for rows.Next() {
		var u Universe
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.Config, &u.CreatedAt, &u.UpdatedAt); err != nil { return nil, err }
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) GetUniverse(ctx context.Context, id uuid.UUID) (Universe, error) {
	var u Universe
	err := s.pool.QueryRow(ctx, `SELECT id,owner_id,name,description,seed,schema_version,is_archived,config,created_at,updated_at FROM universes WHERE id=$1`, id).
		Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.Config, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Universe{}, ErrNotFound }
	return u, err
}

func (s *Store) UpdateUniverse(ctx context.Context, u Universe) (Universe, error) {
	if u.Config == nil { u.Config = json.RawMessage(`{}`) }
	err := s.pool.QueryRow(ctx, `UPDATE universes SET name=$2,description=$3,seed=$4,is_archived=$5,config=$6,updated_at=now() WHERE id=$1
		RETURNING id,owner_id,name,description,seed,schema_version,is_archived,config,created_at,updated_at`,
		u.ID, u.Name, u.Description, u.Seed, u.IsArchived, u.Config).
		Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.Config, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Universe{}, ErrNotFound }
	return u, err
}

func (s *Store) DeleteUniverse(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM universes WHERE id=$1`, id)
	if err != nil { return err }
	if ct.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (s *Store) CanReadUniverse(ctx context.Context, universeID, userID uuid.UUID) (bool, error) {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM universes WHERE id=$1`, universeID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) { return false, ErrNotFound }
	if err != nil { return false, err }
	if owner == userID { return true, nil }
	var n int
	err = s.pool.QueryRow(ctx, `SELECT COUNT(1) FROM universe_shares WHERE universe_id=$1 AND user_id=$2`, universeID, userID).Scan(&n)
	return n > 0, err
}

func (s *Store) IsUniverseOwner(ctx context.Context, universeID, userID uuid.UUID) (bool, error) {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM universes WHERE id=$1`, universeID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) { return false, ErrNotFound }
	if err != nil { return false, err }
	return owner == userID, nil
}
