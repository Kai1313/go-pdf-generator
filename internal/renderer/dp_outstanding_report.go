package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// DPOutstandingRow is one line of the outstanding DP API.
type DPOutstandingRow struct {
	SalesOrderID   model.FlexString  `json:"sales_order_id"`
	SalesOrderDate string            `json:"sales_order_date"`
	NmAcc6         string            `json:"nm_acc6"`
	GrandTotal     model.FlexDecimal `json:"grand_total"`
	DPPercentage   model.FlexDecimal `json:"dp_percentage"`
	DPValue        model.FlexDecimal `json:"dp_value"`
	TotalCbd       model.FlexDecimal `json:"total_cbd"`
	TotalUse       model.FlexDecimal `json:"total_use"`
}

// DPOutstandingJob renders the Outstanding DP report.
type DPOutstandingJob struct {
	biayaTable
	fontCfg     pdfkit.FontConfig
	meta        model.ReportMeta
	rows        int
	remainTotal decimal.Decimal
}

// NewDPOutstandingJob follows the Excel export for Remain (cbd - use) and Status; the old blade
// referenced undefined variables and printed the empty message on every row.
func NewDPOutstandingJob(font pdfkit.FontConfig) *DPOutstandingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &DPOutstandingJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *DPOutstandingJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	ratios := []float64{0.04, 0.12, 0.07, 0.155, 0.09, 0.075, 0.09, 0.09, 0.09, 0.09, 0.09}
	header := []string{"No.", "Sales Order ID", "Date", "Customer", "Grand Total SO", "DP Percentage", "DP SO", "Down Payment", "Use", "Remain", "Status"}
	if err := j.biayaTable.setup(j.meta, j.fontCfg, ratios, 0, header, nil); err != nil {
		return err
	}
	j.numCols = []bool{false, false, false, false, true, true, true, true, true, true, false}
	return nil
}

func (j *DPOutstandingJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 12)
	j.pdf.CellFormat(j.tableW(), 6, j.tr("OutStanding DP"), "", 1, "C", false, 0, "")
	j.pdf.Ln(2.5)
	j.drawRow(j.header, "B", true)
}

// DecodeRow draws one row.
func (j *DPOutstandingJob) DecodeRow(dec *json.Decoder) error {
	j.start()
	j.rows++
	var r DPOutstandingRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	remain := r.TotalCbd.Sub(r.TotalUse.Decimal)
	status := "Outstanding"
	if r.DPValue.Sub(r.TotalCbd.Decimal).IsZero() {
		status = "Done"
	}
	j.remainTotal = j.remainTotal.Add(remain)
	date := pdfkit.FormatDate(r.SalesOrderDate, "02-01-2006")
	j.drawRow([]string{
		fmt.Sprint(j.rows), string(r.SalesOrderID), date, r.NmAcc6,
		eu(r.GrandTotal), eu(r.DPPercentage), eu(r.DPValue), eu(r.TotalCbd), eu(r.TotalUse),
		pdfkit.FormatDecimalEU(remain), status,
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *DPOutstandingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "outstanding-dp.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *DPOutstandingJob) Disposition() string { return biayaDisposition(j.meta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *DPOutstandingJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	if j.rows == 0 {
		j.pdf.Ln(1)
		j.pdf.SetFont(j.font.Family, "", biayaFontPt+1)
		j.pdf.CellFormat(j.tableW(), 5, j.tr("There is no outstanding Down Payment."), "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.drawSpanRow(9, 1, []string{"Total", pdfkit.FormatDecimalEU(j.remainTotal), ""}, "B")
	return j.pdf.Output(w)
}
