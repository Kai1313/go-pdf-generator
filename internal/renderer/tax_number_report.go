package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// TaxNumberMeta carries the period fields. The API sends startDate/endDate or sDate/eDate.
type TaxNumberMeta struct {
	model.ReportMeta
	StartDate model.FlexString `json:"startDate"`
	EndDate   model.FlexString `json:"endDate"`
	EDate     model.FlexString `json:"eDate"`
}

func (m TaxNumberMeta) period() string {
	start, end := string(m.StartDate), string(m.EndDate)
	if start == "" {
		start = m.SDate
	}
	if end == "" {
		end = string(m.EDate)
	}
	return pdfkit.FormatDate(start, "02-01-2006") + " - " + pdfkit.FormatDate(end, "02-01-2006")
}

// TaxNumberRow is one line of the tax number API.
type TaxNumberRow struct {
	TransactionID      model.FlexString `json:"transaction_id"`
	TanggalTransaksi   string           `json:"tanggal_transaksi"`
	TaxBefore          model.FlexString `json:"tax_before"`
	TaxAfter           model.FlexString `json:"tax_after"`
	TanggalPenggantian string           `json:"tanggal_penggantian"`
}

// TaxNumberJob renders the Tax Number report.
type TaxNumberJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	meta    TaxNumberMeta
	rows    int
}

// NewTaxNumberJob creates the Tax Number report. The blade used an undefined row number and
// parsed an empty replacement date as today; here the number is a counter and the date stays empty.
func NewTaxNumberJob(font pdfkit.FontConfig) *TaxNumberJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &TaxNumberJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *TaxNumberJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	ratios := []float64{0.06, 0.20, 0.16, 0.20, 0.20, 0.18}
	header := []string{"No", "Transaction ID", "Transaction Date", "Tax Before", "Tax After", "Tanggal Penggantian"}
	if err := j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg, ratios, 0, header, nil); err != nil {
		return err
	}
	j.numCols = make([]bool, 6)
	return nil
}

func (j *TaxNumberJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 10)
	j.pdf.CellFormat(j.tableW(), 6, j.tr("Tax Number"), "", 1, "L", false, 0, "")
	j.pdf.Ln(1)
	j.pdf.SetFont(j.font.Family, "", 9)
	j.pdf.SetX(biayaMargin + 1)
	j.pdf.CellFormat(41.6, 5, j.tr("Periode"), "", 0, "L", false, 0, "")
	j.pdf.CellFormat(5.9, 5, ":", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(0, 5, j.tr(j.meta.period()), "", 1, "L", false, 0, "")
	j.pdf.Ln(1.5)
	j.drawRow(j.header, "B", true)
}

// DecodeRow draws one row.
func (j *TaxNumberJob) DecodeRow(dec *json.Decoder) error {
	j.start()
	j.rows++
	var r TaxNumberRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.drawRow([]string{
		fmt.Sprint(j.rows), string(r.TransactionID), pdfkit.FormatDate(r.TanggalTransaksi, "02-01-2006"),
		string(r.TaxBefore), string(r.TaxAfter), pdfkit.FormatDate(r.TanggalPenggantian, "02-01-2006"),
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *TaxNumberJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "tax-number.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *TaxNumberJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo writes the PDF. An empty report shows only the header.
func (j *TaxNumberJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	return j.pdf.Output(w)
}
