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

const (
	slMarginL = 7.5
	slMarginT = 8.0
	slMarginR = 7.5
	slMarginB = 11.0
)

var slBaseColWidths = [16]float64{
	15.5, 15.5, 21.0, 17.0, 27.5, 20.0, 15.0, 17.5,
	10.5, 11.5, 18.0, 18.0, 19.5, 18.0, 18.0, 19.5,
}

var slColHeaders = [10]string{
	"Date", "Approximate Code", "Account Name", "Journal ID", "Description",
	"Remark Detail", "Transaction ID", "Journal Transaction ID", "Currency", "Rate",
}

var slColAligns = [16]string{
	"C", "C", "L", "L", "L", "L", "C", "C",
	"C", "R", "R", "R", "R", "R", "R", "R",
}

// SubsidiaryLedgerJob streams pre-sorted ERP rows into the 16-column Subsidiary Ledger Report MU PDF.
type SubsidiaryLedgerJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   model.ReportMeta
	colW   [16]float64
	tableW float64
	fontPt float64
	lineH  float64
	minH   float64

	inAccountTable bool
	hasStarted     bool
	curNmAcc       string
	curNoAcc4      string
	rowInGroup     int

	runBalMu      decimal.Decimal
	runBalIDR     decimal.Decimal
	totalDebetMu  decimal.Decimal
	totalCreditMu decimal.Decimal
	totalDebet    decimal.Decimal
	totalCredit   decimal.Decimal
}

// NewSubsidiaryLedgerJob creates a fresh streaming PDF renderer job with the given font config.
func NewSubsidiaryLedgerJob(font pdfkit.FontConfig) *SubsidiaryLedgerJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SubsidiaryLedgerJob{font: font}
}

// InitMeta unmarshals, validates, and initializes the PDF document from JSON metadata.
func (j *SubsidiaryLedgerJob) InitMeta(raw json.RawMessage) error {
	var meta model.ReportMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
	}
	if err := meta.NormalizeAndValidate(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return j.OnMeta(meta)
}

// DecodeRow decodes a single LedgerRow from dec and renders it into the PDF.
func (j *SubsidiaryLedgerJob) DecodeRow(dec *json.Decoder) error {
	var row model.LedgerRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.OnRow(row)
}

// Filename returns the sanitized Content-Disposition filename for this report.
func (j *SubsidiaryLedgerJob) Filename() string {
	fallback := fmt.Sprintf(
		"subsidiary_ledger_%s_%s.pdf",
		strings.ReplaceAll(j.meta.SDate, "-", ""),
		strings.ReplaceAll(j.meta.Date, "-", ""),
	)
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, fallback)
}

// Disposition returns the Content-Disposition type ("inline" or "attachment").
func (j *SubsidiaryLedgerJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// OnMeta configures paper size, column scaling, page headers, footer, and renders the page-1 header.
func (j *SubsidiaryLedgerJob) OnMeta(meta model.ReportMeta) error {
	j.meta = meta

	pdf, tr, err := pdfkit.NewPDF(meta.Orientation, meta.Paper, slMarginL, slMarginT, slMarginR, slMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - slMarginL - slMarginR
	scale := j.tableW / 282.0
	for i, w := range slBaseColWidths {
		j.colW[i] = w * scale
	}
	if j.tableW >= 340 {
		j.fontPt, j.lineH, j.minH = 7.2, 3.8, 5.2
	} else {
		j.fontPt, j.lineH, j.minH = 5.6, 3.0, 4.4
	}

	pdf.SetHeaderFunc(func() {
		if j.inAccountTable {
			j.drawTableHeader()
		}
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 6.5, j.tableW, "")
	})

	pdf.AddPage()
	if err := j.drawReportHeader(); err != nil {
		return err
	}
	return pdf.Error()
}

// OnRow handles (nm_acc, no_acc4) account grouping, running balances, and multi-line rows.
func (j *SubsidiaryLedgerJob) OnRow(row model.LedgerRow) error {
	noAcc4 := string(row.NoAcc4)
	if !j.hasStarted {
		j.hasStarted = true
		j.startAccount(row)
	} else if row.NmAcc != j.curNmAcc || noAcc4 != j.curNoAcc4 {
		j.drawAccountSubtotal()
		j.inAccountTable = false
		j.resetGroupAccumulators()
		j.startAccount(row)
	}

	if j.rowInGroup == 0 {
		if strings.EqualFold(strings.TrimSpace(row.CurrencyName), "IDR") {
			j.runBalMu = decimal.Zero
		} else {
			j.runBalMu = row.BalanceCurrency.Decimal
		}
		j.runBalIDR = row.Balance.Decimal
	}

	j.runBalMu = j.runBalMu.Add(row.DebetMu.Decimal).Sub(row.CreditMu.Decimal)
	j.runBalIDR = j.runBalIDR.Add(row.Debet.Decimal).Sub(row.Credit.Decimal)
	j.totalDebetMu = j.totalDebetMu.Add(row.DebetMu.Decimal)
	j.totalCreditMu = j.totalCreditMu.Add(row.CreditMu.Decimal)
	j.totalDebet = j.totalDebet.Add(row.Debet.Decimal)
	j.totalCredit = j.totalCredit.Add(row.Credit.Decimal)

	j.drawDataRow(row)
	j.rowInGroup++
	return j.pdf.Error()
}

// RenderTo flushes the last account subtotal and streams the PDF bytes to w.
func (j *SubsidiaryLedgerJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.hasStarted {
		j.drawAccountSubtotal()
		j.inAccountTable = false
	} else {
		j.pdf.SetFont(j.font.Family, "I", 8)
		j.pdf.CellFormat(j.tableW, 8, "No transactions found for the selected period.", "1", 1, "C", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *SubsidiaryLedgerJob) resetGroupAccumulators() {
	j.rowInGroup = 0
	j.runBalMu = decimal.Zero
	j.runBalIDR = decimal.Zero
	j.totalDebetMu = decimal.Zero
	j.totalCreditMu = decimal.Zero
	j.totalDebet = decimal.Zero
	j.totalCredit = decimal.Zero
}

func (j *SubsidiaryLedgerJob) startAccount(row model.LedgerRow) {
	j.curNmAcc = row.NmAcc
	j.curNoAcc4 = string(row.NoAcc4)

	j.ensureSpace(6 + 10 + j.minH)
	j.pdf.Ln(2.5)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt+2.8)
	j.pdf.CellFormat(j.tableW, 5.5, j.tr(j.curNmAcc), "", 1, "C", false, 0, "")
	j.drawTableHeader()
	j.inAccountTable = true
}

func (j *SubsidiaryLedgerJob) drawReportHeader() error {
	y0 := j.pdf.GetY()
	logoW := j.tableW * 0.16
	titleW := j.tableW * 0.56
	filterW := j.tableW - logoW - titleW
	bottomY := y0 + 12

	drawnH, err := pdfkit.DrawLogo(j.pdf, j.meta.Logo, slMarginL, y0, logoW-2, 14.0)
	if err != nil {
		return fmt.Errorf("%w: invalid logo: %v", model.ErrInvalidPayload, err)
	}
	if y0+drawnH > bottomY {
		bottomY = y0 + drawnH
	}

	j.pdf.SetXY(slMarginL+logoW, y0+2)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt+5.0)
	j.pdf.CellFormat(titleW, 7, j.tr(j.meta.ReportTitle), "", 0, "C", false, 0, "")

	fx := slMarginL + logoW + titleW
	j.pdf.SetFont(j.font.Family, "", j.fontPt+1.0)
	j.pdf.SetXY(fx, y0+1)
	period := fmt.Sprintf("%s to %s", pdfkit.FormatDisplayDate(j.meta.SDate), pdfkit.FormatDisplayDate(j.meta.Date))
	j.pdf.CellFormat(11, 4, "Period", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(3, 4, ":", "", 0, "C", false, 0, "")
	j.pdf.CellFormat(filterW-14, 4, j.tr(period), "", 1, "L", false, 0, "")

	j.pdf.SetX(fx)
	j.pdf.CellFormat(11, 4, "Slip", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(3, 4, ":", "", 0, "C", false, 0, "")
	j.pdf.MultiCell(filterW-14, 3.8, j.tr(j.slipDisplayText()), "", "L", false)
	if j.pdf.GetY() > bottomY {
		bottomY = j.pdf.GetY()
	}

	j.pdf.SetY(bottomY + 2)
	return nil
}

func (j *SubsidiaryLedgerJob) slipDisplayText() string {
	if strings.TrimSpace(j.meta.Slip) != "" {
		return j.meta.Slip
	}
	if j.meta.CountAcc == 0 || len(j.meta.NameAcc) == 0 {
		return "All"
	}
	if len(j.meta.NameAcc) == 1 {
		return j.meta.NameAcc[0]
	}
	return "- " + strings.Join(j.meta.NameAcc, "\n- ")
}

func (j *SubsidiaryLedgerJob) drawTableHeader() {
	const topH = 4.6
	const subH = 4.4
	const fullH = topH + subH

	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	x0, y0 := slMarginL, j.pdf.GetY()
	curX := x0
	isUTF8 := j.font.UTF8FontPath != ""

	for i := 0; i < 10; i++ {
		w := j.colW[i]
		j.pdf.Rect(curX, y0, w, fullH, "D")
		lines := pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, slColHeaders[i], w-1.2)
		textH := float64(len(lines)) * j.lineH
		startY := y0 + (fullH-textH)/2
		for li, line := range lines {
			j.pdf.SetXY(curX+0.6, startY+float64(li)*j.lineH)
			j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, "C", false, 0, "")
		}
		curX += w
	}

	muW := j.colW[10] + j.colW[11] + j.colW[12]
	idrW := j.colW[13] + j.colW[14] + j.colW[15]

	j.pdf.SetXY(curX, y0)
	j.pdf.CellFormat(muW, topH, "MU", "1", 0, "C", false, 0, "")
	j.pdf.CellFormat(idrW, topH, "IDR", "1", 1, "C", false, 0, "")

	j.pdf.SetXY(curX, y0+topH)
	subLabels := [6]string{"Debet", "Credit", "Balance", "Debet", "Credit", "Balance"}
	for i, lbl := range subLabels {
		j.pdf.CellFormat(j.colW[10+i], subH, lbl, "1", 0, "C", false, 0, "")
	}
	j.pdf.SetXY(x0, y0+fullH)
}

func (j *SubsidiaryLedgerJob) drawDataRow(row model.LedgerRow) {
	curr := row.CurrencyName
	rate := pdfkit.FormatDecimal(row.Rate.Decimal)
	debMu := pdfkit.FormatDecimal(row.DebetMu.Decimal)
	credMu := pdfkit.FormatDecimal(row.CreditMu.Decimal)
	debIDR := pdfkit.FormatDecimal(row.Debet.Decimal)
	credIDR := pdfkit.FormatDecimal(row.Credit.Decimal)
	if j.rowInGroup == 0 {
		curr, rate = "", ""
		debMu, credMu, debIDR, credIDR = "0.00", "0.00", "0.00", "0.00"
	}

	vals := [16]string{
		pdfkit.FormatDisplayDate(row.JournalDate),
		string(row.NoAcc4),
		row.NmAcc,
		string(row.JournalID),
		row.Description,
		row.Notes,
		string(row.TransactionID),
		string(row.JournalTransactionID),
		curr,
		rate,
		debMu,
		credMu,
		pdfkit.FormatAccounting(j.runBalMu),
		debIDR,
		credIDR,
		pdfkit.FormatAccounting(j.runBalIDR),
	}

	j.pdf.SetFont(j.font.Family, "", j.fontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var cellLines [16][]string
	maxLines := 1
	for i, v := range vals {
		lines := pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-1.2)
		cellLines[i] = lines
		if len(lines) > maxLines {
			maxLines = len(lines)
		}
	}

	rowH := float64(maxLines)*j.lineH + 1.4
	if rowH < j.minH {
		rowH = j.minH
	}
	j.ensureSpace(rowH)

	x0, y0 := slMarginL, j.pdf.GetY()
	curX := x0
	for i := 0; i < 16; i++ {
		w := j.colW[i]
		lines := cellLines[i]
		if len(lines) == 1 {
			j.pdf.SetXY(curX, y0)
			j.pdf.CellFormat(w, rowH, lines[0], "1", 0, slColAligns[i], false, 0, "")
		} else {
			j.pdf.Rect(curX, y0, w, rowH, "D")
			for li, line := range lines {
				j.pdf.SetXY(curX+0.6, y0+0.7+float64(li)*j.lineH)
				j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, slColAligns[i], false, 0, "")
			}
		}
		curX += w
	}
	j.pdf.SetXY(x0, y0+rowH)
}

func (j *SubsidiaryLedgerJob) drawAccountSubtotal() {
	j.ensureSpace(j.minH)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)

	leftW := 0.0
	for i := 0; i < 10; i++ {
		leftW += j.colW[i]
	}

	j.pdf.SetX(slMarginL)
	j.pdf.CellFormat(leftW, j.minH, "", "1", 0, "C", false, 0, "")
	j.pdf.CellFormat(j.colW[10], j.minH, pdfkit.FormatDecimal(j.totalDebetMu), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[11], j.minH, pdfkit.FormatDecimal(j.totalCreditMu), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[12], j.minH, "", "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[13], j.minH, pdfkit.FormatDecimal(j.totalDebet), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[14], j.minH, pdfkit.FormatDecimal(j.totalCredit), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[15], j.minH, "", "1", 1, "R", false, 0, "")
}

func (j *SubsidiaryLedgerJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-slMarginB {
		j.pdf.AddPage()
	}
}
