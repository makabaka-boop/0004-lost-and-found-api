package auth

import "testing"

func TestPasswordHasherRoundTrip(t *testing.T) {
	h := NewPasswordHasher()
	hash, err := h.Hash("s3cret-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hash == "s3cret-password" {
		t.Fatal("hash must not equal plaintext")
	}
	if !h.Verify(hash, "s3cret-password") {
		t.Fatal("expected correct password to verify")
	}
	if h.Verify(hash, "wrong-password") {
		t.Fatal("expected wrong password to fail verification")
	}
}
