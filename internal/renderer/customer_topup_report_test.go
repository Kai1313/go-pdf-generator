package renderer

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

const topUpDetailRows = `[
	{"type":"CBD","id":"C1","customer_id":"A","tipetransaksi":"cbd","nm_acc6":"ACME","date":"01/12/2026","tax_number":"-","DPP":"100","PPn":"11","grandtotal":"111","dp_percentage":0},
	{"type":"CBD","id":"C2","customer_id":"A","tipetransaksi":"cbd","nm_acc6":"ACME","date":"02/12/2026","tax_number":"-","DPP":"50","PPn":"5","grandtotal":"55","dp_percentage":0},
	{"type":"CBD","id":"C3","customer_id":"B","tipetransaksi":"mod","nm_acc6":"BETA","date":"03/12/2026","tax_number":"-","DPP":"10","PPn":"1","grandtotal":"11","dp_percentage":0},
	{"type":"Down Payment","id":"D1","customer_id":"B","tipetransaksi":"sales","nm_acc6":"BETA","date":"04/12/2026","tax_number":"-","DPP":"20","PPn":"2","grandtotal":"22","dp_percentage":30}
]`

func TestCustomerTopUpDetailTotals(t *testing.T) {
	j := runBiaya(t, `{"customerTopUp":`+topUpDetailRows+`,"customerTopUp2":[],"template":"customer_top_up_detail",
		"startDate":"2026-12-01","endDate":"2026-12-31","payment":"All"}`).(*CustomerTopUpJob)
	if j.rows != 4 {
		t.Fatalf("rows=%d", j.rows)
	}
	// Customer B (mod + sales) is the last group; cbd rows are not summed.
	if !j.customer.grand.Equal(decimal.Zero) || !j.typ.grand.Equal(decimal.Zero) {
		t.Fatalf("groups not closed: %+v %+v", j.customer, j.typ)
	}
	if j.meta.Payment != "All" {
		t.Fatalf("meta = %+v", j.meta)
	}
}

func TestCustomerTopUpSummaryTotalsAndEmpty(t *testing.T) {
	j := runBiaya(t, `{"template":"customer_top_up_summary","startDate":"2026-12-01","endDate":"2026-12-31","customerTopUp":`+topUpDetailRows+`}`).(*CustomerTopUpJob)
	if !j.grand.dpp.Equal(decimal.RequireFromString("180")) || !j.grand.ppn.Equal(decimal.RequireFromString("19")) {
		t.Fatalf("grand = %+v", j.grand)
	}
	e := runBiaya(t, `{"template":"customer_top_up_detail","payment":"All","customerTopUp":[]}`).(*CustomerTopUpJob)
	if e.rows != 0 {
		t.Fatalf("rows = %d", e.rows)
	}
}

func TestCustomerTopUpManyRowsPaginate(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"template":"customer_top_up_detail","payment":"All","customerTopUp":[`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"type":"CBD","id":"C","customer_id":"A","nm_acc6":"ACME","date":"01/12/2026","tax_number":"-","DPP":"1","PPn":"1","grandtotal":"2"}`)
	}
	sb.WriteString(`]}`)
	j := runBiaya(t, sb.String()).(*CustomerTopUpJob)
	if j.rows != 300 || j.pdf.PageNo() < 2 {
		t.Fatalf("rows=%d pages=%d", j.rows, j.pdf.PageNo())
	}
}
