package middleware

import "net/http"

// Semaphore bounds concurrent job execution using a buffered channel.
type Semaphore struct {
	slots chan struct{}
}

// NewSemaphore creates a Semaphore with max concurrent slots.
func NewSemaphore(max int) *Semaphore {
	return &Semaphore{slots: make(chan struct{}, max)}
}

// Active returns the number of currently occupied worker slots.
func (s *Semaphore) Active() int {
	return len(s.slots)
}

// Limit rejects requests with 503 Service Unavailable when all worker slots are occupied.
func (s *Semaphore) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
			next.ServeHTTP(w, r)
		default:
			WriteJSONError(w, http.StatusServiceUnavailable, "server busy, concurrency limit reached")
		}
	})
}
