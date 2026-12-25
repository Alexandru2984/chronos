package auth

import "testing"

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil { t.Fatal(err) }
	if !CheckPassword(hash, "secret123") { t.Fatal("expected password to match") }
	if CheckPassword(hash, "wrong") { t.Fatal("expected mismatch") }
}

func TestPasswordTooShort(t *testing.T) {
	if _, err := HashPassword("short"); err == nil { t.Fatal("expected error") }
}

func TestNormalizeEmail(t *testing.T) {
	if NormalizeEmail("  A@B.COM ") != "a@b.com" { t.Fatal("normalize failed") }
}
