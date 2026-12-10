package renderer

import (
	"bytes"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

func fd(s string) model.FlexDecimal { return model.FlexDecimal{Decimal: decimal.RequireFromString(s)} }

func newDefaultJob(t *testing.T) *SubsidiaryLedgerDefaultJob {
	t.Helper()
	j := NewSubsidiaryLedgerDefaultJob(pdfkit.FontConfig{Family: "Helvetica"})
	meta := model.ReportMeta{}
	if err := meta.NormalizeCommon(); err != nil {
		t.Fatal(err)
	}
	if err := j.OnMeta(meta); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestSubsidiaryLedgerDefaultMath(t *testing.T) {
	j := newDefaultJob(t)
	rows := []model.LedgerRow{
		{NmAcc: "A", NoAcc4: "1", Description: "Initial Balance", Balance: fd("500")},
		{NmAcc: "A", NoAcc4: "1", JournalDate: "2026-02-02", Debet: fd("100"), Credit: fd("30")},
		{NmAcc: "B", NoAcc4: "2", Description: "Initial Balance", Balance: fd("900")},
	}
	for _, r := range rows {
		if err := j.OnRow(r); err != nil {
			t.Fatal(err)
		}
	}
	// Group B has only a skipped row: balance reset to zero, no subtotal.
	if !j.runBal.IsZero() || !j.totalDebet.IsZero() {
		t.Fatalf("group B not reset: bal=%s deb=%s", j.runBal, j.totalDebet)
	}
	var out bytes.Buffer
	if err := j.RenderTo(&out); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatal("expected PDF header")
	}
}

func TestSubsidiaryLedgerDefaultKeepsSmallAmountsAndRunningBalance(t *testing.T) {
	j := newDefaultJob(t)
	for _, r := range []model.LedgerRow{
		{NmAcc: "A", NoAcc4: "1", Debet: fd("0.50")},
		{NmAcc: "A", NoAcc4: "1", Credit: fd("0.20")},
	} {
		if err := j.OnRow(r); err != nil {
			t.Fatal(err)
		}
	}
	if !j.runBal.Equal(decimal.RequireFromString("0.30")) {
		t.Fatalf("running balance = %s", j.runBal)
	}
	if got := pdfkit.FormatDecimalEU(decimal.RequireFromString("1234.5")); got != "1.234,50" {
		t.Fatalf("EU format = %s", got)
	}
}

func TestSubsidiaryLedgerDefaultPageSplit(t *testing.T) {
	j := newDefaultJob(t)
	for i := 0; i < 300; i++ {
		if err := j.OnRow(model.LedgerRow{NmAcc: "A", NoAcc4: "1", Debet: fd("1")}); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := j.RenderTo(&out); err != nil {
		t.Fatal(err)
	}
	if j.pdf.PageNo() < 2 {
		t.Fatal("expected multiple pages")
	}
}
