package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runAnnualPL(t *testing.T, payload string) *AnnualProfitLossJob {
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
	return job.(*AnnualProfitLossJob)
}

const annualPLHead = `"year":"2025","coa5":"","paper":"A1","orientation":"landscape",`

const annualPLRows = `"balance":[
	{"header1":"BIAYA","header2":"UMUM","header3":"LISTRIK","nm_acc":"Listrik A","ordering":null,"header_order":2,"AVG_BEFORE":"120","B01":"30","total":"30","value_target":"20"},
	{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual A","ordering":0,"header_order":1,"AVG_BEFORE":"1200","B01":"100","total":"100","value_target":"80"},
	{"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual B","ordering":0,"header_order":1,"AVG_BEFORE":"0","B01":"100","total":"100","value_target":"0"}
]`

func lineByLabel(lines []apLine, kind apKind, label string) *apLine {
	for i := range lines {
		if lines[i].kind == kind && lines[i].label == label {
			return &lines[i]
		}
	}
	return nil
}

func TestAnnualProfitLossOrderAndMargins(t *testing.T) {
	j := runAnnualPL(t, `{"template":"annual_profit_loss_detail",`+annualPLHead+annualPLRows+`}`)
	lines := j.build()

	// header_order puts PENJUALAN (1) before BIAYA (2).
	if lines[0].kind != apHeader || lines[0].label != "PENJUALAN" {
		t.Fatalf("first line = %+v", lines[0])
	}
	sales := lineByLabel(lines, apSubtotal, "TOTAL PENJUALAN")
	if sales == nil || !sales.total.Equal(decimal.NewFromInt(200)) || !sales.mTotal.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("sales subtotal = %+v", sales)
	}
	// Average of the previous year is AVG_BEFORE / 12; the margin uses the PENJUALAN AVG_BEFORE sum.
	if sales.avg.Cmp(decimal.NewFromInt(100)) != 0 || sales.mAvg.Cmp(decimal.NewFromInt(1)) != 0 {
		t.Fatalf("sales avg = %s margin = %s", sales.avg, sales.mAvg)
	}
	cost := lineByLabel(lines, apDetail, "Listrik A")
	if cost == nil || !cost.mMonth[0].Equal(decimal.RequireFromString("0.15")) {
		t.Fatalf("cost = %+v", cost)
	}
	// Penyerapan = total - target; margin = penyerapan / target.
	if !cost.pen.Equal(decimal.NewFromInt(10)) || !cost.mPen.Equal(decimal.RequireFromString("0.5")) {
		t.Fatalf("pen = %s margin = %s", cost.pen, cost.mPen)
	}
	grand := lineByLabel(lines, apGrandMonthly, "LABA RUGI PER BULAN: ")
	if grand == nil || !grand.total.Equal(decimal.NewFromInt(230)) {
		t.Fatalf("grand = %+v", grand)
	}
	if last := lines[len(lines)-1]; last.kind != apGrandYear || !last.total.Equal(decimal.NewFromInt(230)) || last.label != "LR 2025 Total : " {
		t.Fatalf("last = %+v", last)
	}
}

func TestAnnualProfitLossSummaryHasNoLevel3(t *testing.T) {
	j := runAnnualPL(t, `{"template":"annual_profit_loss_summary",`+annualPLHead+annualPLRows+`}`)
	for _, l := range j.build() {
		if l.level == 3 {
			t.Fatalf("unexpected level 3 line: %+v", l)
		}
	}
	if lineByLabel(j.build(), apDetail, "JUAL") == nil {
		t.Fatal("summary detail rows must use header3 as label")
	}
}

func TestAnnualProfitLossCoa5HidesAverage(t *testing.T) {
	j := runAnnualPL(t, `{"template":"annual_profit_loss_summary","year":"2025","coa5":"W1","paper":"A1","orientation":"landscape",`+annualPLRows+`}`)
	if j.showAvg || len(j.headLabels()) != 30 {
		t.Fatalf("showAvg=%v labels=%d", j.showAvg, len(j.headLabels()))
	}
}

func TestAnnualProfitLossEmptyAndPaginate(t *testing.T) {
	j := runAnnualPL(t, `{"template":"annual_profit_loss_summary",`+annualPLHead+`"balance":[]}`)
	if len(j.build()) != 0 {
		t.Fatal("expected no lines")
	}
	var rows []string
	for i := 0; i < 200; i++ {
		rows = append(rows, `{"header1":"BIAYA","header2":"UMUM","header3":"H`+strings.Repeat("x", i%7)+string(rune('a'+i%26))+`","nm_acc":"A","header_order":1,"B01":"1","total":"1"}`)
	}
	j = runAnnualPL(t, `{"template":"annual_profit_loss_detail",`+annualPLHead+`"balance":[`+strings.Join(rows, ",")+`]}`)
	if j.pdf.PageCount() < 2 {
		t.Fatalf("pages = %d", j.pdf.PageCount())
	}
}
