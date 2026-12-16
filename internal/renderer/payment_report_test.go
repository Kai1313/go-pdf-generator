package renderer

import "testing"

func TestPaymentTemplatesRender(t *testing.T) {
	payloads := map[string]string{
		"payment_pembayaran":      `{"NoPembayaran":"P1","TglBayar":"2026-01-02","KdPelanggan":"C1","NmPelanggan":"ACME","Keterangan":null}`,
		"payment_penjualan":       `{"NoJual":"J1","KodeAreaDC":"A","TglJual":"2026-01-02","TglJthTempo":"2026-02-02","KdPelanggan":"C1","NmPelanggan":"ACME","StatusTrans":1,"Keterangan":"x"}`,
		"payment_retur_penjualan": `{"NoRetur":"R1","TglRetur":"2026-01-02","NoJual":"J1","KdPelanggan":"C1","NmPelanggan":"ACME","Keterangan":"x"}`,
		"payment_uang_muka_dc":    `{"NoTrans":"U1","Tanggal":"2026-01-02","KdPelanggan":"C1","NmPelanggan":"ACME","KodeAkun":"1101","Status":"OK","Keterangan":"x"}`,
	}
	for name, row := range payloads {
		j := runBiaya(t, `{"template":"`+name+`","sDate":"2026-01-01","eDate":"2026-01-31","data":[`+row+`]}`).(*PaymentJob)
		if j.rows != 1 {
			t.Fatalf("%s rows=%d", name, j.rows)
		}
	}
}

func TestPaymentEmpty(t *testing.T) {
	if j := runBiaya(t, `{"template":"payment_penjualan","sDate":"2026-01-01","eDate":"2026-01-31","data":[]}`).(*PaymentJob); j.rows != 0 {
		t.Fatalf("rows=%d", j.rows)
	}
}
