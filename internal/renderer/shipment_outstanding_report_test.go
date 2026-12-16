package renderer

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestShipmentOutstandingTotals(t *testing.T) {
	j := runBiaya(t, `{"template":"shipment_outstanding","paper":"A4","cndn":[
		{"shipping_id":"S1","shipping_date":"2026-01-02","id":"M1","tgl":"2026-01-03","grand_total":"100","pay":"30","balance":"70","area_name":"A"},
		{"shipping_id":"S2","shipping_date":"2026-01-02","id":"M2","tgl":"2026-01-03","grand_total":"50","pay":"0","balance":"50","area_name":"B"}]}`).(*ShipmentOutstandingJob)
	if !j.grandTotal.Equal(decimal.NewFromInt(150)) || !j.payTotal.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("grand=%v pay=%v", j.grandTotal, j.payTotal)
	}
}

func TestShipmentOutstandingEmpty(t *testing.T) {
	if j := runBiaya(t, `{"template":"shipment_outstanding","paper":"A4","cndn":[]}`).(*ShipmentOutstandingJob); j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
