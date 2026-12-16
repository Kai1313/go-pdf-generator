package renderer

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestDepositOutstandingBalances(t *testing.T) {
	j := runBiaya(t, `{"template":"deposit_outstanding","endDate":"2026-12-31",
		"cbd":[{"cbd_date":"2017-12-01","grandtotal":"1000"},{"cbd_date":"2026-02-01","grandtotal":"300"},{"cbd_date":"2026-09-01","grandtotal":"50"}],
		"customerTopUp":[
		{"sales_order_id":"S1","sales_order_date":"2026-01-01","mod_id":"M1","mod_date":"2026-01-02","InvoiceID":"I1","invoice_date":"2026-01-05","Total":"400","nm_acc6":"ACME"},
		{"sales_order_id":"S2","sales_order_date":"2026-02-01","mod_id":"M2","mod_date":"2026-02-02","InvoiceID":"I2","invoice_date":"2026-02-05","Total":"500","nm_acc6":"ACME"}]}`).(*DepositOutstandingJob)
	if j.rows != 2 {
		t.Fatalf("rows=%d", j.rows)
	}
	// 1000 - 400 = 600; 600 - 500 + 300 = 400; the 2026-09 cbd is never used.
	if !j.sisa.Equal(decimal.NewFromInt(400)) || !j.totalInv.Equal(decimal.NewFromInt(900)) ||
		!j.totalDepos.Equal(decimal.NewFromInt(300)) || !j.saldoAwal.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("sisa=%s inv=%s dep=%s awal=%s", j.sisa, j.totalInv, j.totalDepos, j.saldoAwal)
	}
}

func TestDepositOutstandingEmpty(t *testing.T) {
	j := runBiaya(t, `{"template":"deposit_outstanding","endDate":"2026-12-31","cbd":[],"customerTopUp":[]}`).(*DepositOutstandingJob)
	if j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
