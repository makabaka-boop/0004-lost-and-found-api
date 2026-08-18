package auth

import (
	"testing"
	"time"

	"lostfound/internal/model"
)

func TestTokenManagerRoundTrip(t *testing.T) {
	m := NewTokenManager("test-secret", time.Hour)
	token, err := m.Sign(42, model.RoleAdmin)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	claims, err := m.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.UserID != 42 || claims.Role != model.RoleAdmin {
		t.Fatalf("claims = %+v, want uid=42 role=ADMIN", claims)
	}
}

func TestTokenManagerTampered(t *testing.T) {
	m := NewTokenManager("test-secret", time.Hour)
	token, _ := m.Sign(1, model.RoleUser)
	if _, err := m.Verify(token + "x"); err == nil {
		t.Fatal("expected error for tampered signature")
	}
}

func TestTokenManagerExpired(t *testing.T) {
	m := NewTokenManager("test-secret", -time.Minute)
	token, err := m.Sign(1, model.RoleUser)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := m.Verify(token); err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestTokenManagerWrongSecret(t *testing.T) {
	a := NewTokenManager("secret-a", time.Hour)
	b := NewTokenManager("secret-b", time.Hour)
	token, _ := a.Sign(7, model.RoleUser)
	if _, err := b.Verify(token); err == nil {
		t.Fatal("expected error when verifying with a different secret")
	}
}
