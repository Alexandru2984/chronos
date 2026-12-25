package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashingAndVerification(t *testing.T) {
	hash, err := HashPassword("Chronos#Secure2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id PHC hash, got %s", hash)
	}
	if strings.Contains(hash, "Chronos#Secure2026") {
		t.Fatalf("hash leaked plaintext password")
	}
	if !VerifyPassword("Chronos#Secure2026", hash) {
		t.Fatalf("VerifyPassword failed for valid password")
	}
	if VerifyPassword("WrongPassword123", hash) {
		t.Fatalf("VerifyPassword succeeded for wrong password")
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatalf("expected short password rejection")
	}
}

func TestSecureTokenGeneration(t *testing.T) {
	tok1, hash1, err := GenerateSecureToken()
	if err != nil {
		t.Fatalf("GenerateSecureToken: %v", err)
	}
	tok2, hash2, err := GenerateSecureToken()
	if err != nil {
		t.Fatalf("GenerateSecureToken 2: %v", err)
	}
	if tok1 == tok2 || hash1 == hash2 {
		t.Fatalf("expected distinct random tokens")
	}
	if HashToken(tok1) != hash1 {
		t.Fatalf("HashToken mismatch")
	}
	if !ConstantTimeHashEqual(hash1, HashToken(tok1)) {
		t.Fatalf("ConstantTimeHashEqual failed for equal hashes")
	}
	if ConstantTimeHashEqual(hash1, hash2) {
		t.Fatalf("ConstantTimeHashEqual returned true for distinct hashes")
	}
}
