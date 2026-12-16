package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runSlipCash(t *testing.T, payload string) (*SlipCashReportJob, int) {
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
	return job.(*SlipCashReportJob), rows
}

func TestSlipCashRunningBalanceAcrossDays(t *testing.T) {
	j, rows := runSlipCash(t, `{
		"template": "slip_cash_report", "orientation": "landscape", "sDate": "2026-01-01", "date": "2026-01-31",
		"slip": "Kas Kecil",
		"model": [
			{"journal_date": "2026-01-02", "journal_id": "J1", "no_acc3": "1", "no_acc4": "2", "no_acc5": "3",
			 "debet": "10", "credit": "40", "balance": "100"},
			{"journal_date": "2026-01-03", "journal_id": "J2", "debet": "5", "credit": null, "balance": "100"}
		]
	}`)
	if rows != 2 {
		t.Fatalf("rows = %d", rows)
	}
	// 100 - 10 + 40 - 5 + 0
	if want := decimal.NewFromInt(125); !j.running.Equal(want) {
		t.Fatalf("running = %s, want %s", j.running, want)
	}
	// Debet column = credit, Kredit column = debet.
	if !j.totalDebet.Equal(decimal.NewFromInt(40)) || !j.totalKredi.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("totals = %s / %s", j.totalDebet, j.totalKredi)
	}
	// Day 2 subtotal restarts from zero.
	if !j.dayDebet.IsZero() || !j.dayKredi.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("day totals = %s / %s", j.dayDebet, j.dayKredi)
	}
	if j.slipName() != "Kas Kecil" {
		t.Fatalf("slip = %q", j.slipName())
	}
}

func TestSlipCashPlaceholderRowSkipped(t *testing.T) {
	j, rows := runSlipCash(t, `{
		"template": "slip_cash_report", "sDate": "2026-01-01", "date": "2026-01-31",
		"model": [{"journal_date": 0, "debet": 0, "credit": 0, "balance": 70}]
	}`)
	if rows != 1 || !j.totalDebet.IsZero() || !j.totalKredi.IsZero() || !j.opening.Equal(decimal.NewFromInt(70)) {
		t.Fatalf("rows=%d totals=%s/%s opening=%s", rows, j.totalDebet, j.totalKredi, j.opening)
	}
}

func TestSlipCashEmpty(t *testing.T) {
	j, rows := runSlipCash(t, `{"template": "slip_cash_report", "sDate": "2026-01-01", "date": "2026-01-31", "model": []}`)
	if rows != 0 || j.pdf.PageCount() != 1 {
		t.Fatalf("rows=%d pages=%d", rows, j.pdf.PageCount())
	}
}

func TestSlipCashDayMovesWholeToNextPage(t *testing.T) {
	var rows []string
	// Day 1 nearly fills page 1; day 2 (30 rows) would straddle, so it must start on page 2.
	for i := 0; i < 40; i++ {
		rows = append(rows, `{"journal_date": "2026-01-02", "journal_id": "J", "debet": "1", "credit": "0", "balance": "0"}`)
	}
	for i := 0; i < 30; i++ {
		rows = append(rows, `{"journal_date": "2026-01-03", "journal_id": "J", "debet": "1", "credit": "0", "balance": "0"}`)
	}
	j, _ := runSlipCash(t, `{"template": "slip_cash_report", "orientation": "landscape", "sDate": "2026-01-01", "date": "2026-01-31", "model": [`+strings.Join(rows, ",")+`]}`)
	if j.pdf.PageCount() != 2 {
		t.Fatalf("pages = %d, want 2", j.pdf.PageCount())
	}
}
