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
	jmMarginL = 7.5
	jmMarginT = 8.0
	jmMarginR = 7.5
	jmMarginB = 11.0
)

// Base column widths summing to 282.0mm (A4 Landscape with 7.5mm side margins).
var jmBaseColWidths = [15]float64{
	14.5, // 0: Date
	14.5, // 1: Approximate Code
	21.5, // 2: Account Name
	17.5, // 3: Department
	17.5, // 4: CoA 5
	20.0, // 5: Journal ID
	27.0, // 6: Description
	24.0, // 7: Notes
	16.0, // 8: Transaction ID
	17.5, // 9: Journal Transaction ID
	19.5, // 10: Debet
	19.5, // 11: Credit
	19.5, // 12: Balance
	15.5, // 13: User Record
	19.0, // 14: Record Time
}

var jmColHeaders = [15]string{
	"Date",
	"Approximate Code",
	"Account Name",
	"Department",
	"CoA 5",
	"Journal ID",
	"Description",
	"Notes",
	"Transaction ID",
	"Journal Transaction ID",
	"Debet",
	"Credit",
	"Balance",
	"User Record",
	"Record Time",
}

var jmColAligns = [15]string{
	"C", "C", "L", "L", "L", "C", "L", "L", "C", "C", "R", "R", "R", "L", "C",
}

// JournalMemorialRow represents one row in the Journal Memorial Report payload.
type JournalMemorialRow struct {
	JournalDate          string            `json:"journal_date"`
	NoAcc4               model.FlexString  `json:"no_acc4"`
	NmAcc                string            `json:"nm_acc"`
	Department           string            `json:"department"`
	NmAcc5               string            `json:"nm_acc5"`
	JournalID            model.FlexString  `json:"journal_id"`
	Description          string            `json:"Description"`
	Notes                string            `json:"Notes"`
	TransactionID        model.FlexString  `json:"transaction_id"`
	JournalTransactionID model.FlexString  `json:"journalTransactionID"`
	Debet                model.FlexDecimal `json:"debet"`
	Credit               model.FlexDecimal `json:"credit"`
	UserRecord           string            `json:"user_record"`
	DtRecord             string            `json:"dt_record"`
}

// JournalMemorialJob streams pre-sorted rows into the 15-column Journal Memorial Report PDF.
type JournalMemorialJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   model.ReportMeta
	colW   [15]float64
	tableW float64
	fontPt float64
	lineH  float64
	minH   float64

	hasSeenJournal bool
	hasPrintedRow  bool
	curJournalID   string
	groupDebet     decimal.Decimal
	groupCredit    decimal.Decimal
}

// NewJournalMemorialJob creates a fresh streaming Journal Memorial renderer job.
func NewJournalMemorialJob(font pdfkit.FontConfig) *JournalMemorialJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &JournalMemorialJob{font: font}
}

// InitMeta unmarshals, normalizes, and initializes the PDF document from JSON metadata.
func (j *JournalMemorialJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = "Journal Memorial Report"
	}
	return j.onMeta()
}

// DecodeRow decodes a single JournalMemorialRow from dec and renders it.
func (j *JournalMemorialJob) DecodeRow(dec *json.Decoder) error {
	var row JournalMemorialRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *JournalMemorialJob) Filename() string {
	fallback := "journal_memorial.pdf"
	if j.meta.SDate != "" && j.meta.Date != "" {
		fallback = fmt.Sprintf(
			"journal_memorial_%s_%s.pdf",
			strings.ReplaceAll(j.meta.SDate, "-", ""),
			strings.ReplaceAll(j.meta.Date, "-", ""),
		)
	}
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, fallback)
}

// Disposition returns "inline" or "attachment".
func (j *JournalMemorialJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo flushes the trailing journal subtotal and writes the PDF stream to w.
func (j *JournalMemorialJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if !j.groupDebet.IsZero() || !j.groupCredit.IsZero() {
		j.drawSubtotal()
	} else if !j.hasPrintedRow {
		j.pdf.SetFont(j.font.Family, "I", 8)
		j.pdf.CellFormat(j.tableW, 8, "No transactions found for the selected period.", "1", 1, "C", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *JournalMemorialJob) onMeta() error {
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, jmMarginL, jmMarginT, jmMarginR, jmMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - jmMarginL - jmMarginR
	scale := j.tableW / 282.0
	for i, w := range jmBaseColWidths {
		j.colW[i] = w * scale
	}
	if j.tableW >= 340 {
		j.fontPt, j.lineH, j.minH = 7.2, 3.8, 5.2
	} else {
		j.fontPt, j.lineH, j.minH = 5.6, 3.0, 4.4
	}

	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() > 1 {
			j.drawTableHeader()
		}
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 6.5, j.tableW, "")
	})

	pdf.AddPage()
	pdf.SetFont(j.font.Family, "B", j.fontPt+5.0)
	pdf.CellFormat(j.tableW, 7.5, j.tr(j.meta.ReportTitle), "", 1, "C", false, 0, "")
	pdf.Ln(1.5)
	j.drawTableHeader()
	return pdf.Error()
}

func (j *JournalMemorialJob) onRow(row JournalMemorialRow) error {
	jid := string(row.JournalID)
	if j.hasSeenJournal && j.curJournalID != "" && j.curJournalID != jid {
		if !j.groupDebet.IsZero() || !j.groupCredit.IsZero() {
			j.drawSubtotal()
		}
		j.groupDebet = decimal.Zero
		j.groupCredit = decimal.Zero
	}
	j.curJournalID = jid
	j.hasSeenJournal = true

	if row.Debet.Decimal.IsZero() && row.Credit.Decimal.IsZero() {
		return nil
	}

	j.hasPrintedRow = true
	j.groupDebet = j.groupDebet.Add(row.Debet.Decimal)
	j.groupCredit = j.groupCredit.Add(row.Credit.Decimal)
	bal := j.groupDebet.Sub(j.groupCredit)

	vals := [15]string{
		pdfkit.FormatDate(row.JournalDate, "02-01-2006"),
		string(row.NoAcc4),
		row.NmAcc,
		row.Department,
		row.NmAcc5,
		jid,
		row.Description,
		row.Notes,
		string(row.TransactionID),
		string(row.JournalTransactionID),
		pdfkit.FormatDecimalEU(row.Debet.Decimal),
		pdfkit.FormatDecimalEU(row.Credit.Decimal),
		pdfkit.FormatDecimalEU(bal),
		row.UserRecord,
		pdfkit.FormatDate(row.DtRecord, "02/01/2006 15:04:05"),
	}

	j.pdf.SetFont(j.font.Family, "", j.fontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var cellLines [15][]string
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

	x0, y0 := jmMarginL, j.pdf.GetY()
	curX := x0
	for i := 0; i < 15; i++ {
		w := j.colW[i]
		lines := cellLines[i]
		if len(lines) == 1 {
			j.pdf.SetXY(curX, y0)
			j.pdf.CellFormat(w, rowH, lines[0], "1", 0, jmColAligns[i], false, 0, "")
		} else {
			j.pdf.Rect(curX, y0, w, rowH, "D")
			for li, line := range lines {
				j.pdf.SetXY(curX+0.6, y0+0.7+float64(li)*j.lineH)
				j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, jmColAligns[i], false, 0, "")
			}
		}
		curX += w
	}
	j.pdf.SetXY(x0, y0+rowH)
	return j.pdf.Error()
}

func (j *JournalMemorialJob) drawTableHeader() {
	const headerH = 8.0
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	x0, y0 := jmMarginL, j.pdf.GetY()
	curX := x0
	isUTF8 := j.font.UTF8FontPath != ""

	for i := 0; i < 15; i++ {
		w := j.colW[i]
		j.pdf.Rect(curX, y0, w, headerH, "D")
		lines := pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, jmColHeaders[i], w-1.2)
		textH := float64(len(lines)) * j.lineH
		startY := y0 + (headerH-textH)/2
		for li, line := range lines {
			j.pdf.SetXY(curX+0.6, startY+float64(li)*j.lineH)
			j.pdf.CellFormat(w-1.2, j.lineH, line, "", 0, "C", false, 0, "")
		}
		curX += w
	}
	j.pdf.SetXY(x0, y0+headerH)
}

func (j *JournalMemorialJob) drawSubtotal() {
	j.ensureSpace(j.minH)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)

	leftW := 0.0
	for i := 0; i < 10; i++ {
		leftW += j.colW[i]
	}

	j.pdf.SetX(jmMarginL)
	j.pdf.CellFormat(leftW, j.minH, "", "1", 0, "C", false, 0, "")
	j.pdf.CellFormat(j.colW[10], j.minH, pdfkit.FormatDecimalEU(j.groupDebet), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[11], j.minH, pdfkit.FormatDecimalEU(j.groupCredit), "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[12], j.minH, "", "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[13], j.minH, "", "1", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[14], j.minH, "", "1", 1, "R", false, 0, "")
}

func (j *JournalMemorialJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-jmMarginB {
		j.pdf.AddPage()
	}
}
