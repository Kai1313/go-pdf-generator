package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runAnnualBalance(t *testing.T, payload string) *AnnualBalanceJob {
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
	return job.(*AnnualBalanceJob)
}

const annualBalanceHead = `"year":"2025","trijaya":"false","paper":"A4","orientation":"landscape",`

func TestAnnualBalanceSummaryOverwritesAndMapsMonths(t *testing.T) {
	j := runAnnualBalance(t, `{"template":"annual_balance_summary",`+annualBalanceHead+`
		"balance":[
			{"urut":12,"header1":"AKTIVA","header3":"KAS","Debet":"10","Credit":"4","initialValue":"100"},
			{"urut":12,"header1":"AKTIVA","header3":"KAS","Debet":"1","Credit":"0","initialValue":"0"},
			{"urut":1,"header1":"AKTIVA","header3":"KAS","Debet":"5","Credit":"0","initialValue":"0"},
			{"urut":0,"header1":"AKTIVA","header3":"KAS","Debet":"9","Credit":"0","initialValue":"0"}
		]}`)
	g3 := j.g1[0].g3[0]
	// urut 12 is January and the last row wins; urut 1 is December; urut 0 is ignored.
	if !g3.val[0].Equal(decimal.NewFromInt(1)) || !g3.val[11].Equal(decimal.NewFromInt(5)) {
		t.Fatalf("val = %v", g3.val)
	}
}

func TestAnnualBalanceDetailSumsHeader3(t *testing.T) {
	j := runAnnualBalance(t, `{"template":"annual_balance_detail",`+annualBalanceHead+`
		"balance":[
			{"urut":1,"header1":"PASIVA","header3":"HUTANG","nm_acc":"A","Debet":"0","Credit":"30","initialValue":"0"},
			{"urut":1,"header1":"PASIVA","header3":"HUTANG","nm_acc":"B","Debet":"0","Credit":"20","initialValue":"0"}
		]}`)
	g3 := j.g1[0].g3[0]
	if len(g3.leaves) != 2 || !g3.val[11].Equal(decimal.NewFromInt(-50)) {
		t.Fatalf("leaves=%d total=%s", len(g3.leaves), g3.val[11])
	}
}

func TestAnnualBalanceEmptyAndPaginate(t *testing.T) {
	j := runAnnualBalance(t, `{"template":"annual_balance_summary",`+annualBalanceHead+`"balance":[]}`)
	if len(j.g1) != 0 || j.pdf.PageCount() != 1 {
		t.Fatalf("g1=%d pages=%d", len(j.g1), j.pdf.PageCount())
	}
	var rows []string
	for i := 0; i < 80; i++ {
		rows = append(rows, `{"urut":1,"header1":"A","header3":"H`+strings.Repeat("x", i%5)+string(rune('a'+i%26))+`","Debet":"1","Credit":"0","initialValue":"0"}`)
	}
	j = runAnnualBalance(t, `{"template":"annual_balance_summary",`+annualBalanceHead+`"balance":[`+strings.Join(rows, ",")+`]}`)
	if j.pdf.PageCount() < 2 {
		t.Fatalf("pages = %d", j.pdf.PageCount())
	}
}
