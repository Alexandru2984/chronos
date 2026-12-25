package auth

import "testing"

func TestPasswordHashAndCheck(t *testing.T) {
	h, err := HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "secret123") {
		t.Fatal("check failed")
	}
	if CheckPassword(h, "wrong") {
		t.Fatal("wrong accepted")
	}
}

func TestTokenHash(t *testing.T) {
	tok, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if HashToken(tok) != hash {
		t.Fatal("hash mismatch")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("expected error")
	}
	if err := ValidatePassword("longenough"); err != nil {
		t.Fatal(err)
	}
}
