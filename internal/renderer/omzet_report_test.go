package renderer

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestFormatOmzetPct(t *testing.T) {
	cases := map[string]string{"0": "0%", "5.056": "5.06%", "-5.056": "(5.06%)", "1234.5": "1,234.50%"}
	for in, want := range cases {
		if got := formatOmzetPct(decimal.RequireFromString(in)); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestOmzetRender(t *testing.T) {
	j := runBiaya(t, `{"template":"omzet","year":2026,"profitloss":[
		{"Description":"Outlet 1","JanPrev":"1.5","JanTarget":null,"TotalPrev":-2,"TotalTarget":"3"},
		{"Description":"TOTAL CV COKRO BERSATU","JanPrev":10,"TotalPrev":1}]}`).(*OmzetJob)
	if j.no != 2 {
		t.Fatalf("no=%d, total row must not be numbered", j.no)
	}
	if j.prevHdr != "TERHADAP 2025" {
		t.Fatalf("prevHdr=%q", j.prevHdr)
	}
}

func TestOmzetEmpty(t *testing.T) {
	runBiaya(t, `{"template":"omzet","year":2026,"profitloss":[]}`)
}
