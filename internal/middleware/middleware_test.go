package middleware

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestAPIKeyAuth(t *testing.T) {
	h := APIKeyAuth("top-secret")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key: expected 401, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("X-API-Key", "wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key: expected 401, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("X-API-Key", "top-secret")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid key: expected 200, got %d", rec.Code)
	}

	// Empty configured key must never allow access.
	closed := APIKeyAuth("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec = httptest.NewRecorder()
	closed.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty configured key: expected 401, got %d", rec.Code)
	}
}

func TestSemaphoreLimit(t *testing.T) {
	sem := NewSemaphore(1)
	entered := make(chan struct{})
	release := make(chan struct{})

	h := sem.Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(http.StatusOK)
	}))

	var wg sync.WaitGroup
	wg.Add(1)
	rec1 := httptest.NewRecorder()
	go func() {
		defer wg.Done()
		h.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/", nil))
	}()

	<-entered
	if sem.Active() != 1 {
		t.Fatalf("expected active=1, got %d", sem.Active())
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when full, got %d", rec2.Code)
	}

	close(release)
	wg.Wait()
	if rec1.Code != http.StatusOK || sem.Active() != 0 {
		t.Fatalf("expected slot released: code=%d active=%d", rec1.Code, sem.Active())
	}
}

func TestDecompressAndLimitBytes(t *testing.T) {
	var bodyBuf bytes.Buffer
	gz := gzip.NewWriter(&bodyBuf)
	_, _ = gz.Write([]byte(`{"hello":"world"}`))
	_ = gz.Close()

	h := DecompressAndLimitBytes(64)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			if errors.Is(err, ErrPayloadTooLarge) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(b)
	}))

	// Valid gzip within limit
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bodyBuf.Bytes()))
	req.Header.Set("Content-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"hello":"world"}` {
		t.Fatalf("expected decoded body, got %d %q", rec.Code, rec.Body.String())
	}

	// Gzip zip-bomb (small compressed payload expanding past 64 bytes)
	var big bytes.Buffer
	gzBig := gzip.NewWriter(&big)
	_, _ = gzBig.Write([]byte(strings.Repeat("a", 200)))
	_ = gzBig.Close()

	req = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(big.Bytes()))
	req.Header.Set("Content-Encoding", "gzip")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for decompressed limit, got %d", rec.Code)
	}

	// Uncompressed payload exceeding 64 bytes
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("b", 100)))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for raw body limit, got %d", rec.Code)
	}

	// Corrupt gzip header
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not-gzip"))
	req.Header.Set("Content-Encoding", "gzip")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad gzip, got %d", rec.Code)
	}
}

func TestRecoverMiddleware(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	h := RequestLogger(logger)(Recover(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "internal server error") {
		t.Fatalf("expected JSON error body, got %q", rec.Body.String())
	}
	var firstLine map[string]any
	first, _, _ := strings.Cut(buf.String(), "\n")
	if err := json.Unmarshal([]byte(first), &firstLine); err != nil {
		t.Fatalf("expected JSON panic log, got %q: %v", buf.String(), err)
	}
	if firstLine["msg"] != "panic_recovered" {
		t.Fatalf("expected panic_recovered log entry, got %v", firstLine)
	}
}
