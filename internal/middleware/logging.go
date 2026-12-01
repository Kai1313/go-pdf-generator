package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"
)

type contextKey struct{}

// RequestMetrics captures per-request telemetry populated by middleware and handlers.
type RequestMetrics struct {
	RequestID      string
	Template       string
	PayloadSize    int64
	RowCount       int
	RenderDuration time.Duration
}

// MetricsFromContext returns the active RequestMetrics for the request, if present.
func MetricsFromContext(ctx context.Context) *RequestMetrics {
	m, _ := ctx.Value(contextKey{}).(*RequestMetrics)
	return m
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// RequestLogger logs each HTTP request as structured JSON via slog with request ID,
// payload size, row count, and render duration.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			reqID := r.Header.Get("X-Request-ID")
			if reqID == "" {
				reqID = newRequestID()
			}
			w.Header().Set("X-Request-ID", reqID)

			payloadSize := max(r.ContentLength, 0)
			metrics := &RequestMetrics{
				RequestID:   reqID,
				PayloadSize: payloadSize,
			}

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			ctx := context.WithValue(r.Context(), contextKey{}, metrics)
			next.ServeHTTP(rec, r.WithContext(ctx))

			logger.InfoContext(ctx, "http_request",
				slog.String("request_id", metrics.RequestID),
				slog.String("template", metrics.Template),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int64("payload_size", metrics.PayloadSize),
				slog.Int("row_count", metrics.RowCount),
				slog.Int64("render_duration_ms", metrics.RenderDuration.Milliseconds()),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		})
	}
}

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
