package httpapi

import (
	"encoding/json"
	"net/http"

	"lostfound/internal/errs"
)

// envelope is the uniform error shape returned by the API.
type envelope struct {
	Error *errs.APIError `json:"error,omitempty"`
}

// writeJSON marshals v as the response body with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeData wraps payload in the top-level "data" object.
func writeData(w http.ResponseWriter, status int, payload any) {
	writeJSON(w, status, map[string]any{"data": payload})
}

// writeError serializes an APIError into the error envelope.
func writeError(w http.ResponseWriter, e *errs.APIError) {
	writeJSON(w, e.Status, envelope{Error: e})
}

// writeErr maps an arbitrary error to its HTTP representation.
func writeErr(w http.ResponseWriter, err error) {
	if ae, ok := errs.As(err); ok {
		writeError(w, ae)
		return
	}
	writeError(w, errs.Internal("内部错误"))
}
