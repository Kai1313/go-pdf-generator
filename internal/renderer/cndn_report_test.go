package renderer

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCNDNTotal(t *testing.T) {
	j := runBiaya(t, `{"template":"cndn","startDate":"2026-01-01","endDate":"2026-01-31","cndn":[
		{"cndn_id":"C1","cndn_date":"2026-01-02","nm_acc6":"ACME","notes":"n","transaction_id":"T1","sub_total":"10.5"},
		{"cndn_id":"C2","cndn_date":"2026-01-03","nm_acc6":"ACME","notes":null,"transaction_id":"T2","sub_total":4}]}`).(*CNDNJob)
	if !j.subTotal.Equal(decimal.RequireFromString("14.5")) {
		t.Fatalf("subTotal=%v", j.subTotal)
	}
}

func TestCNDNEmpty(t *testing.T) {
	if j := runBiaya(t, `{"template":"cndn","paper":"A4","cndn":[]}`).(*CNDNJob); j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
