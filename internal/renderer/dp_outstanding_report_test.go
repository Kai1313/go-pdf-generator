package renderer

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestDPOutstandingRemainTotal(t *testing.T) {
	j := runBiaya(t, `{"template":"dp_outstanding","startDate":"2026-01-01","endDate":"2026-12-31","outstandingDP":[
		{"sales_order_id":"SO1","sales_order_date":"2026-01-02","nm_acc6":"ACME","grand_total":"1000","dp_percentage":"50","dp_value":"500","total_cbd":"500","total_use":"200"},
		{"sales_order_id":"SO2","sales_order_date":"2026-01-03","nm_acc6":"BETA","grand_total":"400","dp_percentage":"50","dp_value":"200","total_cbd":"100","total_use":"0"}]}`).(*DPOutstandingJob)
	if j.rows != 2 || !j.remainTotal.Equal(decimal.NewFromInt(400)) {
		t.Fatalf("rows=%d remain=%v", j.rows, j.remainTotal)
	}
}

func TestDPOutstandingEmpty(t *testing.T) {
	if j := runBiaya(t, `{"template":"dp_outstanding","paper":"A4","outstandingDP":[]}`).(*DPOutstandingJob); j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
