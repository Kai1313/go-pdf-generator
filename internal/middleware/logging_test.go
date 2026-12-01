package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestLoggerEmitsStructuredFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	h := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := MetricsFromContext(r.Context())
		if m == nil || m.RequestID == "" {
			t.Fatal("expected RequestMetrics with non-empty RequestID in context")
		}
		m.PayloadSize = 1024
		m.RowCount = 42
		m.RenderDuration = 15 * time.Millisecond
		w.WriteHeader(http.StatusCreated)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports/subsidiary-ledger", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID response header")
	}

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("expected valid JSON log line, got %q: %v", buf.String(), err)
	}
	for _, key := range []string{"request_id", "payload_size", "row_count", "render_duration_ms"} {
		if _, ok := entry[key]; !ok {
			t.Fatalf("missing log field %q in %v", key, entry)
		}
	}
	if entry["row_count"] != float64(42) || entry["payload_size"] != float64(1024) || entry["render_duration_ms"] != float64(15) {
		t.Fatalf("unexpected metric values: %v", entry)
	}
}
