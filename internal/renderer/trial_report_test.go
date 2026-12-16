package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runTrial(t *testing.T, payload string) *TrialReportJob {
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
	return job.(*TrialReportJob)
}

const trialHead = `"month":"06","year":"2025","month1":"5","year1":"2025","month2":4,"year2":"2025","trijaya":"false",`

func TestTrialBalanceColumnsAndMissingMonth(t *testing.T) {
	j := runTrial(t, `{"template":"trial_balance_summary",`+trialHead+`
		"balance":[
			{"urut":3,"header1":"AKTIVA","header2":"LANCAR","header3":"KAS","Debet":"0","Credit":"0","initialValue":"100"},
			{"urut":1,"header1":"AKTIVA","header2":"LANCAR","header3":"KAS","Debet":"50","Credit":"20","initialValue":"200"},
			{"urut":3,"header1":"AKTIVA","header2":"LANCAR","header3":"BANK","Debet":"0","Credit":"0","initialValue":"7"}
		]}`)
	kas := j.g1[0].g2[0].g3[0].leaves[0]
	// Oldest month on the left; missing urut 2 stays 0; current = 50 + 200 - 20.
	want := [3]int64{100, 0, 230}
	for i, w := range want {
		if !kas.val[i].Equal(decimal.NewFromInt(w)) {
			t.Fatalf("kas[%d] = %s, want %d", i, kas.val[i], w)
		}
	}
	if len(j.g1[0].g2[0].g3) != 2 {
		t.Fatalf("g3 = %d", len(j.g1[0].g2[0].g3))
	}
}

func TestTrialProfitLossDetailAndTotalProfit(t *testing.T) {
	j := runTrial(t, `{"template":"trial_profit_loss_detail",`+trialHead+`
		"balance":[
			{"urut":1,"header1":"PENDAPATAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual A","debet":"10","credit":"110","initialValue":"5"},
			{"urut":1,"header1":"PENDAPATAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual B","debet":"0","credit":"40","initialValue":"0"}
		]}`)
	if n := len(j.g1[0].g2[0].g3[0].leaves); n != 2 {
		t.Fatalf("leaves = %d", n)
	}
	// credit - debet, no initial value.
	if want := decimal.NewFromInt(140); !j.profit[2].Equal(want) {
		t.Fatalf("profit = %s, want %s", j.profit[2], want)
	}
	if got := j.g1[0].g2[0].g3[0].leaves[0].val[2]; !got.Equal(decimal.NewFromInt(105)) {
		t.Fatalf("leaf = %s", got)
	}
}

func TestTrialEmpty(t *testing.T) {
	j := runTrial(t, `{"template":"trial_balance_detail",`+trialHead+`"balance":[]}`)
	if len(j.g1) != 0 || j.pdf.PageCount() != 1 {
		t.Fatalf("g1=%d pages=%d", len(j.g1), j.pdf.PageCount())
	}
}

func TestTrialManyRowsPaginate(t *testing.T) {
	var rows []string
	for i := 0; i < 150; i++ {
		rows = append(rows, `{"urut":1,"header1":"A","header2":"B","header3":"H`+strings.Repeat("x", i%5)+string(rune('a'+i%26))+`","Debet":"1","Credit":"0","initialValue":"0"}`)
	}
	j := runTrial(t, `{"template":"trial_balance_summary",`+trialHead+`"balance":[`+strings.Join(rows, ",")+`]}`)
	if j.pdf.PageCount() < 2 {
		t.Fatalf("pages = %d", j.pdf.PageCount())
	}
}

func TestTrialFmt(t *testing.T) {
	j := newTrialJob(struct{ Family, UTF8FontPath string }{}, trialProfitLossKind, false, [2]string{}, "")
	if got := j.fmtVal(decimal.RequireFromString("-1234567.6")); got != "-1,234,568" {
		t.Fatalf("got %q", got)
	}
	j.kind = trialBalanceKind
	if got := j.fmtVal(decimal.RequireFromString("-5.5")); got != "(5.50)" {
		t.Fatalf("got %q", got)
	}
}
