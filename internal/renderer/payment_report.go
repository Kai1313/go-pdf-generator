package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// paymentSpec describes one Payment Report variant. Fields and headers follow the Excel export.
type paymentSpec struct {
	title    string
	filename string
	header   []string
	fields   []string
	dates    map[int]bool
	ratios   []float64
}

var paymentSpecs = map[string]paymentSpec{
	"payment_pembayaran": {
		title: "LAPORAN Pelunasan", filename: "payment-pembayaran.pdf",
		header: []string{"No Bayar", "Tanggal Bayar", "Kode Pelanggan", "Nama Pelanggan", "Keterangan"},
		fields: []string{"NoPembayaran", "TglBayar", "KdPelanggan", "NmPelanggan", "Keterangan"},
		dates:  map[int]bool{1: true},
		ratios: []float64{0.18, 0.12, 0.14, 0.26, 0.30},
	},
	"payment_penjualan": {
		title: "LAPORAN Penjualan", filename: "payment-penjualan.pdf",
		header: []string{"No Jual", "Kode Area DC", "Tanggal Jual", "Tanggal Jatuh Tempo", "Kode Pelanggan", "Nama Pelanggan", "Status Trans", "Keterangan"},
		fields: []string{"NoJual", "KodeAreaDC", "TglJual", "TglJthTempo", "KdPelanggan", "NmPelanggan", "StatusTrans", "Keterangan"},
		dates:  map[int]bool{2: true, 3: true},
		ratios: []float64{0.14, 0.09, 0.09, 0.10, 0.10, 0.20, 0.08, 0.20},
	},
	"payment_retur_penjualan": {
		title: "LAPORAN Retur Penjualan", filename: "payment-retur-penjualan.pdf",
		header: []string{"No Retur", "Tanggal Retur", "No Jual", "Kode Pelanggan", "Nama Pelanggan", "Keterangan"},
		fields: []string{"NoRetur", "TglRetur", "NoJual", "KdPelanggan", "NmPelanggan", "Keterangan"},
		dates:  map[int]bool{1: true},
		ratios: []float64{0.15, 0.10, 0.15, 0.12, 0.22, 0.26},
	},
	"payment_uang_muka_dc": {
		title: "LAPORAN Uang Muka", filename: "payment-uang-muka-dc.pdf",
		header: []string{"No  Trans", "Tanggal", "Kode Pelanggan", "Nama Pelanggan", "Kode Akun", "Status", "Keterangan"},
		fields: []string{"NoTrans", "Tanggal", "KdPelanggan", "NmPelanggan", "KodeAkun", "Status", "Keterangan"},
		dates:  map[int]bool{1: true},
		ratios: []float64{0.15, 0.09, 0.12, 0.22, 0.10, 0.08, 0.24},
	},
}

// PaymentMeta carries the period. The API sends sDate/eDate.
type PaymentMeta struct {
	model.ReportMeta
	EDate model.FlexString `json:"eDate"`
}

func (m PaymentMeta) period() string {
	return pdfkit.FormatDate(m.SDate, "02-01-2006") + " to " + pdfkit.FormatDate(string(m.EDate), "02-01-2006")
}

// PaymentJob renders one Payment Report variant.
type PaymentJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	spec    paymentSpec
	meta    PaymentMeta
	rows    int
}

// NewPaymentJob creates a Payment Report. The app removes rows that already have a journal
// before sending, as the Excel export does. The PDF has no No column, like the Excel.
func NewPaymentJob(font pdfkit.FontConfig, spec paymentSpec) *PaymentJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &PaymentJob{fontCfg: font, spec: spec}
}

// InitMeta decodes meta and prepares the PDF.
func (j *PaymentJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if err := j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg, j.spec.ratios, 0, j.spec.header, nil); err != nil {
		return err
	}
	j.numCols = make([]bool, len(j.spec.header))
	return nil
}

func (j *PaymentJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 10)
	j.pdf.CellFormat(j.tableW(), 5, j.tr(j.spec.title), "", 1, "L", false, 0, "")
	j.pdf.SetFont(j.font.Family, "", 9)
	j.pdf.CellFormat(j.tableW(), 5, j.tr("Periode "+j.meta.period()), "", 1, "L", false, 0, "")
	j.pdf.Ln(2)
	j.drawRow(j.header, "B", true)
}

// DecodeRow draws one row.
func (j *PaymentJob) DecodeRow(dec *json.Decoder) error {
	j.start()
	j.rows++
	var r map[string]model.FlexString
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	cells := make([]string, len(j.spec.fields))
	for i, f := range j.spec.fields {
		cells[i] = string(r[f])
		if j.spec.dates[i] {
			cells[i] = pdfkit.FormatDate(cells[i], "02-01-2006")
		}
	}
	j.drawRow(cells, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *PaymentJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.spec.filename)
}

// Disposition returns "inline" or "attachment".
func (j *PaymentJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo writes the PDF. An empty report shows only the header, like the Excel.
func (j *PaymentJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	return j.pdf.Output(w)
}
