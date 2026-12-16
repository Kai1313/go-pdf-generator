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

// ShipmentOutstandingRow is one line of the shipment outstanding API.
type ShipmentOutstandingRow struct {
	ShippingID      model.FlexString  `json:"shipping_id"`
	ShippingDate    string            `json:"shipping_date"`
	ID              model.FlexString  `json:"id"`
	Tgl             string            `json:"tgl"`
	TransactionType string            `json:"transaction_type"`
	SourceName      string            `json:"source_name"`
	WarehouseName   string            `json:"warehouse_name"`
	NmAcc6          string            `json:"nm_acc6"`
	Customer        string            `json:"customer"`
	GrandTotal      model.FlexDecimal `json:"grand_total"`
	Pay             model.FlexDecimal `json:"pay"`
	Balance         model.FlexDecimal `json:"balance"`
	AreaName        string            `json:"area_name"`
}

// ShipmentOutstandingJob renders the Shipment Outstanding report.
type ShipmentOutstandingJob struct {
	biayaTable
	fontCfg    pdfkit.FontConfig
	meta       model.ReportMeta
	rows       int
	grandTotal decimal.Decimal
	payTotal   decimal.Decimal
}

// NewShipmentOutstandingJob creates the Shipment Outstanding report. Balance is formatted like the
// other amounts (the blade printed the raw value); the stray "no outstanding Down Payment" text is dropped.
func NewShipmentOutstandingJob(font pdfkit.FontConfig) *ShipmentOutstandingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &ShipmentOutstandingJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *ShipmentOutstandingJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	ratios := []float64{0.03, 0.09, 0.07, 0.08, 0.07, 0.05, 0.06, 0.07, 0.08, 0.08, 0.08, 0.07, 0.07, 0.10}
	header := []string{"No.", "Shipping ID", "Shipping Date", "Shipment ID", "Shipment Date", "Type", "Source", "Warehouse", "Ekspeditur", "Customer", "Grand Total", "Payment", "Balance", "Area Name"}
	if err := j.biayaTable.setup(j.meta, j.fontCfg, ratios, 0, header, nil); err != nil {
		return err
	}
	j.numCols = []bool{false, false, false, false, false, false, false, false, false, false, true, true, true, false}
	return nil
}

func (j *ShipmentOutstandingJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 12)
	j.pdf.CellFormat(j.tableW(), 6, j.tr("Shipment Outstanding"), "", 1, "C", false, 0, "")
	j.pdf.Ln(2.5)
	j.drawRow(j.header, "B", true)
}

// DecodeRow draws one row.
func (j *ShipmentOutstandingJob) DecodeRow(dec *json.Decoder) error {
	j.start()
	j.rows++
	var r ShipmentOutstandingRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.grandTotal = j.grandTotal.Add(r.GrandTotal.Decimal)
	j.payTotal = j.payTotal.Add(r.Pay.Decimal)
	j.drawRow([]string{
		fmt.Sprint(j.rows), string(r.ShippingID), pdfkit.FormatDate(r.ShippingDate, "02-01-2006"),
		string(r.ID), pdfkit.FormatDate(r.Tgl, "02-01-2006"),
		r.TransactionType, r.SourceName, r.WarehouseName, r.NmAcc6, r.Customer,
		eu(r.GrandTotal), eu(r.Pay), eu(r.Balance), r.AreaName,
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *ShipmentOutstandingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "shipment-outstanding.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *ShipmentOutstandingJob) Disposition() string { return biayaDisposition(j.meta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *ShipmentOutstandingJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	if j.rows == 0 {
		j.pdf.Ln(1)
		j.pdf.SetFont(j.font.Family, "", biayaFontPt+1)
		j.pdf.CellFormat(j.tableW(), 5, j.tr("Data tidak ditemukan"), "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.drawSpanRow(9, 2, []string{
		"", "Total", pdfkit.FormatDecimalEU(j.grandTotal), pdfkit.FormatDecimalEU(j.payTotal), "", "",
	}, "B")
	return j.pdf.Output(w)
}
