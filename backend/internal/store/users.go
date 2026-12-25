package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("not found")

func (s *Store) CreateUser(ctx context.Context, email, username, displayName, passwordHash string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	username = strings.ToLower(strings.TrimSpace(username))
	const q = `INSERT INTO users (id, email, username, display_name, password_hash)
               VALUES ($1::uuid, $2, $3, $4, $5)
               RETURNING id::text, email, username, display_name, created_at, updated_at`
	u := &User{PasswordHash: passwordHash}
	err := s.pool.QueryRow(ctx, q, newUUID(), email, username, displayName, passwordHash).
		Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	const q = `SELECT id::text, email, username, display_name, password_hash, created_at, updated_at
               FROM users WHERE lower(email) = lower($1)`
	return s.scanUser(s.pool.QueryRow(ctx, q, strings.TrimSpace(email)))
}

func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	const q = `SELECT id::text, email, username, display_name, password_hash, created_at, updated_at
               FROM users WHERE lower(username) = lower($1)`
	return s.scanUser(s.pool.QueryRow(ctx, q, strings.TrimSpace(username)))
}

func (s *Store) UserByEmailOrUsername(ctx context.Context, login string) (*User, error) {
	login = strings.TrimSpace(login)
	if u, err := s.UserByEmail(ctx, login); err == nil {
		return u, nil
	}
	return s.UserByUsername(ctx, login)
}

func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	const q = `SELECT id::text, email, username, display_name, password_hash, created_at, updated_at
               FROM users WHERE id = $1::uuid`
	return s.scanUser(s.pool.QueryRow(ctx, q, id))
}

func (s *Store) UpdateProfile(ctx context.Context, id, displayName string) (*User, error) {
	const q = `UPDATE users SET display_name=$2, updated_at=now() WHERE id=$1::uuid
               RETURNING id::text, email, username, display_name, password_hash, created_at, updated_at`
	return s.scanUser(s.pool.QueryRow(ctx, q, id, displayName))
}

func (s *Store) scanUser(row pgx.Row) (*User, error) {
	u := &User{}
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// --- sessions -----------------------------------------------------------

func (s *Store) CreateSession(ctx context.Context, userID, tokenHash, csrfToken string, expiresAt time.Time) (*Session, error) {
	const q = `INSERT INTO sessions (id, user_id, token_hash, csrf_token, expires_at)
               VALUES ($1::uuid, $2::uuid, $3, $4, $5)
               RETURNING id::text, user_id::text, expires_at, created_at, last_seen_at`
	sess := &Session{TokenHash: tokenHash, CSRFToken: csrfToken}
	err := s.pool.QueryRow(ctx, q, newUUID(), userID, tokenHash, csrfToken, expiresAt).
		Scan(&sess.ID, &sess.UserID, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastSeenAt)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) SessionByTokenHash(ctx context.Context, tokenHash string) (*Session, *User, error) {
	const q = `SELECT s.id::text, s.user_id::text, s.csrf_token, s.expires_at, s.created_at, s.last_seen_at,
                      u.id::text, u.email, u.username, u.display_name, u.password_hash, u.created_at, u.updated_at
               FROM sessions s JOIN users u ON u.id = s.user_id
               WHERE s.token_hash=$1 AND s.revoked_at IS NULL`
	var sess Session
	var user User
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(
		&sess.ID, &sess.UserID, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastSeenAt,
		&user.ID, &user.Email, &user.Username, &user.DisplayName, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return &sess, &user, nil
}

func (s *Store) TouchSession(ctx context.Context, id string, lastSeen time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at=$2 WHERE id=$1::uuid`, id, lastSeen)
	return err
}

func (s *Store) RevokeSession(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE id=$1::uuid AND revoked_at IS NULL`, id)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, before time.Time) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < $1`, before)
	return err
}
