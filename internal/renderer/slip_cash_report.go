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

// Sizes are measured from the original wkhtmltopdf output (A4 landscape) so the layout matches it.
const (
	slipCashMargin = 10.0

	slipCashTitlePt  = 9.6
	slipCashHeadPt   = 9.0
	slipCashFontPt   = 6.0
	slipCashLineH    = 2.7
	slipCashRowPad   = 0.2
	slipCashHeaderH  = 4.7
	slipCashSubH     = 3.3
	slipCashDateH    = 6.0
	slipCashDateGap  = 1.7
	slipCashDateBot  = 2.9
	slipCashTextPad  = 0.2
	slipCashNumPad   = 2.1
	slipCashEmptyPt  = 7.2
	slipCashSummaryN = 4
)

// Ratios sum to 1 so the table fills the page for both A4 and A3.
var slipCashColRatio = [9]float64{0.100, 0.119, 0.110, 0.063, 0.055, 0.221, 0.110, 0.110, 0.111}

var slipCashColHeaders = [9]string{
	"Journal ID", "No. Akun", "Nama Akun", "Department", "COA5", "Remark Detail",
	"Debet IDR", "Kredit IDR", "Balance IDR",
}

// Columns 6..8 are numbers.
const slipCashFirstNumCol = 6

// SlipCashMeta adds the slip name on top of the common meta.
type SlipCashMeta struct {
	model.ReportMeta
	Slip json.RawMessage `json:"slip"`
}

// SlipCashRow is one journal line of the Kas Harian report.
type SlipCashRow struct {
	JournalDate model.FlexString  `json:"journal_date"`
	JournalID   model.FlexString  `json:"journal_id"`
	NoAcc3      model.FlexString  `json:"no_acc3"`
	NoAcc4      model.FlexString  `json:"no_acc4"`
	NoAcc5      model.FlexString  `json:"no_acc5"`
	NmAcc       string            `json:"nm_acc"`
	Department  string            `json:"department"`
	COA5        string            `json:"coa5"`
	Notes2      string            `json:"notes2"`
	Debet       model.FlexDecimal `json:"debet"`
	Credit      model.FlexDecimal `json:"credit"`
	Balance     model.FlexDecimal `json:"balance"`
}

// SlipCashReportJob streams rows into the "Laporan Kas Harian" PDF, one table per journal date.
type SlipCashReportJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   SlipCashMeta
	colW   [9]float64
	tableW float64

	started bool
	seenRow bool

	hasDay  bool
	curDay  string
	dayRows [][9]string

	dayOpen bool
	skipAutoHeader bool

	opening    decimal.Decimal
	running    decimal.Decimal
	totalDebet decimal.Decimal
	totalKredi decimal.Decimal
	dayDebet   decimal.Decimal
	dayKredi   decimal.Decimal
}

// NewSlipCashReportJob creates a fresh renderer job.
func NewSlipCashReportJob(font pdfkit.FontConfig) *SlipCashReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SlipCashReportJob{font: font}
}

// InitMeta decodes meta and prepares the PDF. The first page is added with the first row.
func (j *SlipCashReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = "Laporan Kas Harian"
	}

	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, slipCashMargin, slipCashMargin, slipCashMargin, slipCashMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - 2*slipCashMargin
	for i, r := range slipCashColRatio {
		j.colW[i] = r * j.tableW
	}

	pdf.SetHeaderFunc(func() {
		if j.skipAutoHeader || !j.dayOpen {
			return
		}
		j.drawTableHeader()
	})
	return pdf.Error()
}

// DecodeRow decodes and buffers one row.
func (j *SlipCashReportJob) DecodeRow(dec *json.Decoder) error {
	var row SlipCashRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *SlipCashReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "slip_cash_report.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *SlipCashReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the last day with the summary (or the empty message) and writes the PDF.
func (j *SlipCashReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if !j.started {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	j.flushDay(slipCashSummaryN * slipCashSubH)
	j.drawSummary()
	return j.pdf.Output(w)
}

func (j *SlipCashReportJob) onRow(row SlipCashRow) error {
	if !j.seenRow {
		// Only the leading "initial balance" row carries a balance; journal rows have balance 0.
		j.seenRow = true
		j.opening = row.Balance.Decimal
		j.running = row.Balance.Decimal
	}

	// An empty period returns one placeholder row with journal_date 0.
	day := string(row.JournalDate)
	if day == "" || day == "0" {
		return nil
	}

	if !j.hasDay || day != j.curDay {
		j.flushDay(0)
		j.startDay(day)
	}

	// The old report shows credit in the Debet column and debet in the Kredit column. Kept so numbers match.
	debetShown := row.Credit.Decimal
	kreditShown := row.Debet.Decimal
	j.running = j.running.Sub(row.Debet.Decimal).Add(row.Credit.Decimal)
	j.totalDebet = j.totalDebet.Add(debetShown)
	j.totalKredi = j.totalKredi.Add(kreditShown)
	j.dayDebet = j.dayDebet.Add(debetShown)
	j.dayKredi = j.dayKredi.Add(kreditShown)

	j.dayRows = append(j.dayRows, [9]string{
		string(row.JournalID),
		fmt.Sprintf("%s-%s-%s", row.NoAcc3, row.NoAcc4, row.NoAcc5),
		row.NmAcc, row.Department, row.COA5, row.Notes2,
		pdfkit.FormatDecimalEU(debetShown),
		pdfkit.FormatDecimalEU(kreditShown),
		pdfkit.FormatDecimalEU(j.running),
	})
	return j.pdf.Error()
}

func (j *SlipCashReportJob) startDay(day string) {
	j.startFirstPage()
	j.hasDay = true
	j.curDay = day
	j.dayRows = j.dayRows[:0]
	j.dayDebet = decimal.Zero
	j.dayKredi = decimal.Zero
}

// startFirstPage adds page 1 with title, period and slip name.
func (j *SlipCashReportJob) startFirstPage() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()

	j.pdf.SetFont(j.font.Family, "B", slipCashTitlePt)
	j.pdf.CellFormat(j.tableW, 5, j.tr(j.meta.ReportTitle), "", 1, "L", false, 0, "")
	j.pdf.Ln(2)

	j.pdf.SetFont(j.font.Family, "", slipCashHeadPt)
	period := fmt.Sprintf("%s - %s",
		pdfkit.FormatDate(j.meta.SDate, "02-01-2006"), pdfkit.FormatDate(j.meta.Date, "02-01-2006"))
	j.infoLine("Periode", period)
	if name := j.slipName(); name != "" {
		j.infoLine("Slip", name)
	}
	j.pdf.Ln(1.3)
}

// infoLine draws "label : value" with the colon in a fixed column, like the old header table.
func (j *SlipCashReportJob) infoLine(label, value string) {
	const h = 4.7
	y := j.pdf.GetY()
	j.pdf.SetXY(slipCashMargin+1, y)
	j.pdf.CellFormat(27, h, j.tr(label), "", 0, "L", false, 0, "")
	j.pdf.CellFormat(5, h, ":", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.tableW-33, h, j.tr(value), "", 1, "L", false, 0, "")
	j.pdf.SetX(slipCashMargin)
}

func (j *SlipCashReportJob) slipName() string {
	var s string
	if len(j.meta.Slip) == 0 || json.Unmarshal(j.meta.Slip, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

// padOf returns left and right text padding of a column.
func padOf(col int) (float64, float64) {
	if col >= slipCashFirstNumCol {
		return slipCashTextPad, slipCashNumPad
	}
	return slipCashTextPad, slipCashTextPad
}

func alignOf(col int) string {
	if col >= slipCashFirstNumCol {
		return "R"
	}
	return "L"
}

// measure wraps every cell of a row and returns the lines and the row height.
func (j *SlipCashReportJob) measure(vals [9]string, header bool) ([9][]string, float64) {
	style := ""
	if header {
		style = "B"
	}
	j.pdf.SetFont(j.font.Family, style, slipCashFontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var lines [9][]string
	maxLines := 1
	for i, v := range vals {
		l, r := padOf(i)
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-l-r)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*slipCashLineH + slipCashRowPad
	if header && h < slipCashHeaderH {
		h = slipCashHeaderH
	}
	return lines, h
}

// drawRow draws one bordered row; text is centered vertically like the old table cells.
func (j *SlipCashReportJob) drawRow(lines [9][]string, h float64, header bool) {
	style := ""
	if header {
		style = "B"
	}
	j.pdf.SetFont(j.font.Family, style, slipCashFontPt)
	y0 := j.pdf.GetY()
	x := slipCashMargin
	for i := range lines {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, h, "D")
		l, r := padOf(i)
		align := alignOf(i)
		if header {
			align = "C"
		}
		top := y0 + (h-float64(len(lines[i]))*slipCashLineH)/2
		for li, line := range lines[i] {
			j.pdf.SetXY(x+l, top+float64(li)*slipCashLineH)
			j.pdf.CellFormat(w-l-r, slipCashLineH, line, "", 0, align, false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(slipCashMargin, y0+h)
}

func (j *SlipCashReportJob) drawTableHeader() {
	lines, h := j.measure(slipCashColHeaders, true)
	j.drawRow(lines, h, true)
}

// flushDay draws the buffered day. extraH is height that must stay with it (the summary).
func (j *SlipCashReportJob) flushDay(extraH float64) {
	if !j.hasDay {
		return
	}
	j.hasDay = false

	type prepared struct {
		lines [9][]string
		h     float64
	}
	rows := make([]prepared, len(j.dayRows))
	rowsH := 0.0
	for i, v := range j.dayRows {
		l, h := j.measure(v, false)
		rows[i] = prepared{l, h}
		rowsH += h
	}
	_, headH := j.measure(slipCashColHeaders, true)

	pageH := j.pageHeight()
	usable := pageH - 2*slipCashMargin
	blockH := slipCashDateH + slipCashDateBot + headH + rowsH + slipCashSubH + extraH

	if j.pdf.GetY() > slipCashMargin+0.01 {
		j.pdf.Ln(slipCashDateGap)
	}
	if blockH <= usable {
		j.ensureSpace(blockH)
	} else {
		j.ensureSpace(slipCashDateH + slipCashDateBot + headH + rows[0].h)
	}

	j.pdf.SetFont(j.font.Family, "", slipCashHeadPt)
	j.pdf.CellFormat(j.tableW, slipCashDateH, j.tr("Tanggal : "+pdfkit.FormatDate(j.curDay, "02-01-2006")), "", 1, "L", false, 0, "")
	j.pdf.Ln(slipCashDateBot)
	j.drawTableHeader()

	j.dayOpen = true
	for _, r := range rows {
		j.ensureSpace(r.h)
		j.drawRow(r.lines, r.h, false)
	}
	j.dayOpen = false

	j.ensureSpace(slipCashSubH)
	j.pdf.SetFont(j.font.Family, "", slipCashFontPt)
	j.pdf.SetX(slipCashMargin + j.labelWidth())
	j.box(j.colW[6], pdfkit.FormatDecimalEU(j.dayDebet))
	j.box(j.colW[7], pdfkit.FormatDecimalEU(j.dayKredi))
	j.pdf.Ln(slipCashSubH)
}

// box draws a bordered right-aligned number cell at the current position, without moving to the next line.
func (j *SlipCashReportJob) box(w float64, text string) {
	x, y := j.pdf.GetXY()
	j.pdf.Rect(x, y, w, slipCashSubH, "D")
	j.pdf.CellFormat(w-slipCashNumPad, slipCashSubH, text, "", 0, "R", false, 0, "")
	j.pdf.SetXY(x+w, y)
}

// drawSummary draws Saldo Awal, Mutasi, Saldo Akhir and Kontrol for the whole period.
func (j *SlipCashReportJob) drawSummary() {
	j.pdf.SetFont(j.font.Family, "", slipCashFontPt)
	labelX := slipCashMargin + j.labelWidth()
	row := func(label string, cells ...[2]interface{}) {
		j.ensureSpace(slipCashSubH)
		y := j.pdf.GetY()
		j.pdf.SetXY(slipCashMargin+j.labelWidth()-j.colW[5], y)
		j.pdf.CellFormat(j.colW[5]-slipCashNumPad, slipCashSubH, label, "", 0, "R", false, 0, "")
		j.pdf.SetXY(labelX, y)
		for _, c := range cells {
			j.box(c[0].(float64), c[1].(string))
		}
		j.pdf.SetXY(slipCashMargin, y+slipCashSubH)
	}
	d, k := j.colW[6], j.colW[7]
	row("Saldo Awal(IDR)", [2]interface{}{d, pdfkit.FormatDecimalEU(j.opening)}, [2]interface{}{k, ""})
	row("Mutasi", [2]interface{}{d, pdfkit.FormatDecimalEU(j.totalDebet)}, [2]interface{}{k, pdfkit.FormatDecimalEU(j.totalKredi)})
	row("Saldo Akhir", [2]interface{}{d + k, pdfkit.FormatDecimalEU(j.running)})
	// Same formula as the Excel export. The old blade's Kontrol line is broken.
	row("Kontrol (IDR)",
		[2]interface{}{d, pdfkit.FormatDecimalEU(j.opening.Add(j.totalDebet))},
		[2]interface{}{k, pdfkit.FormatDecimalEU(j.running.Add(j.totalKredi))})
}

// drawEmpty draws the title, the table header and one "Data tidak ditemukan" row.
func (j *SlipCashReportJob) drawEmpty() {
	j.startFirstPage()
	j.pdf.Ln(1.7)
	j.drawTableHeader()
	h := 5.0
	y := j.pdf.GetY()
	j.pdf.Rect(slipCashMargin, y, j.tableW, h, "D")
	j.pdf.SetFont(j.font.Family, "B", slipCashEmptyPt)
	j.pdf.CellFormat(j.tableW, h, "Data tidak ditemukan", "", 1, "C", false, 0, "")
}

// labelWidth is the width of the five columns left of Remark Detail plus Remark Detail itself.
func (j *SlipCashReportJob) labelWidth() float64 {
	w := 0.0
	for i := 0; i < slipCashFirstNumCol; i++ {
		w += j.colW[i]
	}
	return w
}

func (j *SlipCashReportJob) pageHeight() float64 {
	_, h := j.pdf.GetPageSize()
	return h
}

func (j *SlipCashReportJob) ensureSpace(h float64) {
	if j.pdf.GetY()+h > j.pageHeight()-slipCashMargin {
		// Outside day rows the caller draws its own header, so the hook must stay quiet then.
		j.skipAutoHeader = !j.dayOpen
		j.pdf.AddPage()
		j.skipAutoHeader = false
	}
}
