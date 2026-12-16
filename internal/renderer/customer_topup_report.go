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

// CustomerTopUpMeta carries the period and payment label. The API body uses camelCase names.
type CustomerTopUpMeta struct {
	model.ReportMeta
	StartDate model.FlexString `json:"startDate"`
	EndDate   model.FlexString `json:"endDate"`
	Payment   string           `json:"payment"`
}

// CustomerTopUpRow is one line of sp_rpt_a_customerTopUp (detail) or sp_rpt_a_customerTopUpSummary.
// The summary SP has no tipetransaksi/dp_percentage; they stay empty there.
type CustomerTopUpRow struct {
	Type         string            `json:"type"`
	TipeTrans    string            `json:"tipetransaksi"`
	ID           model.FlexString  `json:"id"`
	CustomerID   model.FlexString  `json:"customer_id"`
	NmAcc6       string            `json:"nm_acc6"`
	Date         string            `json:"date"`
	TaxNumber    string            `json:"tax_number"`
	DPP          model.FlexDecimal `json:"DPP"`
	PPn          model.FlexDecimal `json:"PPn"`
	GrandTotal   model.FlexDecimal `json:"grandtotal"`
	DPPercentage model.FlexDecimal `json:"dp_percentage"`
}

type topUpTotals struct{ dpp, ppn, grand decimal.Decimal }

func (t *topUpTotals) add(r CustomerTopUpRow) {
	t.dpp = t.dpp.Add(r.DPP.Decimal)
	t.ppn = t.ppn.Add(r.PPn.Decimal)
	t.grand = t.grand.Add(r.GrandTotal.Decimal)
}

func (t topUpTotals) amounts() []string {
	return []string{pdfkit.FormatDecimalEU(t.dpp), pdfkit.FormatDecimalEU(t.ppn), pdfkit.FormatDecimalEU(t.grand)}
}

func topUpPeriod(m CustomerTopUpMeta) string {
	return fmt.Sprintf("%s - %s",
		pdfkit.FormatDate(string(m.StartDate), "02-01-2006"),
		pdfkit.FormatDate(string(m.EndDate), "02-01-2006"))
}

// topUpDate keeps the SP's d/m/Y value but uses dashes like the old blade.
func topUpDate(s string) string { return strings.ReplaceAll(s, "/", "-") }

// CustomerTopUpJob renders both variants. Detail adds type/customer grouping with subtotals.
type CustomerTopUpJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	detail  bool
	meta    CustomerTopUpMeta
	rows    int

	grand    topUpTotals
	customer topUpTotals
	typ      topUpTotals
	lastType string
	lastCust string

	heading string
	info    [][2]string
}

// start draws the left-aligned title and label/value lines like the old blade, then the table header.
func (j *CustomerTopUpJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 10)
	j.pdf.CellFormat(j.tableW(), 6, j.tr(j.heading), "", 1, "L", false, 0, "")
	j.pdf.Ln(1)
	j.pdf.SetFont(j.font.Family, "", 9)
	for _, kv := range j.info {
		j.pdf.SetX(biayaMargin + 1)
		j.pdf.CellFormat(41.6, 5, j.tr(kv[0]), "", 0, "L", false, 0, "")
		j.pdf.CellFormat(5.9, 5, ":", "", 0, "L", false, 0, "")
		j.pdf.CellFormat(0, 5, j.tr(kv[1]), "", 1, "L", false, 0, "")
	}
	j.pdf.Ln(1.5)
	j.drawRow(j.header, "B", true)
}

// drawEmpty shows the message without a box, like the old blade.
func (j *CustomerTopUpJob) drawEmpty() {
	j.start()
	j.pdf.Ln(1)
	j.pdf.SetFont(j.font.Family, "", biayaFontPt)
	j.pdf.CellFormat(j.tableW(), 5, "Data tidak ditemukan", "", 1, "C", false, 0, "")
}

// NewCustomerTopUpSummaryJob creates the flat summary report.
func NewCustomerTopUpSummaryJob(font pdfkit.FontConfig) *CustomerTopUpJob {
	return newCustomerTopUpJob(font, false)
}

// NewCustomerTopUpDetailJob creates the grouped detail report.
func NewCustomerTopUpDetailJob(font pdfkit.FontConfig) *CustomerTopUpJob {
	return newCustomerTopUpJob(font, true)
}

func newCustomerTopUpJob(font pdfkit.FontConfig, detail bool) *CustomerTopUpJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &CustomerTopUpJob{fontCfg: font, detail: detail}
}

// InitMeta decodes meta and prepares the PDF.
func (j *CustomerTopUpJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	j.info = [][2]string{{"Periode", topUpPeriod(j.meta)}}
	if j.detail {
		j.heading = "Outstanding TopUp Sales Order"
		j.info = append(j.info, [2]string{"Payment Type", j.meta.Payment})
		return j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg,
			[]float64{0.11, 0.08, 0.19, 0.07, 0.12, 0.10, 0.05, 0.09, 0.09, 0.10}, 7,
			[]string{"ID", "Customer ID", "Customer Name", "Date", "Payment Type", "Tax Number", "DP %", "DPP", "PPn", "Grand Total"},
			nil)
	}
	j.heading = "Report Customer Top Up Summary"
	return j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg,
		[]float64{0.11, 0.09, 0.21, 0.08, 0.11, 0.10, 0.10, 0.10, 0.10}, 6,
		[]string{"CBD ID", "Customer ID", "Customer Name", "CBD Date", "CBD Type", "Tax Number", "DPP", "PPn", "Grand Total"},
		nil)
}

// DecodeRow draws one row. Detail also closes the previous customer/type group when it changes.
func (j *CustomerTopUpJob) DecodeRow(dec *json.Decoder) error {
	var row CustomerTopUpRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.start()
	j.rows++
	j.grand.add(row)
	if !j.detail {
		j.drawRow(append([]string{
			string(row.ID), string(row.CustomerID), row.NmAcc6, topUpDate(row.Date), row.Type, row.TaxNumber,
		}, topUpTotals{row.DPP.Decimal, row.PPn.Decimal, row.GrandTotal.Decimal}.amounts()...), "", false)
		return j.pdf.Error()
	}

	cust := string(row.CustomerID)
	if j.rows > 1 && (row.Type != j.lastType || cust != j.lastCust) {
		j.closeCustomer()
		if row.Type != j.lastType {
			j.closeType()
		}
	}
	if j.rows == 1 || row.Type != j.lastType {
		j.drawRow([]string{row.Type, "", "", "", "", "", "", "", "", ""}, "B", false)
	}
	j.lastType, j.lastCust = row.Type, cust
	// Same as the Excel export: cbd rows are listed but not summed.
	if row.TipeTrans != "cbd" {
		j.customer.add(row)
		j.typ.add(row)
	}

	dp := ""
	if row.Type == "Down Payment" {
		dp = pdfkit.FormatDecimalEU(row.DPPercentage.Decimal)
	}
	j.drawRow(append([]string{
		string(row.ID), cust, row.NmAcc6, topUpDate(row.Date), row.Type, row.TaxNumber, dp,
	}, topUpTotals{row.DPP.Decimal, row.PPn.Decimal, row.GrandTotal.Decimal}.amounts()...), "", false)
	return j.pdf.Error()
}

func (j *CustomerTopUpJob) totalRow(label string, t topUpTotals) {
	j.drawRow(append([]string{"", "", "", "", "", label, ""}, t.amounts()...), "B", false)
}

func (j *CustomerTopUpJob) closeCustomer() {
	j.totalRow("Total", j.customer)
	j.customer = topUpTotals{}
}

func (j *CustomerTopUpJob) closeType() {
	j.totalRow("Summary Total", j.typ)
	j.typ = topUpTotals{}
}

// Filename returns the sanitized Content-Disposition filename.
func (j *CustomerTopUpJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "customer-top-up.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *CustomerTopUpJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo closes the last groups, draws the grand total (or the empty message) and writes the PDF.
func (j *CustomerTopUpJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rows == 0 {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	if j.detail {
		j.closeCustomer()
		j.closeType()
	}
	if !j.detail {
		j.drawRow(append([]string{"", "", "", "", "", "Grand Total"}, j.grand.amounts()...), "B", false)
	}
	return j.pdf.Output(w)
}
