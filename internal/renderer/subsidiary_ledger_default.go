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

// Widths sum to 282 mm (A4 landscape usable width); scaled for other papers.
var sldBaseColWidths = [11]float64{16, 18, 28, 22, 52, 38, 22, 22, 20, 20, 24}

var sldColHeaders = [11]string{
	"Date", "Approximate Code", "Account Name", "Journal ID", "Description", "Notes",
	"Transaction ID", "Journal Transaction ID", "Debet", "Credit", "Balance",
}

var sldColAligns = [11]string{"C", "C", "L", "L", "L", "L", "C", "C", "R", "R", "R"}

// SubsidiaryLedgerDefaultJob streams ledger rows into the plain 11-column Subsidiary Ledger
// PDF. It mirrors the legacy blade report: no logo, no MU columns, EU number format.
type SubsidiaryLedgerDefaultJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   model.ReportMeta
	colW   [11]float64
	tableW float64
	fontPt float64
	lineH  float64
	minH   float64

	hasStarted  bool
	curNmAcc    string
	curNoAcc4   string
	runBal      decimal.Decimal
	totalDebet  decimal.Decimal
	totalCredit decimal.Decimal
}

// NewSubsidiaryLedgerDefaultJob creates a fresh streaming renderer job.
func NewSubsidiaryLedgerDefaultJob(font pdfkit.FontConfig) *SubsidiaryLedgerDefaultJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SubsidiaryLedgerDefaultJob{font: font}
}

// InitMeta decodes and validates metadata, then prepares the PDF.
func (j *SubsidiaryLedgerDefaultJob) InitMeta(raw json.RawMessage) error {
	var meta model.ReportMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
	}
	// Dates are not printed in this variant, so only common defaults are required.
	if err := meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return j.OnMeta(meta)
}

// DecodeRow decodes one LedgerRow from dec and renders it.
func (j *SubsidiaryLedgerDefaultJob) DecodeRow(dec *json.Decoder) error {
	var row model.LedgerRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.OnRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *SubsidiaryLedgerDefaultJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "subsidiary_ledger.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *SubsidiaryLedgerDefaultJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// OnMeta sets up paper, column widths, and the repeating header/footer.
func (j *SubsidiaryLedgerDefaultJob) OnMeta(meta model.ReportMeta) error {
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
	for i, w := range sldBaseColWidths {
		j.colW[i] = w * scale
	}
	if j.tableW >= 340 {
		j.fontPt, j.lineH, j.minH = 7.2, 3.8, 5.2
	} else {
		j.fontPt, j.lineH, j.minH = 5.6, 3.0, 4.4
	}

	// Header func runs on every AddPage, so the column header repeats without extra tracking.
	pdf.SetHeaderFunc(func() {
		if j.pdf.PageNo() == 1 {
			j.pdf.SetFont(j.font.Family, "B", j.fontPt+5.0)
			j.pdf.CellFormat(j.tableW, 7, "Subsidiary Ledger Report", "", 1, "C", false, 0, "")
			j.pdf.Ln(2)
		}
		j.drawTableHeader()
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 6.5, j.tableW, "")
	})
	pdf.AddPage()
	return pdf.Error()
}

// OnRow groups by (nm_acc, no_acc4) and keeps a running balance per group.
func (j *SubsidiaryLedgerDefaultJob) OnRow(row model.LedgerRow) error {
	noAcc4 := string(row.NoAcc4)
	if !j.hasStarted {
		j.hasStarted = true
		j.curNmAcc, j.curNoAcc4 = row.NmAcc, noAcc4
	} else if row.NmAcc != j.curNmAcc || noAcc4 != j.curNoAcc4 {
		j.drawSubtotal()
		j.runBal, j.totalDebet, j.totalCredit = decimal.Zero, decimal.Zero, decimal.Zero
		j.curNmAcc, j.curNoAcc4 = row.NmAcc, noAcc4
	}

	// Initial-balance rows carry zero debet/credit; the legacy report hides them and
	// starts the balance from zero instead of using the "balance" column.
	if row.Debet.IsZero() && row.Credit.IsZero() {
		return nil
	}

	j.runBal = j.runBal.Add(row.Debet.Decimal).Sub(row.Credit.Decimal)
	j.totalDebet = j.totalDebet.Add(row.Debet.Decimal)
	j.totalCredit = j.totalCredit.Add(row.Credit.Decimal)
	j.drawDataRow(row)
	return j.pdf.Error()
}

// RenderTo flushes the last subtotal and writes the PDF.
func (j *SubsidiaryLedgerDefaultJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.hasStarted {
		j.drawSubtotal()
	}
	return j.pdf.Output(w)
}

func (j *SubsidiaryLedgerDefaultJob) drawTableHeader() {
	const fullH = 9.0
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	y0 := j.pdf.GetY()
	curX := slMarginL
	for i, h := range sldColHeaders {
		w := j.colW[i]
		j.pdf.Rect(curX, y0, w, fullH, "D")
		lines := pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, h, w-1.2)
		startY := y0 + (fullH-float64(len(lines))*j.lineH)/2
		for li, line := range lines {
			j.pdf.SetXY(curX+0.6, startY+float64(li)*j.lineH)
			j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, "C", false, 0, "")
		}
		curX += w
	}
	j.pdf.SetXY(slMarginL, y0+fullH)
}

func (j *SubsidiaryLedgerDefaultJob) drawDataRow(row model.LedgerRow) {
	vals := [11]string{
		pdfkit.FormatDate(row.JournalDate, "02-01-2006"),
		string(row.NoAcc4),
		row.NmAcc,
		string(row.JournalID),
		row.Description,
		row.Notes,
		string(row.TransactionID),
		string(row.JournalTransactionID),
		pdfkit.FormatDecimalEU(row.Debet.Decimal),
		pdfkit.FormatDecimalEU(row.Credit.Decimal),
		pdfkit.FormatDecimalEU(j.runBal),
	}

	j.pdf.SetFont(j.font.Family, "", j.fontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var cellLines [11][]string
	maxLines := 1
	for i, v := range vals {
		cellLines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-1.2)
		if len(cellLines[i]) > maxLines {
			maxLines = len(cellLines[i])
		}
	}
	rowH := float64(maxLines)*j.lineH + 1.4
	if rowH < j.minH {
		rowH = j.minH
	}
	j.ensureSpace(rowH)

	y0 := j.pdf.GetY()
	curX := slMarginL
	for i := range vals {
		w := j.colW[i]
		lines := cellLines[i]
		if len(lines) == 1 {
			j.pdf.SetXY(curX, y0)
			j.pdf.CellFormat(w, rowH, lines[0], "1", 0, sldColAligns[i], false, 0, "")
		} else {
			j.pdf.Rect(curX, y0, w, rowH, "D")
			for li, line := range lines {
				j.pdf.SetXY(curX+0.6, y0+0.7+float64(li)*j.lineH)
				j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, sldColAligns[i], false, 0, "")
			}
		}
		curX += w
	}
	j.pdf.SetXY(slMarginL, y0+rowH)
}

// drawSubtotal is skipped when both sums are zero (e.g. a group with only initial balance).
func (j *SubsidiaryLedgerDefaultJob) drawSubtotal() {
	if j.totalDebet.IsZero() && j.totalCredit.IsZero() {
		return
	}
	j.ensureSpace(j.minH)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	leftW := 0.0
	for i := 0; i < 8; i++ {
		leftW += j.colW[i]
	}
	j.pdf.SetX(slMarginL)
	j.pdf.CellFormat(leftW, j.minH, "", "1", 0, "C", false, 0, "")
	j.pdf.CellFormat(j.colW[8], j.minH, pdfkit.FormatDecimalEU(j.totalDebet), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[9], j.minH, pdfkit.FormatDecimalEU(j.totalCredit), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[10], j.minH, "", "1", 1, "R", false, 0, "")
}

func (j *SubsidiaryLedgerDefaultJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-slMarginB {
		j.pdf.AddPage()
	}
}
