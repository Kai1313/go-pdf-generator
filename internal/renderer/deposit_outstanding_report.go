package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// DepositCbd is one unallocated top up (cbd_type 3) that funds the deposit.
type DepositCbd struct {
	CbdDate    string            `json:"cbd_date"`
	GrandTotal model.FlexDecimal `json:"grandtotal"`
}

// DepositOutstandingMeta carries the end date and the small cbd list (top-level field).
type DepositOutstandingMeta struct {
	model.ReportMeta
	EndDate model.FlexString `json:"endDate"`
	Cbd     []DepositCbd     `json:"cbd"`
}

// DepositOutstandingRow is one line of sp_rpt_a_custTopUp.
type DepositOutstandingRow struct {
	SalesOrderID   model.FlexString  `json:"sales_order_id"`
	SalesOrderDate string            `json:"sales_order_date"`
	ModID          model.FlexString  `json:"mod_id"`
	ModDate        string            `json:"mod_date"`
	InvoiceID      model.FlexString  `json:"InvoiceID"`
	InvoiceDate    string            `json:"invoice_date"`
	Total          model.FlexDecimal `json:"Total"`
	NmAcc6         string            `json:"nm_acc6"`
}

const (
	depositMargin = 10.0
	depositFontPt = 6.0
	depositLineH  = 4.2
	// Columns from depositTextCols on are numbers: right-aligned, shrunk to fit.
	depositTextCols = 6
)

var (
	depositRatios = []float64{0.137, 0.161, 0.073, 0.098, 0.093, 0.121, 0.122, 0.117, 0.078}
	depositHeader = []string{"Sales Order ID", "Sales Order Date", "MOD ID", "MOD Date", "Invoice ID", "Invoice Date", "Total Invoice", "Sisa Top Up", "Deposit"}
)

// DepositOutstandingJob follows the Excel export logic: each invoice takes the first cbd dated on or
// before it as Deposit, and Sisa Top Up is a running balance starting from the opening cbd.
type DepositOutstandingJob struct {
	pdf     *fpdf.Fpdf
	tr      func(string) string
	widths  []float64
	fontCfg pdfkit.FontConfig
	meta    DepositOutstandingMeta
	rows    int

	cbd        []DepositCbd
	saldoAwal  decimal.Decimal
	sisa       decimal.Decimal
	totalInv   decimal.Decimal
	totalDepos decimal.Decimal
}

// NewDepositOutstandingJob creates the report job.
func NewDepositOutstandingJob(font pdfkit.FontConfig) *DepositOutstandingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &DepositOutstandingJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *DepositOutstandingJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	j.cbd = append([]DepositCbd(nil), j.meta.Cbd...)
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, depositMargin, depositMargin, depositMargin, depositMargin, j.fontCfg)
	if err != nil {
		return err
	}
	pageW, _ := pdf.GetPageSize()
	j.widths = make([]float64, len(depositRatios))
	for i, r := range depositRatios {
		j.widths[i] = r * (pageW - 2*depositMargin)
	}
	j.pdf, j.tr = pdf, tr
	return pdf.Error()
}

func (j *DepositOutstandingJob) tableW() float64 {
	w := 0.0
	for _, c := range j.widths {
		w += c
	}
	return w
}

func (j *DepositOutstandingJob) ensureRoom(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-depositMargin {
		j.pdf.AddPage()
		j.drawRow(depositHeader, "B", true)
	}
}

func (j *DepositOutstandingJob) drawRow(cells []string, style string, header bool) {
	j.pdf.SetFont(j.fontCfg.Family, style, depositFontPt)
	isUTF8 := j.fontCfg.UTF8FontPath != ""
	lines := make([][]string, len(cells))
	maxLines := 1
	for i, c := range cells {
		if i < depositTextCols || header {
			lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, c, j.widths[i]-2)
		} else {
			lines[i] = []string{c}
		}
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*depositLineH + 0.8
	if !header {
		j.ensureRoom(h)
	}
	x0, y0 := depositMargin, j.pdf.GetY()
	x := x0
	for i, ls := range lines {
		w := j.widths[i]
		j.pdf.Rect(x, y0, w, h, "D")
		align := "L"
		if header {
			align = "C"
		} else if i >= depositTextCols {
			align = "R"
			// Numbers cannot wrap, so shrink the font until the value fits.
			size := depositFontPt
			for size > 4 {
				j.pdf.SetFont(j.fontCfg.Family, style, size)
				if j.pdf.GetStringWidth(ls[0]) <= w-2.5 {
					break
				}
				size -= 0.25
			}
		}
		top := y0 + (h-float64(len(ls))*depositLineH)/2
		for k, t := range ls {
			j.pdf.SetXY(x+1, top+float64(k)*depositLineH)
			j.pdf.CellFormat(w-2, depositLineH, t, "", 0, align, false, 0, "")
		}
		j.pdf.SetFont(j.fontCfg.Family, style, depositFontPt)
		x += w
	}
	j.pdf.SetXY(x0, y0+h)
}

func (j *DepositOutstandingJob) startPage() {
	j.pdf.AddPage()
	j.pdf.SetFont(j.fontCfg.Family, "B", 10)
	j.pdf.CellFormat(j.tableW(), 6, "Deposit Outstanding", "", 1, "L", false, 0, "")
	j.pdf.Ln(1)
	j.pdf.SetFont(j.fontCfg.Family, "", 9)
	j.pdf.SetX(depositMargin + 1)
	j.pdf.CellFormat(38.5, 5, "Periode", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(0, 5, j.tr(": 31-12-2017 to "+pdfkit.FormatDate(string(j.meta.EndDate), "02-01-2006")), "", 1, "L", false, 0, "")
	j.pdf.Ln(1.5)
}

// openingLine mirrors the first Excel row: customer name and, when an earlier cbd exists, the opening top up.
func (j *DepositOutstandingJob) openingLine(name string, label string, amount string) {
	j.pdf.SetFont(j.fontCfg.Family, "", depositFontPt)
	x := depositMargin
	cells := []string{name, "", "", "", "", "", "", label, amount}
	for i, c := range cells {
		align := "L"
		if i == 8 {
			align = "R"
		}
		j.pdf.SetXY(x+1, j.pdf.GetY())
		j.pdf.CellFormat(j.widths[i]-2, depositLineH, j.tr(c), "", 0, align, false, 0, "")
		x += j.widths[i]
	}
	j.pdf.SetXY(depositMargin, j.pdf.GetY()+depositLineH+1)
}

// DecodeRow draws one invoice row.
func (j *DepositOutstandingJob) DecodeRow(dec *json.Decoder) error {
	var row DepositOutstandingRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.rows++
	if j.rows == 1 {
		j.startPage()
		label, amount := "", ""
		if len(j.cbd) > 0 && j.cbd[0].CbdDate < row.InvoiceDate {
			j.saldoAwal = j.cbd[0].GrandTotal.Decimal
			label, amount = "TOP UP Desember 2017", pdfkit.FormatDecimalEU(j.saldoAwal)
			j.cbd = j.cbd[1:]
		}
		j.sisa = j.saldoAwal
		j.openingLine(row.NmAcc6, label, amount)
		j.drawRow(depositHeader, "B", true)
	}

	deposit, hasDeposit := decimal.Zero, false
	for i, c := range j.cbd {
		if c.CbdDate == row.InvoiceDate || c.CbdDate < row.InvoiceDate {
			deposit, hasDeposit = c.GrandTotal.Decimal, true
			j.cbd = append(j.cbd[:i:i], j.cbd[i+1:]...)
			break
		}
	}
	j.sisa = j.sisa.Sub(row.Total.Decimal).Add(deposit)
	j.totalInv = j.totalInv.Add(row.Total.Decimal)
	j.totalDepos = j.totalDepos.Add(deposit)

	depText := ""
	if hasDeposit {
		depText = pdfkit.FormatDecimalEU(deposit)
	}
	j.drawRow([]string{
		string(row.SalesOrderID), pdfkit.FormatDate(row.SalesOrderDate, "02-01-2006"),
		string(row.ModID), pdfkit.FormatDate(row.ModDate, "02-01-2006"),
		string(row.InvoiceID), pdfkit.FormatDate(row.InvoiceDate, "02-01-2006"),
		pdfkit.FormatDecimalEU(row.Total.Decimal), pdfkit.FormatDecimalEU(j.sisa), depText,
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *DepositOutstandingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "deposit-outstanding.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *DepositOutstandingJob) Disposition() string { return dispositionOf(j.meta.ReportMeta) }

// RenderTo draws the grand total (or the empty message) and writes the PDF.
func (j *DepositOutstandingJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rows == 0 {
		j.startPage()
		j.drawRow(depositHeader, "B", true)
		j.pdf.Ln(1)
		j.pdf.SetFont(j.fontCfg.Family, "", depositFontPt)
		j.pdf.CellFormat(j.tableW(), 5, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.drawRow([]string{"", "", "", "", "", "GRAND TOTAL",
		pdfkit.FormatDecimalEU(j.totalInv), pdfkit.FormatDecimalEU(j.sisa),
		pdfkit.FormatDecimalEU(j.totalDepos.Add(j.saldoAwal))}, "B", false)
	return j.pdf.Output(w)
}

func dispositionOf(m model.ReportMeta) string {
	if m.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}
