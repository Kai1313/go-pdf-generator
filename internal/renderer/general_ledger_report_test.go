package renderer

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestGeneralLedgerTotals(t *testing.T) {
	// Rows come before meta: they spool, then meta is merged.
	j := runBiaya(t, `{"generalledger":[
			{"no_transaction":"1.01.01","nm_acc":"KAS","InitialBalance":"100.50","debet":"20","credit":"5"},
			{"no_transaction":"2.01.01","nm_acc":"HUTANG","InitialBalance":"-40","debet":"0","credit":"10.25"}
		],"template":"general_ledger","month":"3","month_name":"Maret","year":"2025"}`).(*GeneralLedgerJob)
	eq := func(name string, got decimal.Decimal, want string) {
		if !got.Equal(decimal.RequireFromString(want)) {
			t.Errorf("%s = %v want %s", name, got, want)
		}
	}
	eq("initial", j.initial, "60.5")
	eq("debet", j.debet, "20")
	eq("credit", j.credit, "15.25")
	if j.meta.MonthName != "Maret" {
		t.Fatalf("meta = %+v", j.meta)
	}
}

func TestGeneralLedgerEmpty(t *testing.T) {
	j := runBiaya(t, `{"template":"general_ledger","year":"2025","generalledger":[]}`).(*GeneralLedgerJob)
	if j.rows != 0 {
		t.Fatalf("rows = %d", j.rows)
	}
}

func TestGeneralLedgerManyRowsPaginate(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"template":"general_ledger","year":"2025","generalledger":[`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"no_transaction":"1.01","nm_acc":"KAS","InitialBalance":"1000000000.50","debet":"1","credit":"2"}`)
	}
	sb.WriteString(`]}`)
	j := runBiaya(t, sb.String()).(*GeneralLedgerJob)
	if j.rows != 300 || j.pdf.PageNo() < 2 {
		t.Fatalf("rows=%d pages=%d", j.rows, j.pdf.PageNo())
	}
}
