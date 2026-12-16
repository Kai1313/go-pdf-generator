package renderer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
)

func runBiaya(t *testing.T, payload string) model.RenderedJob {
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
	return job
}

func TestBiayaTahunanTotals(t *testing.T) {
	j := runBiaya(t, `{"template":"biaya_tahunan","year":2025,"paper":"A4","orientation":"landscape",
		"rkp":[
			{"nm_acc":"BIAYA A","no_acc4":"6101","jan":"10.5","feb":"2","mar":0,"apr":0,"may":0,"jun":0,"jul":0,"aug":0,"sep":0,"okt":0,"nov":0,"des":"1"},
			{"nm_acc":"BIAYA B","no_acc4":"6102","jan":"4","feb":"0","mar":0,"apr":0,"may":0,"jun":0,"jul":0,"aug":0,"sep":0,"okt":0,"nov":0,"des":"0.25"}
		]}`).(*BiayaTahunanJob)
	if !j.totals[0].Equal(decimal.RequireFromString("14.5")) || !j.totals[11].Equal(decimal.RequireFromString("1.25")) {
		t.Fatalf("totals = %v", j.totals)
	}
	if !j.grand.Equal(decimal.RequireFromString("17.75")) {
		t.Fatalf("grand = %v", j.grand)
	}
}

func TestBiayaTahunanEmpty(t *testing.T) {
	j := runBiaya(t, `{"template":"biaya_tahunan","year":2025,"rkp":[]}`).(*BiayaTahunanJob)
	if j.rows != 0 {
		t.Fatalf("rows = %d", j.rows)
	}
}

func TestBiayaTahunanManyRowsPaginate(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"template":"biaya_tahunan","year":2025,"rkp":[`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"nm_acc":"BIAYA","no_acc4":"1","jan":"1000000000.50","feb":0,"mar":0,"apr":0,"may":0,"jun":0,"jul":0,"aug":0,"sep":0,"okt":0,"nov":0,"des":0}`)
	}
	sb.WriteString(`]}`)
	j := runBiaya(t, sb.String()).(*BiayaTahunanJob)
	if j.rows != 200 || j.pdf.PageNo() < 2 {
		t.Fatalf("rows=%d pages=%d", j.rows, j.pdf.PageNo())
	}
}

func TestBiayaBulananTotalAndMetaOrder(t *testing.T) {
	// Row array before meta fields: rows spool, then meta is merged.
	j := runBiaya(t, `{"rkp":[
			{"nm_acc":"A","no_acc4":"1","Total":"100"},
			{"nm_acc":"B","no_acc4":"2","Total":"-30"}
		],"template":"biaya_bulanan","month_name":"Maret","year":"2025","company":{"company_name":"PT X"}}`).(*BiayaBulananJob)
	if !j.total.Equal(decimal.NewFromInt(70)) {
		t.Fatalf("total = %v", j.total)
	}
	if j.meta.Company.CompanyName != "PT X" || j.meta.MonthName != "Maret" {
		t.Fatalf("meta = %+v", j.meta)
	}
}

func TestBiayaAccounting(t *testing.T) {
	cases := map[string]string{"1234.5": "1.234,50", "-5": "(5,00)", "0": "(0,00)"}
	for in, want := range cases {
		if got := biayaAccounting(decimal.RequireFromString(in)); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestBudgetingBuckets(t *testing.T) {
	j := runBiaya(t, `{"template":"budgeting","month":"3","year":"2025","assets":[
			{"depreciation_name":"Sewa Toko","cost":"500","bulan":"3","tahun":"2025"},
			{"depreciation_name":"Sewa Toko","cost":"500","bulan":"3","tahun":"2025"},
			{"depreciation_name":"Sewa Gudang","cost":"200","bulan":"4","tahun":"2025"},
			{"depreciation_name":"Mesin","cost":"900","bulan":"3","tahun":"2025"}
		],"profitloss":[
			{"header1":"PENJUALAN","header3":"X","nm_acc":"JUAL","debet":"0","credit":"1000","initialValue":"0"},
			{"header1":"BIAYA","header3":"BIAYA KARYAWAN","nm_acc":"BIAYA GAJI","debet":"80","credit":"0","initialValue":"0"},
			{"header1":"HARGA POKOK PENJUALAN","header3":"Y","nm_acc":"HPP","debet":"700","credit":"0","initialValue":"0"},
			{"header1":"BIAYA","header3":"PENYUSUTAN X","nm_acc":"S","debet":"25","credit":"0","initialValue":"0"}
		]}`).(*BudgetingJob)
	eq := func(name string, got decimal.Decimal, want int64) {
		if !got.Equal(decimal.NewFromInt(want)) {
			t.Errorf("%s = %v want %d", name, got, want)
		}
	}
	eq("pendapatan", j.pendapatan, 1000)
	eq("gaji", j.gaji, 80)
	eq("hpp", j.hpp, 700)
	eq("penyusutan", j.penyusutan, 25)
	// The same rent name twice in a row counts once; other months do not count.
	eq("sewa", j.sewa(), 500)
}

func TestBudgetingZeroRevenueDoesNotPanic(t *testing.T) {
	runBiaya(t, `{"template":"budgeting","month":"3","year":"2025","assets":[],"profitloss":[]}`)
}
