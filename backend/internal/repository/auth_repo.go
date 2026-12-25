package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chronos/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuthRepository struct {
	pool *pgxpool.Pool
}

func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool}
}

func (r *AuthRepository) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	if user.ID == uuid.Nil {
		user.ID = uuid.New()
	}
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	user.Username = strings.ToLower(strings.TrimSpace(user.Username))

	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, username, display_name, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, email, username, display_name, password_hash, created_at, updated_at
	`, user.ID, user.Email, user.Username, user.DisplayName, user.PasswordHash).Scan(
		&user.ID, &user.Email, &user.Username, &user.DisplayName, &user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if ok, _ := isUniqueViolation(err); ok {
			return domain.User{}, fmt.Errorf("%w: email or username already in use", ErrConflict)
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (r *AuthRepository) GetUserByEmailOrUsername(ctx context.Context, identifier string) (domain.User, error) {
	ident := strings.ToLower(strings.TrimSpace(identifier))
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, username, display_name, password_hash, created_at, updated_at
		FROM users
		WHERE email = $1 OR username = $1
	`, ident).Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

func (r *AuthRepository) GetUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, username, display_name, password_hash, created_at, updated_at
		FROM users
		WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

func (r *AuthRepository) UpdateUserProfile(ctx context.Context, id uuid.UUID, displayName string) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		SET display_name = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, email, username, display_name, password_hash, created_at, updated_at
	`, id, displayName).Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, ErrNotFound
		}
		return domain.User{}, fmt.Errorf("update user profile: %w", err)
	}
	return u, nil
}

func (r *AuthRepository) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1
	`, id, passwordHash)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AuthRepository) CreateSession(ctx context.Context, sess domain.Session) (domain.Session, error) {
	if sess.ID == uuid.Nil {
		sess.ID = uuid.New()
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, user_id, token_hash, csrf_token_hash, user_agent, ip_address, expires_at, created_at, last_seen_at
	`, sess.ID, sess.UserID, sess.TokenHash, sess.CSRFTokenHash, sess.UserAgent, sess.IPAddress, sess.ExpiresAt).Scan(
		&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRFTokenHash, &sess.UserAgent, &sess.IPAddress, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastSeenAt,
	)
	if err != nil {
		return domain.Session{}, fmt.Errorf("create session: %w", err)
	}
	return sess, nil
}

func (r *AuthRepository) GetSessionAndUserByTokenHash(ctx context.Context, tokenHash string) (domain.Session, domain.User, error) {
	var s domain.Session
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT
			s.id, s.user_id, s.token_hash, s.csrf_token_hash, s.user_agent, s.ip_address, s.expires_at, s.created_at, s.last_seen_at,
			u.id, u.email, u.username, u.display_name, u.password_hash, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, tokenHash).Scan(
		&s.ID, &s.UserID, &s.TokenHash, &s.CSRFTokenHash, &s.UserAgent, &s.IPAddress, &s.ExpiresAt, &s.CreatedAt, &s.LastSeenAt,
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Session{}, domain.User{}, ErrNotFound
		}
		return domain.Session{}, domain.User{}, fmt.Errorf("get session: %w", err)
	}
	return s, u, nil
}

func (r *AuthRepository) TouchSession(ctx context.Context, sessionID uuid.UUID) {
	_, _ = r.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = NOW() WHERE id = $1`, sessionID)
}

func (r *AuthRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (r *AuthRepository) DeleteAllUserSessionsExcept(ctx context.Context, userID uuid.UUID, keepSessionID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id <> $2`, userID, keepSessionID)
	return err
}

func (r *AuthRepository) PurgeExpiredSessions(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, time.Now())
	return err
}
