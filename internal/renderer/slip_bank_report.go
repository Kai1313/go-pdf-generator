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
	slipBankMargin = 10.0

	slipBankTitlePt  = 9.6
	slipBankHeadPt   = 9.0
	slipBankFontPt   = 6.0
	slipBankLineH    = 2.7
	slipBankRowPad   = 0.2
	slipBankHeaderH  = 4.7
	slipBankSubH     = 3.3
	slipBankDateH    = 6.0
	slipBankDateGap  = 1.7
	slipBankDateBot  = 2.9
	slipBankTextPad  = 0.2
	slipBankNumPad   = 2.1
	slipBankEmptyPt  = 7.2
	slipBankSummaryN = 4
)

// Ratios sum to 1 so the table fills the page for both A4 and A3.
var slipBankColRatio = [9]float64{0.100, 0.119, 0.110, 0.063, 0.055, 0.221, 0.110, 0.110, 0.111}

var slipBankColHeaders = [9]string{
	"Journal ID", "No. Akun", "Nama Akun", "Department", "COA5", "Remark Detail",
	"Debet IDR", "Kredit IDR", "Balance IDR",
}

// Columns 6..8 are numbers.
const slipBankFirstNumCol = 6

// SlipBankMeta adds the slip name on top of the common meta.
type SlipBankMeta struct {
	model.ReportMeta
	Slip json.RawMessage `json:"slip"`
}

// SlipBankRow is one journal line of the Bank Harian report.
type SlipBankRow struct {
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

// SlipBankReportJob streams rows into the "Laporan Bank Harian" PDF, one table per journal date.
type SlipBankReportJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   SlipBankMeta
	colW   [9]float64
	tableW float64

	started bool
	seenRow bool

	hasDay  bool
	curDay  string
	dayRows [][9]string

	dayOpen        bool
	skipAutoHeader bool

	opening    decimal.Decimal
	running    decimal.Decimal
	totalDebet decimal.Decimal
	totalKredi decimal.Decimal
	dayDebet   decimal.Decimal
	dayKredi   decimal.Decimal
}

// NewSlipBankReportJob creates a fresh renderer job.
func NewSlipBankReportJob(font pdfkit.FontConfig) *SlipBankReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SlipBankReportJob{font: font}
}

// InitMeta decodes meta and prepares the PDF. The first page is added with the first row.
func (j *SlipBankReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = "Laporan Bank Harian"
	}

	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, slipBankMargin, slipBankMargin, slipBankMargin, slipBankMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - 2*slipBankMargin
	for i, r := range slipBankColRatio {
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
func (j *SlipBankReportJob) DecodeRow(dec *json.Decoder) error {
	var row SlipBankRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *SlipBankReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "slip_bank_report.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *SlipBankReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the last day with the summary (or the empty message) and writes the PDF.
func (j *SlipBankReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if !j.started {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	j.flushDay(slipBankSummaryN * slipBankSubH)
	j.drawSummary()
	return j.pdf.Output(w)
}

func (j *SlipBankReportJob) onRow(row SlipBankRow) error {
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

func (j *SlipBankReportJob) startDay(day string) {
	j.startFirstPage()
	j.hasDay = true
	j.curDay = day
	j.dayRows = j.dayRows[:0]
	j.dayDebet = decimal.Zero
	j.dayKredi = decimal.Zero
}

// startFirstPage adds page 1 with title, period and slip name.
func (j *SlipBankReportJob) startFirstPage() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()

	j.pdf.SetFont(j.font.Family, "B", slipBankTitlePt)
	j.pdf.CellFormat(j.tableW, 5, j.tr(j.meta.ReportTitle), "", 1, "L", false, 0, "")
	j.pdf.Ln(2)

	j.pdf.SetFont(j.font.Family, "", slipBankHeadPt)
	period := fmt.Sprintf("%s - %s",
		pdfkit.FormatDate(j.meta.SDate, "02-01-2006"), pdfkit.FormatDate(j.meta.Date, "02-01-2006"))
	j.infoLine("Periode", period)
	if name := j.slipName(); name != "" {
		j.infoLine("Slip", name)
	}
	j.pdf.Ln(1.3)
}

// infoLine draws "label : value" with the colon in a fixed column, like the old header table.
func (j *SlipBankReportJob) infoLine(label, value string) {
	const h = 4.7
	y := j.pdf.GetY()
	j.pdf.SetXY(slipBankMargin+1, y)
	j.pdf.CellFormat(27, h, j.tr(label), "", 0, "L", false, 0, "")
	j.pdf.CellFormat(5, h, ":", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.tableW-33, h, j.tr(value), "", 1, "L", false, 0, "")
	j.pdf.SetX(slipBankMargin)
}

func (j *SlipBankReportJob) slipName() string {
	var s string
	if len(j.meta.Slip) == 0 || json.Unmarshal(j.meta.Slip, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

// slipBankPadOf returns left and right text padding of a column.
func slipBankPadOf(col int) (float64, float64) {
	if col >= slipBankFirstNumCol {
		return slipBankTextPad, slipBankNumPad
	}
	// Old bank blade pads Journal ID and Nama Akun on the right.
	if col == 0 || col == 2 {
		return slipBankTextPad, slipBankNumPad
	}
	return slipBankTextPad, slipBankTextPad
}

func slipBankAlignOf(col int) string {
	if col >= slipBankFirstNumCol {
		return "R"
	}
	return "L"
}

// measure wraps every cell of a row and returns the lines and the row height.
func (j *SlipBankReportJob) measure(vals [9]string, header bool) ([9][]string, float64) {
	style := ""
	if header {
		style = "B"
	}
	j.pdf.SetFont(j.font.Family, style, slipBankFontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var lines [9][]string
	maxLines := 1
	for i, v := range vals {
		l, r := slipBankPadOf(i)
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-l-r)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*slipBankLineH + slipBankRowPad
	if header && h < slipBankHeaderH {
		h = slipBankHeaderH
	}
	return lines, h
}

// drawRow draws one bordered row; text is centered vertically like the old table cells.
func (j *SlipBankReportJob) drawRow(lines [9][]string, h float64, header bool) {
	style := ""
	if header {
		style = "B"
	}
	j.pdf.SetFont(j.font.Family, style, slipBankFontPt)
	y0 := j.pdf.GetY()
	x := slipBankMargin
	for i := range lines {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, h, "D")
		l, r := slipBankPadOf(i)
		align := slipBankAlignOf(i)
		if header {
			align = "C"
		}
		top := y0 + (h-float64(len(lines[i]))*slipBankLineH)/2
		for li, line := range lines[i] {
			j.pdf.SetXY(x+l, top+float64(li)*slipBankLineH)
			j.pdf.CellFormat(w-l-r, slipBankLineH, line, "", 0, align, false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(slipBankMargin, y0+h)
}

func (j *SlipBankReportJob) drawTableHeader() {
	lines, h := j.measure(slipBankColHeaders, true)
	j.drawRow(lines, h, true)
}

// flushDay draws the buffered day. extraH is height that must stay with it (the summary).
func (j *SlipBankReportJob) flushDay(extraH float64) {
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
	_, headH := j.measure(slipBankColHeaders, true)

	pageH := j.pageHeight()
	usable := pageH - 2*slipBankMargin
	blockH := slipBankDateH + slipBankDateBot + headH + rowsH + slipBankSubH + extraH

	if j.pdf.GetY() > slipBankMargin+0.01 {
		j.pdf.Ln(slipBankDateGap)
	}
	if blockH <= usable {
		j.ensureSpace(blockH)
	} else {
		j.ensureSpace(slipBankDateH + slipBankDateBot + headH + rows[0].h)
	}

	j.pdf.SetFont(j.font.Family, "", slipBankHeadPt)
	j.pdf.CellFormat(j.tableW, slipBankDateH, j.tr("Tanggal : "+pdfkit.FormatDate(j.curDay, "02-01-2006")), "", 1, "L", false, 0, "")
	j.pdf.Ln(slipBankDateBot)
	j.drawTableHeader()

	j.dayOpen = true
	for _, r := range rows {
		j.ensureSpace(r.h)
		j.drawRow(r.lines, r.h, false)
	}
	j.dayOpen = false

	j.ensureSpace(slipBankSubH)
	j.pdf.SetFont(j.font.Family, "", slipBankFontPt)
	j.pdf.SetX(slipBankMargin + j.labelWidth())
	j.box(j.colW[6], pdfkit.FormatDecimalEU(j.dayDebet))
	j.box(j.colW[7], pdfkit.FormatDecimalEU(j.dayKredi))
	j.pdf.Ln(slipBankSubH)
}

// box draws a bordered right-aligned number cell at the current position, without moving to the next line.
func (j *SlipBankReportJob) box(w float64, text string) {
	x, y := j.pdf.GetXY()
	j.pdf.Rect(x, y, w, slipBankSubH, "D")
	j.pdf.CellFormat(w-slipBankNumPad, slipBankSubH, text, "", 0, "R", false, 0, "")
	j.pdf.SetXY(x+w, y)
}

// drawSummary draws Saldo Awal, Mutasi, Saldo Akhir and Kontrol for the whole period.
func (j *SlipBankReportJob) drawSummary() {
	j.pdf.SetFont(j.font.Family, "", slipBankFontPt)
	labelX := slipBankMargin + j.labelWidth()
	row := func(label string, cells ...[2]interface{}) {
		j.ensureSpace(slipBankSubH)
		y := j.pdf.GetY()
		j.pdf.SetXY(slipBankMargin+j.labelWidth()-j.colW[5], y)
		j.pdf.CellFormat(j.colW[5]-slipBankNumPad, slipBankSubH, label, "", 0, "R", false, 0, "")
		j.pdf.SetXY(labelX, y)
		for _, c := range cells {
			j.box(c[0].(float64), c[1].(string))
		}
		j.pdf.SetXY(slipBankMargin, y+slipBankSubH)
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
func (j *SlipBankReportJob) drawEmpty() {
	j.startFirstPage()
	j.pdf.Ln(1.7)
	j.drawTableHeader()
	h := 5.0
	y := j.pdf.GetY()
	j.pdf.Rect(slipBankMargin, y, j.tableW, h, "D")
	j.pdf.SetFont(j.font.Family, "B", slipBankEmptyPt)
	j.pdf.CellFormat(j.tableW, h, "Data tidak ditemukan", "", 1, "C", false, 0, "")
}

// labelWidth is the width of the five columns left of Remark Detail plus Remark Detail itself.
func (j *SlipBankReportJob) labelWidth() float64 {
	w := 0.0
	for i := 0; i < slipBankFirstNumCol; i++ {
		w += j.colW[i]
	}
	return w
}

func (j *SlipBankReportJob) pageHeight() float64 {
	_, h := j.pdf.GetPageSize()
	return h
}

func (j *SlipBankReportJob) ensureSpace(h float64) {
	if j.pdf.GetY()+h > j.pageHeight()-slipBankMargin {
		// Outside day rows the caller draws its own header, so the hook must stay quiet then.
		j.skipAutoHeader = !j.dayOpen
		j.pdf.AddPage()
		j.skipAutoHeader = false
	}
}
