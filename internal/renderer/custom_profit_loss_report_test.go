package renderer

import (
	"bytes"
	"strings"
	"testing"


	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runCustomPL(t *testing.T, payload string) *CustomProfitLossJob {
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
	return job.(*CustomProfitLossJob)
}

const customPLHead = `"start_month":"11","start_year":"2025","end_month":"1","end_year":"2026","paper":"A1","orientation":"landscape",`

const customPLRows = `"profitAndLosses":[
	{"bulan":11,"tahun":2025,"header1":"BIAYA","header2":"UMUM","header3":"LISTRIK","nm_acc":"Listrik A","ordering":null,"header_order":"2","AVG_BEFORE":"60","Balance":"30","value_target":"20"},
	{"bulan":12,"tahun":2025,"header1":"BIAYA","header2":"UMUM","header3":"LISTRIK","nm_acc":"Listrik A","ordering":"","header_order":"2","AVG_BEFORE":"60","Balance":"10","value_target":"20"},
	{"bulan":11,"tahun":2025,"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual A","ordering":"1","header_order":"1","AVG_BEFORE":"300","Balance":"100","value_target":"80"},
	{"bulan":1,"tahun":2026,"header1":"PENJUALAN","header2":"USAHA","header3":"JUAL","nm_acc":"Jual A","ordering":1,"header_order":1,"AVG_BEFORE":"300","Balance":"200","value_target":"80"}
]`

func cpFind(lines []cpLine, kind apKind, label string) *cpLine {
	for i := range lines {
		if lines[i].kind == kind && lines[i].label == label {
			return &lines[i]
		}
	}
	return nil
}

func TestCustomProfitLossSummaryPortsBlade(t *testing.T) {
	j := runCustomPL(t, `{"template":"custom_profit_loss_summary",`+customPLHead+customPLRows+`}`)
	if len(j.keys) != 3 || j.labels[0] != "NOVEMBER 2025" || j.labels[2] != "JANUARI 2026" {
		t.Fatalf("keys=%v labels=%v", j.keys, j.labels)
	}
	lines := j.build()
	if lines[0].kind != apHeader || lines[0].label != "PENJUALAN" {
		t.Fatalf("first line = %+v", lines[0])
	}
	sales := cpFind(lines, apDetail, "JUAL")
	want := []string{"200.00", "100.00%", "100.00", "100.00%", "0.00", "0.00%", "200.00", "100.00%",
		"300.00", "100.00%", "80.00", "100.00%", "220.00", "275.00%"}
	if sales == nil || strings.Join(sales.cells, "|") != strings.Join(want, "|") {
		t.Fatalf("sales = %+v", sales)
	}
	cost := cpFind(lines, apDetail, "LISTRIK")
	want = []string{"40.00", "20.00%", "30.00", "30.00%", "10.00", "0.00%", "0.00", "0.00%",
		"40.00", "13.33%", "20.00", "25.00%", "20.00", "25.00%"}
	if cost == nil || strings.Join(cost.cells, "|") != strings.Join(want, "|") {
		t.Fatalf("cost = %+v", cost)
	}
	if tot := cpFind(lines, apSubtotal, "TOTAL PENJUALAN"); tot == nil || tot.cells[12] != "(300.00)" {
		t.Fatalf("total = %+v", tot)
	}
	grand := cpFind(lines, apGrandMonthly, "LABA RUGI PER BULAN")
	if grand == nil || grand.cells[2] != "130.00" || grand.cells[8] != "340.00" || grand.cells[9] != "0.00%" {
		t.Fatalf("grand = %+v", grand)
	}
	last := lines[len(lines)-1]
	if last.kind != apGrandYear || last.cells[0] != "340.00" || last.label != "LR From November 2025 / January 2026 Total : " {
		t.Fatalf("last = %+v", last)
	}
}

func TestCustomProfitLossKeepsAdjacencyHeaders(t *testing.T) {
	rows := `"profitAndLosses":[
		{"bulan":11,"tahun":2025,"header1":"A","header2":"X","header3":"a1","header_order":"1","ordering":"1","AVG_BEFORE":"0","Balance":"1","value_target":"0"},
		{"bulan":11,"tahun":2025,"header1":"B","header2":"Y","header3":"b1","header_order":"2","ordering":"2","AVG_BEFORE":"0","Balance":"1","value_target":"0"},
		{"bulan":11,"tahun":2025,"header1":"A","header2":"Z","header3":"a2","header_order":"3","ordering":"3","AVG_BEFORE":"0","Balance":"1","value_target":"0"}]`
	j := runCustomPL(t, `{"template":"custom_profit_loss_summary","start_month":"11","start_year":"2025","end_month":"11","end_year":"2025","paper":"A3","orientation":"landscape",`+rows+`}`)
	n := 0
	for _, l := range j.build() {
		if l.kind == apHeader && l.level == 1 && l.label == "A" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("header A printed %d times, want 2", n)
	}
}

func TestCustomProfitLossDetailAndEmpty(t *testing.T) {
	j := runCustomPL(t, `{"template":"custom_profit_loss_detail",`+customPLHead+customPLRows+`}`)
	found := false
	for _, l := range j.build() {
		if l.kind == apDetail && l.label == "Listrik A" {
			found = true
		}
	}
	if !found {
		t.Fatal("detail rows must use nm_acc as label")
	}
	j = runCustomPL(t, `{"template":"custom_profit_loss_summary",`+customPLHead+`"profitAndLosses":[]}`)
	if len(j.build()) != 0 {
		t.Fatal("expected no lines")
	}
}

func TestCustomProfitLossRejectsBadRange(t *testing.T) {
	reg, _ := NewDefaultRegistry("")
	_, _, _, err := model.ProcessReport(strings.NewReader(`{"template":"custom_profit_loss_summary","start_month":"5","start_year":"2026","end_month":"1","end_year":"2026","profitAndLosses":[]}`), t.TempDir(), "", reg.Open)
	if err == nil {
		t.Fatal("expected error")
	}
}
