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

func runSales(t *testing.T, payload string) (*SalesReportJob, int) {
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
	return job.(*SalesReportJob), rows
}

func TestSalesDetailTotalsAndProduct(t *testing.T) {
	j, rows := runSales(t, `{
		"template": "sales_report_detail", "orientation": "landscape", "paper": "A3",
		"sDate": "2026-01-01", "date": "2026-01-31", "format_name": "variety_name inventory_name power",
		"model": [
			{"shipping_id": "SH-1", "date": "2026-01-02", "variety_name": "V", "inventory_name": "Item", "power": "9W",
			 "qty": "2", "Nominal": 1000, "discNominal": "10.50", "sub_total": "1989.50", "Grandtotal": 5000},
			{"shipping_id": "SH-1", "date": "2026-01-02", "discNominal": 1, "sub_total": 2, "Grandtotal": 5000}
		]
	}`)
	if rows != 2 {
		t.Fatalf("rows = %d", rows)
	}
	if want := decimal.RequireFromString("11.50"); !j.totals[18].Equal(want) {
		t.Fatalf("discNominal total = %s", j.totals[18])
	}
	if _, ok := j.totals[23]; ok {
		t.Fatal("Grandtotal must not be summed in detail: repeats per line")
	}
	if got := j.productLabel(SalesRow{VarietyName: "V", InventoryName: "Item", Power: "9W"}); got != "V Item 9W" {
		t.Fatalf("product label = %q", got)
	}
}

func TestSalesSummaryTotals(t *testing.T) {
	j, _ := runSales(t, `{
		"template": "sales_report_summary", "sDate": "2026-01-01", "date": "2026-01-31",
		"model": [
			{"invoice_id": "I1", "Grandtotal": 100, "vat": 10, "grandtotalVAT": 110},
			{"invoice_id": "I2", "Grandtotal": 200, "vat": 20, "grandtotalVAT": 220}
		]
	}`)
	if want := decimal.NewFromInt(330); !j.totals[17].Equal(want) {
		t.Fatalf("grandtotalVAT total = %s", j.totals[17])
	}
	if want := decimal.NewFromInt(300); !j.totals[15].Equal(want) {
		t.Fatalf("grandtotal total = %s", j.totals[15])
	}
}

func TestSalesSpecsConsistent(t *testing.T) {
	for name, s := range map[string]salesSpec{"detail": salesDetailSpec, "summary": salesSummarySpec} {
		if len(s.ratios) != len(s.headers) || len(s.aligns) != len(s.headers) {
			t.Fatalf("%s: ratios/aligns/headers length mismatch", name)
		}
		if got := len(s.cells(SalesRow{}, 1, "")); got != len(s.headers) {
			t.Fatalf("%s: cells %d != headers %d", name, got, len(s.headers))
		}
		sum := 0.0
		for _, r := range s.ratios {
			sum += r
		}
		if sum < 0.99 || sum > 1.01 {
			t.Fatalf("%s: ratios sum to %f", name, sum)
		}
		for _, c := range s.totalCols {
			j := newSalesJob(s, pdfkit.FontConfig{})
			_ = j.rawAmount(SalesRow{}, c) // must not panic
			if c < 1 || c >= len(s.headers) {
				t.Fatalf("%s: total col %d out of range", name, c)
			}
		}
	}
}

func TestSalesMultiPage(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"template":"sales_report_summary","sDate":"2026-01-01","date":"2026-01-31","model":[`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"invoice_id":"INV-%d","date":"2026-01-02","nm_acc6":"Long customer name long customer name","Grandtotal":1}`, i)
	}
	b.WriteString("]}")
	j, rows := runSales(t, b.String())
	if rows != 300 || j.pdf.PageNo() < 2 {
		t.Fatalf("rows=%d pages=%d", rows, j.pdf.PageNo())
	}
}

func TestSalesEmpty(t *testing.T) {
	job := NewSalesReportDetailJob(pdfkit.FontConfig{})
	if err := job.InitMeta([]byte(`{"sDate":"2026-01-01","date":"2026-01-31"}`)); err != nil {
		t.Fatalf("InitMeta failed: %v", err)
	}
	if job.Filename() != "sales_report_detail.pdf" {
		t.Fatalf("filename %q", job.Filename())
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected valid empty PDF, err=%v", err)
	}
}
