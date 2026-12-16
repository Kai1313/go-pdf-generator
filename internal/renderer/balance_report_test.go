package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runBalance(t *testing.T, payload string) *BalanceReportJob {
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
	return job.(*BalanceReportJob)
}

// Rows come before the period fields, like the real API response, so they go through the spool path.
const balTail = `,"month":"06","year":"2025","trijaya":"false","company":{"company_name":"PT X"},"format_neraca":"vertical"}`

const balRows = `"balance":[
	{"header1":"AKTIVA","header2":"LANCAR","header3":"KAS","nm_acc":"K1","Debet":"100","Credit":"0","initialValue":"0"},
	{"header1":"AKTIVA","header2":"LANCAR","header3":"KAS","nm_acc":"K2","Debet":"50","Credit":"10","initialValue":"0"},
	{"header1":"AKTIVA","header2":"TETAP","header3":"TANAH","nm_acc":"T1","Debet":"200","Credit":"0","initialValue":"0"},
	{"header1":"PASIVA","header2":"HUTANG","header3":"HUTANG USAHA","nm_acc":"H1","Debet":"0","Credit":"340","initialValue":"0"}
]`

func TestAllBalanceTemplatesRender(t *testing.T) {
	for _, n := range []string{
		"balance_summary_vertical", "balance_summary_horizontal", "balance_detail_vertical", "balance_detail_horizontal",
		"initial_balance_summary_vertical", "initial_balance_summary_horizontal", "initial_balance_detail_vertical", "initial_balance_detail_horizontal",
	} {
		runBalance(t, `{"template":"`+n+`",`+balRows+balTail)
	}
}

func TestBalanceSummaryTreeMergesHeader3(t *testing.T) {
	j := runBalance(t, `{"template":"balance_summary_vertical",`+balRows+balTail)
	s := j.build()
	if s.ltot != "340.00" || s.rtot != "340.00" {
		t.Fatalf("totals = %q / %q, want 340.00 both", s.ltot, s.rtot)
	}
	// title + (LANCAR head, KAS item, total) + (TETAP head, TANAH, total) + 2 spacers
	if got := len(s.left); got != 9 {
		t.Fatalf("left lines = %d, want 9", got)
	}
}

func TestLegacyDetailSplitsColumnsByHeader1(t *testing.T) {
	j := runBalance(t, `{"template":"balance_detail_horizontal",`+balRows+balTail)
	s := j.build()
	if s.lname != "AKTIVA" || s.ltot != "340.00" {
		t.Fatalf("left box = %q %q", s.lname, s.ltot)
	}
	if s.rname != "PASIVA" || s.rtot != "340.00" {
		t.Fatalf("right box = %q %q", s.rname, s.rtot)
	}
	if s.right[0].label != "PASIVA" {
		t.Fatalf("right column starts with %q", s.right[0].label)
	}
}

func TestInitialSummaryVerticalTotals(t *testing.T) {
	j := runBalance(t, `{"template":"initial_balance_summary_vertical",`+balRows+balTail)
	s := j.build()
	var got []string
	for _, l := range s.left {
		if l.fill {
			got = append(got, l.label+"="+l.amt)
		}
	}
	// Total AKTIVA is printed when the header1 changes; the closing total uses the same fill.
	if len(got) != 2 || got[0] != "Total AKTIVA=340.00" || got[1] != "Total PASIVA=(340.00)" {
		t.Fatalf("filled totals = %v", got)
	}
}

func TestBalanceFormats(t *testing.T) {
	zero := decimal.Zero
	if balGE0(zero) != "0.00" || balGT0(zero) != "(0.00)" {
		t.Fatalf("zero: %q %q", balGE0(zero), balGT0(zero))
	}
	if balNegGT0(decimal.NewFromInt(5)) != "(5.00)" || balNegGT0(decimal.NewFromInt(-5)) != "5.00" {
		t.Fatal("balNegGT0")
	}
}

func TestBalanceEmpty(t *testing.T) {
	runBalance(t, `{"template":"balance_detail_vertical","balance":[]`+balTail)
}
