package renderer

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

func TestRegistryOpenAndListWithJSONTemplates(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "dept_ledger.json"), []byte(`{
		"name": "dept_ledger",
		"title": "Department Ledger",
		"columns": [
			{ "key": "date", "header": "Date", "width_pct": 20, "align": "C", "format": "date" },
			{ "key": "amount", "header": "Amount", "width_pct": 80, "align": "R", "format": "decimal", "total": true }
		]
	}`), 0o600)

	reg, err := NewDefaultRegistry(dir)
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	for _, name := range []string{"subsidiary_ledger", "subsidiary_ledger_default", "journal_memorial", "invoice", "dept_ledger"} {
		if _, err := reg.Open(name); err != nil {
			t.Fatalf("expected template %q: %v", name, err)
		}
	}
	if _, err := reg.Open("does_not_exist"); !errors.Is(err, model.ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload for unknown template, got %v", err)
	}
	list := reg.List()
	if len(list) != 10 {
		t.Fatalf("expected 10 templates listed, got %+v", list)
	}
}

func TestInvalidJSONTemplateFailsAtStartup(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"name":"bad","columns":[]}`), 0o600)
	if _, err := NewDefaultRegistry(dir); err == nil {
		t.Fatal("expected error for JSON template with empty columns")
	}
}

func makeTinyPNGDataURI() string {
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.Set(0, 0, color.RGBA{R: 20, G: 120, B: 60, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestSubsidiaryLedgerMURendererA4A3LogoAndMath(t *testing.T) {
	for _, paper := range []string{"A4", "A3"} {
		t.Run(paper, func(t *testing.T) {
			job := NewSubsidiaryLedgerJob(pdfkit.FontConfig{Family: "Helvetica"})
			meta := model.ReportMeta{
				SDate: "2026-02-01",
				Date:  "2026-02-06",
				Paper: paper,
				Logo:  makeTinyPNGDataURI(),
			}
			if err := meta.NormalizeAndValidate(); err != nil {
				t.Fatalf("NormalizeAndValidate failed: %v", err)
			}
			if err := job.OnMeta(meta); err != nil {
				t.Fatalf("OnMeta failed: %v", err)
			}

			rows := []model.LedgerRow{
				{
					NmAcc:           "KAS KANTOR",
					NoAcc4:          "111.01",
					JournalDate:     "2026-02-01",
					Description:     "Initial Balance",
					CurrencyName:    "IDR",
					BalanceCurrency: model.FlexDecimal{Decimal: decimal.Zero},
					Balance:         model.FlexDecimal{Decimal: decimal.RequireFromString("13517300")},
				},
				{
					NmAcc:                "KAS KANTOR",
					NoAcc4:               "111.01",
					JournalDate:          "2026-02-02",
					JournalID:            "JV-2602-001",
					Description:          "Very long operational expense narrative wrapping cleanly across columns without overlapping borders",
					Notes:                "Reimburse petty cash",
					TransactionID:        "TRX-10",
					JournalTransactionID: "JTX-10",
					CurrencyName:         "IDR",
					Rate:                 model.FlexDecimal{Decimal: decimal.RequireFromString("1")},
					Debet:                model.FlexDecimal{Decimal: decimal.RequireFromString("100000")},
					Credit:               model.FlexDecimal{Decimal: decimal.RequireFromString("250000")},
				},
				{
					NmAcc:           "KAS MARKETING",
					NoAcc4:          "111.02",
					JournalDate:     "2026-02-01",
					Description:     "Initial Balance",
					CurrencyName:    "USD",
					BalanceCurrency: model.FlexDecimal{Decimal: decimal.RequireFromString("-100")},
					Balance:         model.FlexDecimal{Decimal: decimal.RequireFromString("-1500000")},
				},
			}

			for _, r := range rows {
				if err := job.OnRow(r); err != nil {
					t.Fatalf("OnRow failed: %v", err)
				}
			}
			if !job.runBalMu.Equal(decimal.RequireFromString("-100")) {
				t.Fatalf("unexpected last group MU balance: %s", job.runBalMu)
			}
			if !job.runBalIDR.Equal(decimal.RequireFromString("-1500000")) {
				t.Fatalf("unexpected last group IDR balance: %s", job.runBalIDR)
			}

			var out bytes.Buffer
			if err := job.RenderTo(&out); err != nil {
				t.Fatalf("RenderTo failed: %v", err)
			}
			if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
				t.Fatalf("expected PDF header")
			}
		})
	}
}

func TestJSONTableAndInvoiceTemplates(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "dept_ledger.json"), []byte(`{
		"name": "dept_ledger",
		"title": "Department Ledger",
		"paper": "A4",
		"orientation": "landscape",
		"group_by": "department",
		"grand_total": true,
		"columns": [
			{ "key": "date", "header": "Date", "width_pct": 14, "align": "C", "format": "date" },
			{ "key": "department", "header": "Department", "width_pct": 18, "align": "L", "format": "text" },
			{ "key": "description", "header": "Description", "width_pct": 38, "align": "L", "format": "text" },
			{ "key": "debit", "header": "Debit", "width_pct": 15, "align": "R", "format": "decimal", "total": true },
			{ "key": "credit", "header": "Credit", "width_pct": 15, "align": "R", "format": "accounting", "total": true }
		]
	}`), 0o600)

	reg, err := NewDefaultRegistry(dir)
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}

	// Declarative JSON table (dept_ledger)
	tablePayload := `{
		"template": "dept_ledger",
		"meta": { "sDate": "2026-02-01", "date": "2026-02-06", "printed_by": "qa" },
		"data": [
			{ "date": "2026-02-01", "department": "Finance", "description": "Petty cash replenishment", "debit": "500000", "credit": "0" },
			{ "date": "2026-02-02", "department": "Operations", "description": "Fuel voucher", "debit": "0", "credit": "-125000" }
		]
	}`
	_, job, rows, err := model.ProcessReport(strings.NewReader(tablePayload), t.TempDir(), "", reg.Open)
	if err != nil || rows != 2 {
		t.Fatalf("dept_ledger ProcessReport failed: rows=%d err=%v", rows, err)
	}
	var pdfBuf bytes.Buffer
	if err := job.RenderTo(&pdfBuf); err != nil || !bytes.HasPrefix(pdfBuf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("dept_ledger RenderTo failed: %v", err)
	}

	// Compiled document (invoice)
	invPayload := `{
		"invoice_no": "INV-2026-001",
		"issue_date": "2026-02-01",
		"due_date": "2026-02-15",
		"currency": "IDR",
		"disposition": "inline",
		"company": { "name": "PT Example", "address": "Jakarta" },
		"customer": { "name": "PT Client", "address": "Surabaya", "email": "ap@client.test" },
		"items": [
			{ "description": "Annual platform support & PDF engine hosting", "qty": "2", "unit_price": "1500000" }
		],
		"tax_rate": "11",
		"notes": "Payment within 14 days."
	}`
	_, invJob, _, err := model.ProcessReport(strings.NewReader(invPayload), t.TempDir(), "invoice", reg.Open)
	if err != nil {
		t.Fatalf("invoice ProcessReport failed: %v", err)
	}
	pdfBuf.Reset()
	if err := invJob.RenderTo(&pdfBuf); err != nil || !bytes.HasPrefix(pdfBuf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("invoice RenderTo failed: %v", err)
	}
	if invJob.Disposition() != "inline" || invJob.Filename() != "invoice_INV-2026-001.pdf" {
		t.Fatalf("unexpected invoice metadata: disp=%q file=%q", invJob.Disposition(), invJob.Filename())
	}
}

func TestEmptyLedgerProducesValidPDF(t *testing.T) {
	job := NewSubsidiaryLedgerJob(pdfkit.FontConfig{})
	meta := model.ReportMeta{SDate: "2026-02-01", Date: "2026-02-06"}
	_ = meta.NormalizeAndValidate()
	if err := job.OnMeta(meta); err != nil {
		t.Fatalf("OnMeta failed: %v", err)
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil {
		t.Fatalf("RenderTo failed: %v", err)
	}
	if !strings.HasPrefix(out.String(), "%PDF-") {
		t.Fatal("expected valid PDF for empty data")
	}
}

func TestCP1252AndReplacementRuneDoNotPanic(t *testing.T) {
	job := NewSubsidiaryLedgerJob(pdfkit.FontConfig{Family: "Helvetica"})
	meta := model.ReportMeta{SDate: "2026-02-01", Date: "2026-02-06", Paper: "A4"}
	_ = meta.NormalizeAndValidate()
	if err := job.OnMeta(meta); err != nil {
		t.Fatalf("OnMeta failed: %v", err)
	}

	row := model.LedgerRow{
		NmAcc:        "KAS KANTOR",
		NoAcc4:       "111.01",
		JournalDate:  "2026-02-01",
		Description:  "Pembayaran – “Vendor” café\u00a0Jakarta \ufffd Rp 100",
		Notes:        "Catatan — multi-byte & replacement \ufffd check",
		CurrencyName: "IDR",
		Balance:      model.FlexDecimal{Decimal: decimal.RequireFromString("1000")},
	}
	if err := job.OnRow(row); err != nil {
		t.Fatalf("OnRow failed: %v", err)
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil {
		t.Fatalf("RenderTo failed: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatal("expected valid PDF")
	}
}

func buildSyntheticLedgerJSON(rows int) []byte {
	var buf bytes.Buffer
	buf.WriteString(`{"template":"subsidiary_ledger","meta":{"sDate":"2026-01-01","date":"2026-03-31","countAcc":0,"nameAcc":[],"paper":"A4"},"data":[`)
	for i := 0; i < rows; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		accIdx := (i / 250) + 1
		if i%250 == 0 {
			fmt.Fprintf(&buf,
				`{"indexs":"1","nm_acc":"ACCOUNT %03d","journal_date":"2026-01-01","journal_id":null,"Description":"Initial Balance","Notes":null,"transaction_id":null,"journalTransactionID":null,"debet":"0","credit":"0","debet_mu":"0","credit_mu":"0","currency_name":"IDR","rate":"0","no_acc4":"111.%02d","balance_currency":"0","balance":"1000000.00"}`,
				accIdx, accIdx,
			)
			continue
		}
		fmt.Fprintf(&buf,
			`{"indexs":"%d","nm_acc":"ACCOUNT %03d","journal_date":"2026-01-%02d","journal_id":"JV-%06d","Description":"Journal entry %d","Notes":"Detail %d","transaction_id":"T-%d","journalTransactionID":"JT-%d","debet":"125000.50","credit":"0.00","debet_mu":"0.00","credit_mu":"0.00","currency_name":"IDR","rate":"1.00","no_acc4":"111.%02d","balance_currency":"0","balance":"0"}`,
			(i%250)+1, accIdx, (i%28)+1, i, i, i, i, i, accIdx,
		)
	}
	buf.WriteString(`]}`)
	return buf.Bytes()
}

func BenchmarkStreamAndRender50kRows(b *testing.B) {
	benchmarkStreamAndRender(b, 50000)
}

func BenchmarkStreamAndRender100kRows(b *testing.B) {
	benchmarkStreamAndRender(b, 100000)
}

func benchmarkStreamAndRender(b *testing.B, rowCount int) {
	payload := buildSyntheticLedgerJSON(rowCount)
	reg, err := NewDefaultRegistry("")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, job, count, err := model.ProcessReport(bytes.NewReader(payload), "", "", reg.Open)
		if err != nil {
			b.Fatalf("ProcessReport failed: %v", err)
		}
		if count != rowCount {
			b.Fatalf("expected %d rows, got %d", rowCount, count)
		}
		if err := job.RenderTo(io.Discard); err != nil {
			b.Fatalf("RenderTo failed: %v", err)
		}
	}
}
