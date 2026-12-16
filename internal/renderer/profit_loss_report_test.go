package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runProfitLoss(t *testing.T, payload string) *ProfitLossReportJob {
	t.Helper()
	reg, err := NewDefaultRegistry("")
	if err != nil {
		t.Fatalf("NewDefaultRegistry failed: %v", err)
	}
	_, job, _, err := model.ProcessReport(strings.NewReader(payload), t.TempDir(), "", reg.Open)
	if err != nil {
		t.Fatalf("ProcessReport failed: %v", err)
	}
	var out bytes.Buffer
	if err := job.RenderTo(&out); err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected PDF, err=%v", err)
	}
	return job.(*ProfitLossReportJob)
}

// Rows come before the period fields, like the real API response, so they go through the spool path.
const plTail = `,"month":"06","year":"2025","trijaya":"false"`

func TestProfitLossSummaryAggregatesAndTotals(t *testing.T) {
	j := runProfitLoss(t, `{"template":"profit_loss_summary","profitloss":[
		{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","debet":"0","credit":"100","initialValue":"0"},
		{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","debet":"10","credit":"50","initialValue":"5"},
		{"header1":"BIAYA","header2":"UMUM","header3":"GAJI","debet":"30","credit":"0","initialValue":"0"}
	]`+plTail+`,"coa5":"all"}`)
	if len(j.rows) != 2 {
		t.Fatalf("rows = %d, want 2 after aggregation", len(j.rows))
	}
	if want := decimal.NewFromInt(145); !j.rows[0].val.Equal(want) {
		t.Fatalf("JUAL = %s, want %s", j.rows[0].val, want)
	}
	if want := decimal.NewFromInt(145); !j.sales.Equal(want) {
		t.Fatalf("sales = %s, want %s", j.sales, want)
	}
	if want := decimal.NewFromInt(115); !j.profit.Equal(want) {
		t.Fatalf("profit = %s, want %s", j.profit, want)
	}
}

func TestProfitLossDetailKeepsAccountRows(t *testing.T) {
	j := runProfitLoss(t, `{"template":"profit_loss_detail","profitloss":[
		{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"A","debet":"0","credit":"100","initialValue":"0"},
		{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"B","debet":"0","credit":"50","initialValue":"0"},
		{"header1":"BIAYA","header2":"UMUM","header3":"GAJI","nm_acc":"C","debet":"30","credit":"0","initialValue":"0"}
	]`+plTail+`,"coa5":"all"}`)
	if len(j.rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(j.rows))
	}
}

func TestProfitLossMargin(t *testing.T) {
	j := &ProfitLossReportJob{sales: decimal.NewFromInt(200)}
	if got := j.margin(decimal.NewFromInt(50), false); got != "25.00%" {
		t.Fatalf("got %q", got)
	}
	if got := j.margin(decimal.NewFromInt(-50), false); got != "(25.00)%" {
		t.Fatalf("got %q", got)
	}
	if got := j.margin(decimal.Zero, false); got != "(0.00)%" {
		t.Fatalf("summary zero: got %q", got)
	}
	j.detail = true
	if got := j.margin(decimal.Zero, false); got != "0.00%" {
		t.Fatalf("detail zero: got %q", got)
	}
	j.sales = decimal.Zero
	if got := j.margin(decimal.NewFromInt(5), false); got != "0.00%" {
		t.Fatalf("no sales: got %q", got)
	}
	if got := plAmount(decimal.Zero); got != "(0.00)" {
		t.Fatalf("zero amount: got %q", got)
	}
	if got := plAmount(decimal.RequireFromString("1234.5")); got != "1,234.50" {
		t.Fatalf("amount: got %q", got)
	}
}

func TestProfitLossEmpty(t *testing.T) {
	for _, tpl := range []string{"profit_loss_summary", "profit_loss_detail"} {
		j := runProfitLoss(t, `{"template":"`+tpl+`","profitloss":[]`+plTail+`}`)
		if len(j.rows) != 0 || j.pdf.PageCount() != 1 {
			t.Fatalf("%s: rows=%d pages=%d", tpl, len(j.rows), j.pdf.PageCount())
		}
	}
}

func TestProfitLossManyRowsPaginate(t *testing.T) {
	var rows []string
	for i := 0; i < 200; i++ {
		rows = append(rows, `{"header1":"PENJUALAN","header2":"USAHA","header3":"J","nm_acc":"Acc`+strings.Repeat("x", i%7)+`","debet":"0","credit":"1","initialValue":"0"}`)
	}
	j := runProfitLoss(t, `{"template":"profit_loss_detail","profitloss":[`+strings.Join(rows, ",")+`]`+plTail+`}`)
	if j.pdf.PageCount() < 2 {
		t.Fatalf("pages = %d, want >= 2", j.pdf.PageCount())
	}
}
