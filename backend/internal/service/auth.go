package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

// User is the public view of an account.
type User struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Session is a freshly issued credential.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Argon2id parameters recommended by OWASP.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
)

const (
	minPassword = 10
	maxPassword = 128
)

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash equalizes the cost of logins for unknown addresses.
var dummyHash, _ = hashPassword("chronos-timing-equalizer")

func (s *Service) withHashSlot(ctx context.Context, fn func()) error {
	select {
	case s.hashing <- struct{}{}:
		defer func() { <-s.hashing }()
		fn()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 254 {
		return "", invalidField("email", "must be a valid email address")
	}
	return email, nil
}

func checkPassword(field, password string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || len(password) > maxPassword {
		return invalidField(field, fmt.Sprintf("must be %d to %d characters", minPassword, maxPassword))
	}
	return nil
}

func checkDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 80 || strings.ContainsRune(name, 0) {
		return "", invalidField("displayName", "must be 1 to 80 characters")
	}
	return name, nil
}

// Register creates an account and signs it in.
func (s *Service) Register(ctx context.Context, email, password, displayName string) (User, Session, error) {
	var user User
	email, err := normalizeEmail(email)
	if err != nil {
		return user, Session{}, err
	}
	if err := checkPassword("password", password); err != nil {
		return user, Session{}, err
	}
	displayName, err = checkDisplayName(displayName)
	if err != nil {
		return user, Session{}, err
	}
	var hash string
	var hashErr error
	if err := s.withHashSlot(ctx, func() { hash, hashErr = hashPassword(password) }); err != nil {
		return user, Session{}, err
	}
	if hashErr != nil {
		return user, Session{}, hashErr
	}
	user = User{ID: uuid.New(), Email: email, DisplayName: displayName}
	err = s.pool.QueryRow(ctx, `INSERT INTO users (id, email, display_name, password_hash)
		VALUES ($1,$2,$3,$4) RETURNING created_at`, user.ID, email, displayName, hash).Scan(&user.CreatedAt)
	if isUniqueViolation(err) {
		return User{}, Session{}, fail(KindConflict, "email_taken", "an account with this email already exists")
	}
	if err != nil {
		return User{}, Session{}, err
	}
	session, err := s.createSession(ctx, user.ID)
	return user, session, err
}

var errBadCredentials = &Error{Kind: KindUnauthorized, Code: "invalid_credentials", Message: "email or password is incorrect"}

// Login verifies credentials and issues a session.
func (s *Service) Login(ctx context.Context, email, password string) (User, Session, error) {
	var user User
	var hash string
	if len(password) > maxPassword {
		return user, Session{}, errBadCredentials
	}
	err := s.pool.QueryRow(ctx, `SELECT id, email, display_name, created_at, password_hash FROM users WHERE lower(email) = $1`,
		strings.ToLower(strings.TrimSpace(email))).Scan(&user.ID, &user.Email, &user.DisplayName, &user.CreatedAt, &hash)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return User{}, Session{}, err
	}
	if !found {
		hash = dummyHash
	}
	var ok bool
	if err := s.withHashSlot(ctx, func() { ok = verifyPassword(hash, password) }); err != nil {
		return User{}, Session{}, err
	}
	if !found || !ok {
		return User{}, Session{}, errBadCredentials
	}
	session, err := s.createSession(ctx, user.ID)
	return user, session, err
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (Session, error) {
	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	session := Session{Token: token, ExpiresAt: time.Now().Add(s.SessionTTL)}
	_, err = s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1,$2,$3)`,
		tokenHash(token), userID, session.ExpiresAt)
	return session, err
}

// Authenticate resolves a session token to its user.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	var u User
	if token == "" || len(token) > 128 {
		return u, errUnauthenticated
	}
	err := s.pool.QueryRow(ctx, `SELECT u.id, u.email, u.display_name, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash(token)).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, errUnauthenticated
	}
	return u, err
}

var errUnauthenticated = &Error{Kind: KindUnauthorized, Code: "unauthenticated", Message: "sign in to continue"}

// Logout revokes one session.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash(token))
	return err
}

// UpdateProfile changes the display name.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName string) (User, error) {
	var u User
	name, err := checkDisplayName(displayName)
	if err != nil {
		return u, err
	}
	err = s.pool.QueryRow(ctx, `UPDATE users SET display_name = $2, updated_at = now() WHERE id = $1
		RETURNING id, email, display_name, created_at`, userID, name).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	return u, err
}

// ChangePassword replaces the password and revokes every other session.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, currentToken, current, next string) error {
	if err := checkPassword("newPassword", next); err != nil {
		return err
	}
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash); err != nil {
		return err
	}
	var ok bool
	var newHash string
	var hashErr error
	if err := s.withHashSlot(ctx, func() {
		if ok = len(current) <= maxPassword && verifyPassword(hash, current); ok {
			newHash, hashErr = hashPassword(next)
		}
	}); err != nil {
		return err
	}
	if !ok {
		return invalidField("currentPassword", "is incorrect")
	}
	if hashErr != nil {
		return hashErr
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, userID, newHash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, userID, tokenHash(currentToken))
		return err
	})
}

// PurgeSessions deletes expired sessions.
func (s *Service) PurgeSessions(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	return err
}
