package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

type testStreamJob struct {
	meta ReportMeta
	rows []LedgerRow
}

func (j *testStreamJob) InitMeta(raw json.RawMessage) error {
	if err := json.Unmarshal(raw, &j.meta); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if err := j.meta.NormalizeAndValidate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	return nil
}

func (j *testStreamJob) DecodeRow(dec *json.Decoder) error {
	var row LedgerRow
	if err := dec.Decode(&row); err != nil {
		return err
	}
	j.rows = append(j.rows, row)
	return nil
}

func (j *testStreamJob) Filename() string        { return "test.pdf" }
func (j *testStreamJob) Disposition() string     { return "attachment" }
func (j *testStreamJob) RenderTo(io.Writer) error { return nil }

type testDocJob struct {
	raw json.RawMessage
}

func (j *testDocJob) InitDocument(raw json.RawMessage) error {
	j.raw = raw
	return nil
}
func (j *testDocJob) Filename() string        { return "doc.pdf" }
func (j *testDocJob) Disposition() string     { return "inline" }
func (j *testDocJob) RenderTo(io.Writer) error { return nil }

func openTestTemplate(name string) (TemplateSpec, error) {
	switch name {
	case "subsidiary_ledger_mu":
		return TemplateSpec{Mode: ModeStream, Stream: &testStreamJob{}}, nil
	case "invoice":
		return TemplateSpec{Mode: ModeDocument, Doc: &testDocJob{}}, nil
	default:
		return TemplateSpec{}, fmt.Errorf("%w: unknown template %q", ErrInvalidPayload, name)
	}
}

func TestProcessReportModesAndFallbacks(t *testing.T) {
	sampleRow := `{"indexs":"1","nm_acc":"KAS KANTOR","journal_date":"2026-02-01","journal_id":null,"Description":"Initial Balance","Notes":null,"Notes2":null,"transaction_id":null,"journalTransactionID":null,"debet":"0.00000000","credit":"0.00000000","debet_mu":"0.00000000","credit_mu":"0.00000000","currency_id":"IDR","currency_name":"IDR","rate":"0.00000000","no_acc4":"111.01","balance_currency":"0.00000000","balance":"13517300.00000000"}`

	cases := []struct {
		name     string
		fallback string
		body     string
	}{
		{
			name: "template_meta_data_direct",
			body: fmt.Sprintf(`{"template":"subsidiary_ledger_mu","meta":{"sDate":"2026-02-01","date":"2026-02-06","countAcc":0,"nameAcc":[],"paper":"A4"},"data":[%s]}`, sampleRow),
		},
		{
			name: "flat_data_before_meta_spooled",
			body: fmt.Sprintf(`{"data":[%s],"date":"2026-02-06","sDate":"2026-02-01","countAcc":0,"nameAcc":[],"paper":"A3","template":"subsidiary_ledger_mu"}`, sampleRow),
		},
		{
			name:     "url_template_fallback_stream",
			fallback: "subsidiary_ledger_mu",
			body:     fmt.Sprintf(`{"meta":{"sDate":"2026-02-01","date":"2026-02-06"},"data":[%s]}`, sampleRow),
		},
		{
			name: "zero_decode_php_model_alias_with_trailing_count_acc",
			body: fmt.Sprintf(`{"template":"subsidiary_ledger_mu","sDate":"2026-02-01","date":"2026-02-06","disposition":"inline","output_filename":"subsidiaryLedger.pdf","model":[%s],"countAcc":1,"nameAcc":["KAS KANTOR"],"filename":"report/reportAcc/subsidiaryledger-report"}`, sampleRow),
		},
	}

	wantBal := decimal.RequireFromString("13517300")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tpl, job, rows, err := ProcessReport(strings.NewReader(tc.body), t.TempDir(), tc.fallback, openTestTemplate)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tpl != "subsidiary_ledger_mu" || rows != 1 {
				t.Fatalf("got tpl=%q rows=%d", tpl, rows)
			}
			tj := job.(*testStreamJob)
			if len(tj.rows) != 1 || !tj.rows[0].Balance.Decimal.Equal(wantBal) || tj.rows[0].NoAcc4 != "111.01" {
				t.Fatalf("unexpected decoded rows: %+v", tj.rows)
			}
		})
	}

	// Document mode with URL fallback
	tpl, job, rows, err := ProcessReport(strings.NewReader(`{"invoice_no":"INV-1","items":[{"description":"X"}]}`), t.TempDir(), "invoice", openTestTemplate)
	if err != nil || tpl != "invoice" || rows != 1 {
		t.Fatalf("document mode failed: tpl=%q rows=%d err=%v", tpl, rows, err)
	}
	if _, ok := job.(*testDocJob); !ok {
		t.Fatalf("expected *testDocJob, got %T", job)
	}
}

func TestProcessReportValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"missing_template", `{"meta":{"sDate":"2026-02-01","date":"2026-02-06"},"data":[]}`},
		{"unknown_template", `{"template":"unknown","meta":{"sDate":"2026-02-01","date":"2026-02-06"},"data":[]}`},
		{"missing_dates", `{"template":"subsidiary_ledger_mu","meta":{"paper":"A4"},"data":[]}`},
		{"bad_paper", `{"template":"subsidiary_ledger_mu","meta":{"sDate":"2026-02-01","date":"2026-02-06","paper":"LETTER"},"data":[]}`},
		{"malformed_json", `{"template":"subsidiary_ledger_mu","meta":`},
		{"missing_data", `{"template":"subsidiary_ledger_mu","meta":{"sDate":"2026-02-01","date":"2026-02-06"}}`},
		{"trailing_garbage", `{"template":"subsidiary_ledger_mu","meta":{"sDate":"2026-02-01","date":"2026-02-06"},"data":[]} trailing`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := ProcessReport(strings.NewReader(tc.body), t.TempDir(), "", openTestTemplate)
			if !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("expected ErrInvalidPayload, got %v", err)
			}
		})
	}
}
