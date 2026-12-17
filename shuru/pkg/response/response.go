// Package response writes JSON responses using a consistent envelope:
//
//	success: {"data": ...}
//	failure: {"error": {"code": "...", "message": "...", "details": ...}}
package response

import (
	"encoding/json"
	"net/http"
)

// ErrorBody is the payload of an error response.
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type successEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// JSON writes v as JSON with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Success writes {"data": data}.
func Success(w http.ResponseWriter, status int, data any) {
	JSON(w, status, successEnvelope{Data: data})
}

// Error writes {"error": body}.
func Error(w http.ResponseWriter, status int, body ErrorBody) {
	JSON(w, status, errorEnvelope{Error: body})
}
