package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

const (
	SessionCookieName = "chronos_session"
	CSRFCookieName    = "chronos_csrf"
	CSRFHeaderName    = "X-CSRF-Token"
)

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// VerifyPassword compares a bcrypt hash against a candidate plaintext password in constant-ish time.
func VerifyPassword(passwordHash, password string) bool {
	if len(password) == 0 || len(password) > 128 || passwordHash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) == nil
}

// GenerateSessionToken generates a 256-bit cryptographically random bearer token
// and returns (rawTokenForClientOnly, sha256HexHashForDatabase, error).
func GenerateSessionToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate session entropy: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken returns the lowercase SHA-256 hex digest of a raw session token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// DeriveCSRFToken computes a session-bound CSRF token via HMAC-SHA256(secret, sessionTokenHash).
func DeriveCSRFToken(secret []byte, sessionTokenHash string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("chronos-csrf-v1:"))
	mac.Write([]byte(sessionTokenHash))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyCSRFToken checks a client-supplied CSRF token in constant time.
func VerifyCSRFToken(secret []byte, sessionTokenHash, candidate string) bool {
	if sessionTokenHash == "" || candidate == "" {
		return false
	}
	expected := DeriveCSRFToken(secret, sessionTokenHash)
	return hmac.Equal([]byte(expected), []byte(candidate))
}

// ValidateRegistration checks email, username, display name, and password constraints.
func ValidateRegistration(email, username, displayName, password string) error {
	trimmedEmail := strings.TrimSpace(email)
	if len(trimmedEmail) < 5 || len(trimmedEmail) > 254 {
		return fmt.Errorf("email must be between 5 and 254 characters")
	}
	addr, err := mail.ParseAddress(trimmedEmail)
	if err != nil || addr.Address != trimmedEmail || !strings.Contains(trimmedEmail, "@") {
		return fmt.Errorf("invalid email address format")
	}
	trimmedUser := strings.TrimSpace(username)
	if !usernameRe.MatchString(trimmedUser) {
		return fmt.Errorf("username must be 3..32 characters of letters, digits, '_', '.', or '-'")
	}
	if len(strings.TrimSpace(displayName)) > 80 {
		return fmt.Errorf("display_name must be at most 80 characters")
	}
	return ValidatePassword(password)
}

// ValidatePassword enforces password length bounds (bcrypt truncates >72 bytes, so cap at 72 bytes).
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}
	if len([]byte(password)) > 72 {
		return fmt.Errorf("password must be at most 72 bytes")
	}
	return nil
}
