package httpapi

import (
	"net/http"

	"lostfound/internal/service"
	"lostfound/internal/storage"
)

// NewRouter builds the HTTP routing tree with middleware wiring.
func NewRouter(svc *service.Service, pinger Pinger, st storage.Store) http.Handler {
	a := newAPI(svc, pinger, st)

	mux := http.NewServeMux()

	// Public endpoints.
	mux.HandleFunc("/healthz", a.healthz)
	mux.HandleFunc("/api/v1/auth/register", a.register)
	mux.HandleFunc("/api/v1/auth/login", a.login)

	// Authenticated item resources.
	mux.Handle("/api/v1/items", a.authMiddleware(http.HandlerFunc(a.routeItems)))
	mux.Handle("/api/v1/items/", a.authMiddleware(http.HandlerFunc(a.routeItems)))

	// Authenticated claim review + sub-resources.
	mux.Handle("/api/v1/claims/", a.authMiddleware(http.HandlerFunc(a.routeClaims)))

	// Notifications.
	mux.Handle("/api/v1/notifications", a.authMiddleware(http.HandlerFunc(a.routeNotifications)))
	mux.Handle("/api/v1/notifications/", a.authMiddleware(http.HandlerFunc(a.routeNotifications)))

	// Statistics.
	mux.Handle("/api/v1/stats/items", a.authMiddleware(requireAdmin(http.HandlerFunc(a.itemStats))))

	// Global log search/export.
	mux.Handle("/api/v1/logs", a.authMiddleware(requireAdmin(http.HandlerFunc(a.queryLogs))))
	mux.Handle("/api/v1/logs/export", a.authMiddleware(requireAdmin(http.HandlerFunc(a.exportLogs))))

	return mux
}

// routeNotifications dispatches notification sub-resources.
func (a *api) routeNotifications(w http.ResponseWriter, r *http.Request) {
	rest := r.URL.Path[len("/api/v1/notifications"):]
	trimmed := trimSlash(rest)
	segments := splitPath(trimmed)

	if len(segments) == 0 {
		if r.Method == http.MethodGet {
			a.listNotifications(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}
	// /{id}/read
	if len(segments) == 2 && segments[1] == "read" && r.Method == http.MethodPost {
		a.markNotificationRead(w, r)
		return
	}
	http.NotFound(w, r)
}

// routeClaims dispatches claim-level sub-resources.
func (a *api) routeClaims(w http.ResponseWriter, r *http.Request) {
	trimmed := trimSlash(r.URL.Path[len("/api/v1/claims"):])
	segments := splitPath(trimmed)

	if len(segments) == 2 {
		if segments[1] == "review" && r.Method == http.MethodPost {
			a.reviewClaim(w, r)
			return
		}
		if segments[1] == "cancel" && r.Method == http.MethodPost {
			a.cancelClaim(w, r)
			return
		}
		if segments[1] == "materials" {
			switch r.Method {
			case http.MethodPost:
				a.addClaimMaterial(w, r)
				return
			case http.MethodGet:
				a.listClaimMaterials(w, r)
				return
			}
		}
	}
	http.NotFound(w, r)
}

// routeItems dispatches item sub-resources by path shape.
func (a *api) routeItems(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	rest := path[len("/api/v1/items"):]

	switch {
	case rest == "" && r.Method == http.MethodPost:
		a.createItem(w, r)
	case rest == "" && r.Method == http.MethodGet:
		a.listItems(w, r)
	default:
		a.routeItemSub(w, r, rest)
	}
}

func (a *api) routeItemSub(w http.ResponseWriter, r *http.Request, rest string) {
	trimmed := trimSlash(rest)
	segments := splitPath(trimmed)

	// /{id}
	if len(segments) == 1 {
		switch r.Method {
		case http.MethodGet:
			a.getItem(w, r)
			return
		case http.MethodPut:
			a.updateItem(w, r)
			return
		case http.MethodDelete:
			a.deleteItem(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	// /{id}/status
	if len(segments) == 2 && segments[1] == "status" {
		if r.Method == http.MethodPatch {
			a.changeStatus(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	// /{id}/claims
	if len(segments) == 2 && segments[1] == "claims" {
		switch r.Method {
		case http.MethodPost:
			a.submitClaim(w, r)
			return
		case http.MethodGet:
			a.listClaims(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	// /{id}/logs
	if len(segments) == 2 && segments[1] == "logs" {
		if r.Method == http.MethodGet {
			a.listLogs(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	// /{id}/attachments
	if len(segments) == 2 && segments[1] == "attachments" {
		switch r.Method {
		case http.MethodGet:
			a.listAttachments(w, r)
			return
		case http.MethodPost:
			a.addAttachment(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	// /{id}/attachments/{aid}
	if len(segments) == 3 && segments[1] == "attachments" && r.Method == http.MethodDelete {
		a.deleteAttachment(w, r)
		return
	}

	// /{id}/matches
	if len(segments) == 2 && segments[1] == "matches" {
		if r.Method == http.MethodGet {
			a.itemMatches(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	http.NotFound(w, r)
}

func trimSlash(s string) string {
	for len(s) > 0 && s[0] == '/' {
		s = s[1:]
	}
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func splitPath(s string) []string {
	out := []string{}
	cur := ""
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
		} else {
			cur += string(s[i])
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
