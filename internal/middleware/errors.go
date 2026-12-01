package middleware

import (
	"encoding/json"
	"net/http"
)

// WriteJSONError writes a consistent JSON error payload for HTTP failures.
func WriteJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
