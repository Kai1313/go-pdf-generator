package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

func TestJournalMemorialGroupingZeroSkipAndMath(t *testing.T) {
	reg, err := NewDefaultRegistry("")
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}

	payload := `{
		"template": "journal_memorial",
		"paper": "A4",
		"orientation": "landscape",
		"disposition": "inline",
		"model": [
			{
				"journal_date": "2026-02-01",
				"no_acc4": "111.01",
				"nm_acc": "KAS KANTOR",
				"department": "Finance",
				"nm_acc5": "Cash Petty",
				"journal_id": "JV-001",
				"Description": "Zero adjustment skipped",
				"Notes": null,
				"transaction_id": "TRX-0",
				"journalTransactionID": "JTX-0",
				"debet": "0.00",
				"credit": "0.00",
				"user_record": "admin",
				"dt_record": "2026-02-01 08:00:00"
			},
			{
				"journal_date": "2026-02-01",
				"no_acc4": "111.01",
				"nm_acc": "KAS KANTOR",
				"department": "Finance",
				"nm_acc5": "Cash Petty",
				"journal_id": "JV-001",
				"Description": "Debit entry with fractional cents",
				"Notes": "Long note wrapping across lines cleanly",
				"transaction_id": "TRX-1",
				"journalTransactionID": "JTX-1",
				"debet": "1500000.50",
				"credit": "0.00",
				"user_record": "admin",
				"dt_record": "2026-02-01 09:15:30"
			},
			{
				"journal_date": "2026-02-01",
				"no_acc4": "211.01",
				"nm_acc": "HUTANG USAHA",
				"department": "Finance",
				"nm_acc5": "AP Trade",
				"journal_id": "JV-001",
				"Description": "Balancing credit",
				"Notes": "",
				"transaction_id": "TRX-1",
				"journalTransactionID": "JTX-2",
				"debet": "0.00",
				"credit": "1500000.50",
				"user_record": "admin",
				"dt_record": "2026-02-01 09:15:30"
			},
			{
				"journal_date": "2026-02-02",
				"no_acc4": "511.01",
				"nm_acc": "BIAYA OPS",
				"department": "Ops",
				"nm_acc5": "Fuel",
				"journal_id": "JV-002",
				"Description": "Fractional amount",
				"Notes": "Preserves 0,50",
				"transaction_id": "TRX-2",
				"journalTransactionID": "JTX-3",
				"debet": "0.50",
				"credit": "0.00",
				"user_record": "ops1",
				"dt_record": "2026-02-02 10:00:00"
			}
		]
	}`

	_, job, rows, err := model.ProcessReport(strings.NewReader(payload), t.TempDir(), "", reg.Open)
	if err != nil {
		t.Fatalf("ProcessReport failed: %v", err)
	}
	if rows != 4 {
		t.Fatalf("expected 4 rows decoded, got %d", rows)
	}

	jm := job.(*JournalMemorialJob)
	if !jm.groupDebet.Equal(decimal.RequireFromString("0.50")) || !jm.groupCredit.IsZero() {
		t.Fatalf("unexpected final journal group totals: debet=%s credit=%s", jm.groupDebet, jm.groupCredit)
	}
	if jm.Filename() != "journal_memorial.pdf" || jm.Disposition() != "inline" {
		t.Fatalf("unexpected metadata: file=%q disp=%q", jm.Filename(), jm.Disposition())
	}

	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil {
		t.Fatalf("RenderTo failed: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected PDF header")
	}
}

func TestJournalMemorialEmptyAndA3(t *testing.T) {
	job := NewJournalMemorialJob(pdfkit.FontConfig{})
	if err := job.InitMeta([]byte(`{"paper":"A3","sDate":"2026-02-01","date":"2026-02-06"}`)); err != nil {
		t.Fatalf("InitMeta failed: %v", err)
	}
	if job.Filename() != "journal_memorial_20260201_20260206.pdf" {
		t.Fatalf("unexpected filename: %q", job.Filename())
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid empty PDF, err=%v", err)
	}
}
