package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

func TestGLPPNVsTransactionDiffAndTotal(t *testing.T) {
	reg, err := NewDefaultRegistry("")
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	payload := `{
		"template": "gl_ppn_vs_transaction",
		"orientation": "landscape",
		"disposition": "inline",
		"month": "02",
		"year": 2026,
		"model": [
			{"transaction_id": "SI-1", "tanggal": "2026-02-01", "ppn_jurnal": "1000.50", "ppn_trans": "1000.00"},
			{"transaction_id": "SI-2", "tanggal": "2026-02-03", "ppn_jurnal": "200", "ppn_trans": 250.25}
		]
	}`
	_, job, rows, err := model.ProcessReport(strings.NewReader(payload), t.TempDir(), "", reg.Open)
	if err != nil {
		t.Fatalf("ProcessReport failed: %v", err)
	}
	if rows != 2 {
		t.Fatalf("expected 2 rows, got %d", rows)
	}
	j := job.(*GLPPNVsTransactionJob)
	// 0.50 + (-50.25): total must be the sum of all rows, not only the last row.
	if want := decimal.RequireFromString("-49.75"); !j.totalDiff.Equal(want) {
		t.Fatalf("total diff = %s, want %s", j.totalDiff, want)
	}
	if j.meta.Month != "02" || j.meta.Year != "2026" {
		t.Fatalf("unexpected period: %q/%q", j.meta.Month, j.meta.Year)
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected PDF, err=%v", err)
	}
}

func TestGLPPNVsTransactionEmpty(t *testing.T) {
	job := NewGLPPNVsTransactionJob(pdfkit.FontConfig{})
	if err := job.InitMeta([]byte(`{"month":"02","year":"2026"}`)); err != nil {
		t.Fatalf("InitMeta failed: %v", err)
	}
	if job.Filename() != "gl_ppn_vs_transaction.pdf" {
		t.Fatalf("unexpected filename %q", job.Filename())
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid empty PDF, err=%v", err)
	}
}
