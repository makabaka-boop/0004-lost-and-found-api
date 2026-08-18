package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/service"
)

type ctxKey int

const identityKey ctxKey = 1

// identityMiddleware parses X-User-Id and X-User-Role headers into the request context.
func identityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idStr := r.Header.Get("X-User-Id")
		roleStr := r.Header.Get("X-User-Role")

		if idStr == "" || roleStr == "" {
			writeError(w, errs.Unauthorized())
			return
		}

		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			writeError(w, errs.Unauthorized())
			return
		}

		role := model.UserRole(roleStr)
		if !model.ValidUserRole(role) {
			writeError(w, errs.Unauthorized())
			return
		}

		ctx := context.WithValue(r.Context(), identityKey, service.Identity{ID: id, Role: role})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// authMiddleware authenticates via JWT Bearer token when present, otherwise it
// falls back to the header-based identity used by the smoke test and legacy
// callers. This keeps both access paths working while preferring JWT.
func (a *api) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz := r.Header.Get("Authorization")
		if strings.HasPrefix(authz, "Bearer ") {
			token := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
			if token != "" {
				user, err := a.svc.ValidateToken(token)
				if err != nil {
					writeError(w, errs.Unauthorized())
					return
				}
				if user != nil {
					ctx := context.WithValue(r.Context(), identityKey, service.Identity{ID: user.ID, Role: user.Role})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}
		identityMiddleware(next).ServeHTTP(w, r)
	})
}

// requireAdmin blocks non-admin identities.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := identityFrom(r.Context())
		if !ok || id.Role != model.RoleAdmin {
			writeError(w, errs.Forbidden())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func identityFrom(ctx context.Context) (service.Identity, bool) {
	id, ok := ctx.Value(identityKey).(service.Identity)
	return id, ok
}

func requireIdentity(ctx context.Context) (service.Identity, *errs.APIError) {
	id, ok := identityFrom(ctx)
	if !ok {
		return service.Identity{}, errs.Unauthorized()
	}
	return id, nil
}
