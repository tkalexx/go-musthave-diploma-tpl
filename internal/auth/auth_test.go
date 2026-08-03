package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !CheckPassword(hash, "secret") {
		t.Fatal("expected password to match")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("expected password mismatch")
	}
}

func TestTokenManager(t *testing.T) {
	tm := NewTokenManager("test-secret")
	token, err := tm.Create(42, "alice")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	claims, err := tm.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if claims.UserID != 42 || claims.Login != "alice" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, err := tm.Parse("bad.token.value"); err == nil {
		t.Fatal("expected invalid token error")
	}
}
