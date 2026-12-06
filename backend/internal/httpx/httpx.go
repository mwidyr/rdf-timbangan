// Package httpx has the small JSON helpers every handler shares, so errors look the same everywhere.
package httpx

import (
	"encoding/json"
	"net/http"
)

// ErrorBody is the error shape returned by every endpoint: a message, and the field it is about
// when the error is a validation problem.
type ErrorBody struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, ErrorBody{Error: msg})
}

func FieldError(w http.ResponseWriter, status int, field, msg string) {
	JSON(w, status, ErrorBody{Error: msg, Field: field})
}

// Decode reads a JSON request body into dst, rejecting unknown fields so typos fail loudly.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		Error(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// NeedsRequest answers 403 and tells the client that the action is possible after an edit request
// is approved, so the UI can offer "Ajukan permohonan" instead of a dead end (docs/02-roles-permissions.md).
func NeedsRequest(w http.ResponseWriter, msg string) {
	JSON(w, http.StatusForbidden, map[string]any{"error": msg, "needs_request": true})
}
