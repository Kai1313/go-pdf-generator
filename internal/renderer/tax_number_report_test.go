package renderer

import "testing"

func TestTaxNumberRender(t *testing.T) {
	runBiaya(t, `{"template":"tax_number","startDate":"2026-01-01","endDate":"2026-01-31","taxNumber":[
		{"transaction_id":"T1","tanggal_transaksi":"2026-01-02","tax_before":"010.001","tax_after":"010.002","tanggal_penggantian":null}]}`)
}

func TestTaxNumberEmpty(t *testing.T) {
	if j := runBiaya(t, `{"template":"tax_number","paper":"A4","taxNumber":[]}`).(*TaxNumberJob); j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
