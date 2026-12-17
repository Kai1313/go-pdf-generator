package renderer

import "testing"

func TestAnnualBSReturRender(t *testing.T) {
	j := runBiaya(t, `{"template":"annual_bs_retur","year":2026,"profitloss":[
		{"Description":"Outlet 1","Jan":"1.5","Feb":0,"Mar":0,"Apr":0,"May":0,"Jun":0,"Jul":0,"Aug":0,"Sep":0,"Oct":0,"Nov":0,"Dec":0},
		{"Description":"Outlet 2","Jan":"2.25","Feb":null,"Mar":0,"Apr":0,"May":0,"Jun":0,"Jul":0,"Aug":0,"Sep":0,"Oct":0,"Nov":0,"Dec":-1}]}`).(*AnnualBSReturJob)
	if got := j.totals[0].String(); got != "3.75" {
		t.Fatalf("jan total=%s", got)
	}
	if got := j.totals[11].String(); got != "-1" {
		t.Fatalf("dec total=%s", got)
	}
}

func TestAnnualBSReturEmpty(t *testing.T) {
	runBiaya(t, `{"template":"annual_bs_retur","year":2026,"profitloss":[]}`)
}
