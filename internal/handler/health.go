package handler

import (
	"encoding/json"
	"net/http"
)

type healthResponse struct {
	Status     string `json:"status"`
	ActiveJobs int    `json:"active_jobs"`
	MaxJobs    int    `json:"max_jobs"`
}

// Health returns an HTTP handler reporting service liveness and worker slot usage.
func Health(activeJobs func() int, maxJobs int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		active := 0
		if activeJobs != nil {
			active = activeJobs()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(healthResponse{
			Status:     "ok",
			ActiveJobs: active,
			MaxJobs:    maxJobs,
		})
	}
}
