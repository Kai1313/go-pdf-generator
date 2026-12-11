package renderer

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

func runPAV(t *testing.T, payload string) (*PAVOutstandingJob, int, []byte) {
	t.Helper()
	reg, err := NewDefaultRegistry("")
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	_, job, rows, err := model.ProcessReport(strings.NewReader(payload), t.TempDir(), "", reg.Open)
	if err != nil {
		t.Fatalf("ProcessReport failed: %v", err)
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected PDF, err=%v", err)
	}
	return job.(*PAVOutstandingJob), rows, out.Bytes()
}

func TestPAVDetailTotals(t *testing.T) {
	j, rows, _ := runPAV(t, `{
		"template": "pav_outstanding_detail", "orientation": "landscape",
		"sDate": "2026-01-01", "date": "2026-01-31",
		"model": [
			{"journal_id": "BPP-1", "journal_date": "2026-01-02", "journal_type": "BPPSupplier", "from": "X",
			 "journal_id_detail": "-", "journal_date_detail": "-", "no_transaction": "1.1.1.1.1.1.1", "nm_acc": "Kas",
			 "debet": "100.50", "credit": 0, "currency_debet": "10", "currency_credit": null,
			 "transaction_id": "SH-1", "shipping_id": "SP-1", "notes": "n"},
			{"journal_id": "BPP-1", "journal_date": "2026-01-02", "journal_type": "BPPSupplier", "debet": 0, "credit": "100.50"}
		]
	}`)
	if rows != 2 {
		t.Fatalf("rows = %d, want 2", rows)
	}
	if want := decimal.RequireFromString("100.50"); !j.totals[0].Equal(want) || !j.totals[1].Equal(want) {
		t.Fatalf("totals = %v", j.totals)
	}
	if got := len(pavDetailSpec.cells(PAVRow{})); got != len(pavDetailSpec.headers) {
		t.Fatalf("detail cells %d != headers %d", got, len(pavDetailSpec.headers))
	}
}

func TestPAVSummaryTypeLabelAndTotals(t *testing.T) {
	j, _, _ := runPAV(t, `{
		"template": "pav_outstanding_summary", "sDate": "2026-01-01", "date": "2026-01-31",
		"model": [
			{"journal_id": "A", "journal_date": "2026-01-02", "journal_type": "BPPShipper", "debet": 1, "credit": 2, "currency_debet": 3, "currency_credit": 4},
			{"journal_id": "B", "journal_date": "2026-01-03", "journal_type": "BPPOther", "debet": 1, "credit": 2, "currency_debet": 3, "currency_credit": 4}
		]
	}`)
	if want := decimal.NewFromInt(2); !j.totals[0].Equal(want) {
		t.Fatalf("debet total = %s", j.totals[0])
	}
	cells := pavSummarySpec.cells(PAVRow{JournalType: "BPPShipper"})
	if cells[2] != "BPP Shipper" {
		t.Fatalf("type label = %q", cells[2])
	}
	if len(cells) != len(pavSummarySpec.headers) {
		t.Fatalf("summary cells %d != headers %d", len(cells), len(pavSummarySpec.headers))
	}
}

func TestPAVSpecsRatiosMatchColumns(t *testing.T) {
	for name, s := range map[string]pavSpec{"detail": pavDetailSpec, "summary": pavSummarySpec} {
		if len(s.ratios) != len(s.headers) || len(s.aligns) != len(s.headers) {
			t.Fatalf("%s: ratios/aligns/headers length mismatch", name)
		}
		sum := 0.0
		for _, r := range s.ratios {
			sum += r
		}
		if sum < 0.99 || sum > 1.01 {
			t.Fatalf("%s: ratios sum to %f", name, sum)
		}
	}
}

func TestPAVMultiPage(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"template":"pav_outstanding_detail","sDate":"2026-01-01","date":"2026-01-31","model":[`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"journal_id":"BPP-%d","journal_date":"2026-01-02","debet":1,"notes":"long long long long long long long long note"}`, i)
	}
	b.WriteString("]}")
	j, rows, pdf := runPAV(t, b.String())
	if rows != 300 || j.pdf.PageNo() < 2 {
		t.Fatalf("rows=%d pages=%d", rows, j.pdf.PageNo())
	}
	if !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("pdf truncated")
	}
}

func TestPAVEmpty(t *testing.T) {
	job := NewPAVOutstandingSummaryJob(pdfkit.FontConfig{})
	if err := job.InitMeta([]byte(`{"sDate":"2026-01-01","date":"2026-01-31"}`)); err != nil {
		t.Fatalf("InitMeta failed: %v", err)
	}
	if job.Filename() != "pav_outstanding_summary.pdf" {
		t.Fatalf("filename %q", job.Filename())
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid empty PDF, err=%v", err)
	}
}
