package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lostfound/internal/auth"
	"lostfound/internal/model"
	"lostfound/internal/repository"
	"lostfound/internal/service"
)

type noopStore struct{}

func (noopStore) WithTx(ctx context.Context, fn repository.TxFunc) error { return nil }

func TestAuthMiddlewareRejectsInvalidBearerWithIdentityHeaders(t *testing.T) {
	svc := service.NewWithAuth(noopStore{}, auth.NewTokenManager("test-secret", time.Hour), auth.NewPasswordHasher())
	a := newAPI(svc, nil, nil)

	cases := []struct {
		name  string
		token string
	}{
		{
			name:  "malformed",
			token: "not-a-jwt",
		},
		{
			name:  "forged",
			token: forgedToken(t),
		},
		{
			name:  "expired",
			token: expiredToken(t),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := 0
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called++
				w.WriteHeader(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/items", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("X-User-Id", "1001")
			req.Header.Set("X-User-Role", string(model.RoleAdmin))

			rec := httptest.NewRecorder()
			a.authMiddleware(next).ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("assertion failed: status = %d, want %d for %s bearer token", rec.Code, http.StatusUnauthorized, tc.name)
			}
			if called != 0 {
				t.Fatalf("assertion failed: protected handler was called %d times, want 0 for %s bearer token", called, tc.name)
			}
		})
	}
}

func forgedToken(t *testing.T) string {
	t.Helper()

	tm := auth.NewTokenManager("other-secret", time.Hour)
	token, err := tm.Sign(1001, model.RoleAdmin)
	if err != nil {
		t.Fatalf("sign forged token: %v", err)
	}
	return token
}

func expiredToken(t *testing.T) string {
	t.Helper()

	tm := auth.NewTokenManager("test-secret", -time.Hour)
	token, err := tm.Sign(1001, model.RoleAdmin)
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}
	return token
}
