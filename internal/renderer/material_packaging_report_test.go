package renderer

import "testing"

func TestMaterialPackagingRender(t *testing.T) {
	j := runBiaya(t, `{"template":"material_packaging","month":1,"year":2026,"paper":"A4","orientation":"portrait","data":{
		"details":[
			{"item_name":"Box","avg_price_previous":10,"avg_price_current":12.5,"purchase_difference":2.5,"usage_qty":-3,"total_purchase_difference":-7.5,"impact_on_cogs":null},
			{"item_name":"Bottle","avg_price_previous":0,"avg_price_current":1,"purchase_difference":1,"usage_qty":2,"total_purchase_difference":2,"impact_on_cogs":null}],
		"cogs":{"previous_cogs":30.1,"current_cogs":31.256,"difference":1.156}}}`).(*MaterialPackagingJob)
	p, c, pc, cc, full := j.labels()
	if pc != "DEC 2025" || cc != "JAN 2026" || full != "JANUARY" || p[:8] != "December" || c[:7] != "January" {
		t.Fatalf("labels %s|%s|%s|%s|%s", p, c, pc, cc, full)
	}
}

func TestMaterialPackagingEmpty(t *testing.T) {
	runBiaya(t, `{"template":"material_packaging","month":5,"year":2026,"data":{"details":[],"cogs":null}}`)
}
