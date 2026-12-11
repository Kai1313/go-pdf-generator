package handler

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Kai1313/go-pdf-generator/internal/middleware"
	"github.com/Kai1313/go-pdf-generator/internal/renderer"
)

func TestReportsAndTemplatesEndpoints(t *testing.T) {
	sem := middleware.NewSemaphore(1)
	reg, err := renderer.NewDefaultRegistry(t.TempDir())
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	auth := middleware.APIKeyAuth("secret")
	reportHandler := auth(
		sem.Limit(
			middleware.DecompressAndLimitBytes(8192)(
				Reports(t.TempDir(), reg.Open),
			),
		),
	)

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/templates", auth(Templates(reg)))
	mux.Handle("POST /api/v1/reports", reportHandler)
	mux.Handle("POST /api/v1/reports/{template}", reportHandler)

	// 1. GET /api/v1/templates
	req := httptest.NewRequest(http.MethodGet, "/api/v1/templates", nil)
	req.Header.Set("X-API-Key", "secret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on templates, got %d", rec.Code)
	}
	var tplList struct {
		Templates []renderer.TemplateInfo `json:"templates"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&tplList); err != nil || len(tplList.Templates) < 2 {
		t.Fatalf("unexpected templates response: %+v err=%v", tplList, err)
	}

	// 2. POST /api/v1/reports (gzip + model alias + inline)
	payload := `{"template":"subsidiary_ledger_mu","model":[{"indexs":"1","nm_acc":"KAS KANTOR","journal_date":"2026-02-01","journal_id":null,"Description":"Initial Balance","Notes":null,"transaction_id":null,"journalTransactionID":null,"debet":"0.00","credit":"0.00","debet_mu":"0.00","credit_mu":"0.00","currency_name":"IDR","rate":"0.00","no_acc4":"111.01","balance_currency":"0.00","balance":"13517300.00"}],"sDate":"2026-02-01","date":"2026-02-06","countAcc":0,"nameAcc":[],"paper":"A4","disposition":"inline","output_filename":"subsidiaryLedger.pdf","filename":"report/reportAcc/subsidiaryledger-report"}`
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	_, _ = gz.Write([]byte(payload))
	_ = gz.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewReader(gzBuf.Bytes()))
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Content-Encoding", "gzip")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected 200 PDF, got %d %q", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `inline; filename="subsidiaryLedger.pdf"` {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}

	// 3. POST /api/v1/reports/{template} URL fallback with invoice DocumentJob
	invBody := `{"invoice_no":"INV-99","company":{"name":"PT A"},"customer":{"name":"PT B"},"items":[{"description":"Item","qty":"1","unit_price":"50000"}]}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports/invoice", strings.NewReader(invBody))
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected 200 PDF via URL template fallback, got %d %q", rec.Code, rec.Body.String())
	}

	// 4. POST /api/v1/reports/journal_memorial URL fallback
	jmBody := `{"model":[{"journal_date":"2026-02-01","no_acc4":"111.01","nm_acc":"KAS","journal_id":"JV-1","Description":"Test","debet":"1000","credit":"0"}],"disposition":"inline"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports/journal_memorial", strings.NewReader(jmBody))
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected 200 PDF for journal_memorial, got %d %q", rec.Code, rec.Body.String())
	}

	// 5. Unknown template -> 400
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", strings.NewReader(`{"template":"nonexistent","meta":{},"data":[]}`))
	req.Header.Set("X-API-Key", "secret")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown template, got %d", rec.Code)
	}
}
