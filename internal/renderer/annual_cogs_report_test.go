package renderer

import "testing"

func TestAnnualCogsRender(t *testing.T) {
	j := runBiaya(t, `{"template":"annual_cogs","year":2026,"profitloss":[
		{"Description":"A","Jan":"1.234","Feb":2,"Mar":0,"Apr":0,"May":0,"Jun":0,"Jul":0,"Aug":0,"Sep":0,"Oct":0,"Nov":0,"Dec":"5"},
		{"Description":"B","Jan":"1.005","Feb":null,"Mar":0,"Apr":0,"May":0,"Jun":0,"Jul":0,"Aug":0,"Sep":0,"Oct":0,"Nov":0,"Dec":-5}]}`).(*AnnualCogsJob)
	if got := j.totals[0].String(); got != "2.239" {
		t.Fatalf("jan total=%s", got)
	}
	if got := j.totals[11].String(); got != "0" {
		t.Fatalf("dec total=%s", got)
	}
}

func TestAnnualCogsEmpty(t *testing.T) {
	runBiaya(t, `{"template":"annual_cogs","year":2026,"profitloss":[]}`)
}
