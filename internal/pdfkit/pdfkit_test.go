package pdfkit

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestFormattingAndNormalization(t *testing.T) {
	if got := FormatAccounting(decimal.RequireFromString("-1500000")); got != "(1,500,000.00)" {
		t.Fatalf("unexpected accounting negative: %q", got)
	}
	if got := FormatDecimal(decimal.RequireFromString("13517300.5")); got != "13,517,300.50" {
		t.Fatalf("unexpected decimal: %q", got)
	}
	if got := FormatDecimalEU(decimal.RequireFromString("-1500000.25")); got != "-1.500.000,25" {
		t.Fatalf("unexpected EU decimal: %q", got)
	}
	if got := FormatDate("2026-02-01 14:30:05", "02/01/2006 15:04:05"); got != "01/02/2026 14:30:05" {
		t.Fatalf("unexpected formatted datetime: %q", got)
	}
	if got := FormatDisplayDate("2026-02-01"); got != "01-Feb-2026" {
		t.Fatalf("unexpected date: %q", got)
	}
	if p, err := NormalizePaper("a3"); err != nil || p != "A3" {
		t.Fatalf("unexpected paper: %q %v", p, err)
	}
	if p, err := NormalizePaper("a1"); err != nil || p != "A1" {
		t.Fatalf("unexpected paper: %q %v", p, err)
	}
	if pdf, _, err := NewPDF("L", "A1", 10, 10, 10, 10, FontConfig{}); err != nil {
		t.Fatal(err)
	} else if w, h := pdf.GetPageSize(); w != 841 || h != 594 {
		t.Fatalf("A1 landscape = %vx%v", w, h)
	}
	if _, err := NormalizePaper("LETTER"); err == nil {
		t.Fatal("expected error for invalid paper")
	}
	if fn := SafePDFFilename("", "report/legacy-view", "fallback.pdf"); fn != "fallback.pdf" {
		t.Fatalf("expected non-.pdf alt ignored, got %q", fn)
	}
	if fn := SafePDFFilename("my report", "", "fallback.pdf"); fn != "my_report.pdf" {
		t.Fatalf("unexpected sanitized filename: %q", fn)
	}
}
