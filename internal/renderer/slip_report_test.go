package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runSlip(t *testing.T, payload string) (*SlipReportJob, int, []byte) {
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
	return job.(*SlipReportJob), rows, out.Bytes()
}

func TestSlipRunningBalanceAndSwap(t *testing.T) {
	j, rows, _ := runSlip(t, `{
		"template": "slip_report", "orientation": "landscape", "sDate": "2026-01-01", "date": "2026-01-31",
		"model": [
			{"slip_id": "S1", "journal_date": "2026-01-02", "journal_id": "J1", "no_acc3": "1", "no_acc4": "2", "no_acc5": "3",
			 "currency_debet": "10", "currency_credit": "40", "balance": "100"},
			{"slip_id": "S1", "journal_date": "2026-01-03", "journal_id": "J2", "currency_debet": "5", "currency_credit": null, "balance": "100"}
		]
	}`)
	if rows != 2 {
		t.Fatalf("rows = %d", rows)
	}
	// 100 - 10 + 40 - 5 + 0
	if want := decimal.NewFromInt(125); !j.running.Equal(want) {
		t.Fatalf("running = %s, want %s", j.running, want)
	}
	// Debet column = currency_credit, Kredit column = currency_debet.
	if !j.totalDebet.Equal(decimal.NewFromInt(40)) || !j.totalKredi.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("totals = %s / %s", j.totalDebet, j.totalKredi)
	}
}

func TestSlipBreaksPerSlip(t *testing.T) {
	j, _, _ := runSlip(t, `{
		"template": "slip_report", "sDate": "2026-01-01", "date": "2026-01-31",
		"model": [
			{"slip_id": "S1", "journal_date": "2026-01-02", "currency_debet": 1, "currency_credit": 0, "balance": 50},
			{"slip_id": "S2", "journal_date": "2026-01-02", "currency_debet": 0, "currency_credit": 7, "balance": 20}
		]
	}`)
	if got := j.pdf.PageCount(); got != 2 {
		t.Fatalf("pages = %d, want 2", got)
	}
	// Balance restarts from the second slip's opening balance.
	if !j.running.Equal(decimal.NewFromInt(27)) || !j.opening.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("running = %s opening = %s", j.running, j.opening)
	}
}

func TestSlipTopLevelSlipArray(t *testing.T) {
	_, rows, _ := runSlip(t, `{
		"template": "slip_report", "sDate": "2026-01-01", "date": "2026-01-31",
		"slip": [{"slip_id": "S1"}],
		"model": [{"slip_id": "S1", "journal_date": "2026-01-02", "currency_debet": 1, "currency_credit": 0, "balance": 50}]
	}`)
	if rows != 1 {
		t.Fatalf("rows = %d", rows)
	}
}

func TestSlipEmptyAndSignature(t *testing.T) {
	j, rows, _ := runSlip(t, `{"template": "slip_report", "sDate": "2026-01-01", "date": "2026-01-31", "model": []}`)
	if rows != 0 || j.pdf.PageCount() != 1 {
		t.Fatalf("rows=%d pages=%d", rows, j.pdf.PageCount())
	}
	runSlip(t, `{
		"template": "slip_report", "sDate": "2026-01-01", "date": "2026-01-31",
		"default_print": "true", "nama": ["A", "B", "C", "D"], "jabatan": ["w", "x", "y", "z"],
		"model": [{"slip_id": "S1", "journal_date": "2026-01-02", "currency_debet": 1, "balance": 5}]
	}`)
}
