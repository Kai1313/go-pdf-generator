package handler

import (
	"encoding/json"
	"net/http"

	"pdfgen/internal/renderer"
)

// Templates handles GET /api/v1/templates and lists all registered templates.
func Templates(reg *renderer.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"templates": reg.List(),
		})
	}
}
