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
	slipMarginL = 8.0
	slipMarginT = 8.0
	slipMarginR = 8.0
	slipMarginB = 12.0

	slipFontPt  = 7.0
	slipLineH   = 3.2
	slipMinRowH = 4.6
	// Columns 0..slipLabelCols-1 hold the footer label; the last 3 hold Debet/Kredit/Balance.
	slipLabelCols = 10
)

// Ratios sum to 1 so the table fills the page for both A4 and A3.
var slipColRatio = [13]float64{0.05, 0.08, 0.08, 0.10, 0.07, 0.07, 0.08, 0.09, 0.10, 0.07, 0.07, 0.07, 0.07}

var slipColHeaders = [13]string{
	"Tanggal", "Journal ID", "No. Akun", "Nama Akun", "Department", "COA5", "From/To",
	"Remark", "Remark Detail", "Customer/Supplier", "Debet IDR", "Kredit IDR", "Balance IDR",
}

var slipColAligns = [13]string{"C", "L", "L", "L", "L", "L", "L", "L", "L", "L", "R", "R", "R"}

// SlipMeta adds the signature options on top of the common meta.
type SlipMeta struct {
	model.ReportMeta
	Slip         json.RawMessage  `json:"slip"`
	DefaultPrint model.FlexString `json:"default_print"`
	Nama         []string         `json:"nama"`
	Jabatan      []string         `json:"jabatan"`
}

// SlipRow is one journal line of the Bank/Kas Harian report.
type SlipRow struct {
	SlipID         model.FlexString  `json:"slip_id"`
	JournalDate    string            `json:"journal_date"`
	JournalID      model.FlexString  `json:"journal_id"`
	NoAcc3         model.FlexString  `json:"no_acc3"`
	NoAcc4         model.FlexString  `json:"no_acc4"`
	NoAcc5         model.FlexString  `json:"no_acc5"`
	NmAcc          string            `json:"nm_acc"`
	Department     string            `json:"department"`
	COA5           string            `json:"coa5"`
	FromTo         string            `json:"fromto"`
	Notes          string            `json:"notes"`
	Notes2         string            `json:"notes2"`
	Customer       string            `json:"customer"`
	CurrencyDebet  model.FlexDecimal `json:"currency_debet"`
	CurrencyCredit model.FlexDecimal `json:"currency_credit"`
	Balance        model.FlexDecimal `json:"balance"`
}

// SlipReportJob streams rows into the "Laporan Bank Kas Harian" PDF, one page group per slip.
type SlipReportJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   SlipMeta
	colW   [13]float64
	tableW float64

	rowCount   int
	curSlip    string
	slipOpen   bool
	opening    decimal.Decimal
	running    decimal.Decimal
	totalDebet decimal.Decimal
	totalKredi decimal.Decimal

	// Set while a slip page draws its own title and header, so the page-header hook does not draw it twice.
	skipAutoHeader bool
}

// NewSlipReportJob creates a fresh renderer job.
func NewSlipReportJob(font pdfkit.FontConfig) *SlipReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SlipReportJob{font: font}
}

// InitMeta decodes meta and prepares the PDF. The first page is added when the first slip starts.
func (j *SlipReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = "Laporan Bank Kas Harian"
	}

	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, slipMarginL, slipMarginT, slipMarginR, slipMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - slipMarginL - slipMarginR
	for i, r := range slipColRatio {
		j.colW[i] = r * j.tableW
	}

	// Page 1 of a slip draws title + header itself; only continuation pages use this hook.
	pdf.SetHeaderFunc(func() {
		if j.skipAutoHeader || !j.slipOpen {
			return
		}
		j.drawTableHeader()
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 7, j.tableW, "")
	})
	return pdf.Error()
}

// DecodeRow decodes and draws one row.
func (j *SlipReportJob) DecodeRow(dec *json.Decoder) error {
	var row SlipRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *SlipReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "slip_report.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *SlipReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo closes the last slip, draws signatures (or the empty message) and writes the PDF.
func (j *SlipReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rowCount == 0 {
		j.startPage("")
		j.pdf.SetFont(j.font.Family, "", 8)
		j.pdf.CellFormat(j.tableW, 6, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.closeSlip()
	if j.meta.DefaultPrint == "true" {
		j.drawSignature()
	}
	return j.pdf.Output(w)
}

func (j *SlipReportJob) onRow(row SlipRow) error {
	j.rowCount++
	slipID := string(row.SlipID)

	// A slip change starts a new page, like the old blade's page-break-before.
	if !j.slipOpen || slipID != j.curSlip {
		if j.slipOpen {
			j.closeSlip()
		}
		j.startPage(slipID)
		j.curSlip = slipID
		j.slipOpen = true
		j.opening = row.Balance.Decimal
		j.running = row.Balance.Decimal
		j.totalDebet = decimal.Zero
		j.totalKredi = decimal.Zero
	}

	// The old report shows credit in the Debet column and debet in the Kredit column. Kept so numbers match.
	debetShown := row.CurrencyCredit.Decimal
	kreditShown := row.CurrencyDebet.Decimal
	j.running = j.running.Sub(row.CurrencyDebet.Decimal).Add(row.CurrencyCredit.Decimal)
	j.totalDebet = j.totalDebet.Add(debetShown)
	j.totalKredi = j.totalKredi.Add(kreditShown)

	vals := [13]string{
		pdfkit.FormatDate(row.JournalDate, "02-01-2006"),
		string(row.JournalID),
		fmt.Sprintf("%s-%s-%s", row.NoAcc3, row.NoAcc4, row.NoAcc5),
		row.NmAcc, row.Department, row.COA5, row.FromTo, row.Notes, row.Notes2, row.Customer,
		pdfkit.FormatDecimalEU(debetShown),
		pdfkit.FormatDecimalEU(kreditShown),
		pdfkit.FormatDecimalEU(j.running),
	}

	j.pdf.SetFont(j.font.Family, "", slipFontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	var lines [13][]string
	maxLines := 1
	for i, v := range vals {
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-1.2)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	rowH := float64(maxLines)*slipLineH + 1.4
	if rowH < slipMinRowH {
		rowH = slipMinRowH
	}
	j.ensureSpace(rowH)

	y0 := j.pdf.GetY()
	x := slipMarginL
	for i := range vals {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, rowH, "D")
		for li, line := range lines[i] {
			j.pdf.SetXY(x+0.6, y0+0.7+float64(li)*slipLineH)
			j.pdf.CellFormat(w-1.2, slipLineH, line, "", 0, slipColAligns[i], false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(slipMarginL, y0+rowH)
	return j.pdf.Error()
}

// startPage adds a page with title, period, slip id and table header.
func (j *SlipReportJob) startPage(slipID string) {
	j.skipAutoHeader = true
	j.pdf.AddPage()
	j.skipAutoHeader = false

	j.pdf.SetFont(j.font.Family, "B", 14)
	j.pdf.CellFormat(j.tableW, 8, j.tr(j.meta.ReportTitle), "", 1, "C", false, 0, "")
	j.pdf.SetFont(j.font.Family, "", 10)
	period := fmt.Sprintf("Periode : %s - %s",
		pdfkit.FormatDate(j.meta.SDate, "02-01-2006"), pdfkit.FormatDate(j.meta.Date, "02-01-2006"))
	j.pdf.CellFormat(j.tableW, 5.5, j.tr(period), "", 1, "L", false, 0, "")
	if slipID != "" {
		j.pdf.CellFormat(j.tableW, 5.5, j.tr("Slip : "+slipID), "", 1, "L", false, 0, "")
	}
	j.pdf.Ln(1.5)
	if slipID != "" {
		j.drawTableHeader()
	}
}

// closeSlip draws Saldo Awal, totals and Saldo Akhir under the slip's rows.
func (j *SlipReportJob) closeSlip() {
	if !j.slipOpen {
		return
	}
	j.slipOpen = false
	j.ensureSpace(3 * 5)

	labelW := 0.0
	for i := 0; i < slipLabelCols; i++ {
		labelW += j.colW[i]
	}
	const h = 5.0
	j.pdf.SetFont(j.font.Family, "", 8)

	j.pdf.CellFormat(labelW, h, "Saldo Awal(IDR)", "", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[10]+j.colW[11], h, pdfkit.FormatDecimalEU(j.opening), "", 1, "R", false, 0, "")

	j.pdf.CellFormat(labelW, h, "Total", "", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[10], h, pdfkit.FormatDecimalEU(j.totalDebet), "", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[11], h, pdfkit.FormatDecimalEU(j.totalKredi), "", 1, "R", false, 0, "")

	j.pdf.SetFont(j.font.Family, "B", 8)
	j.pdf.CellFormat(labelW, h, "Saldo Akhir", "", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[10]+j.colW[11], h, pdfkit.FormatDecimalEU(j.running), "", 1, "R", false, 0, "")
}

func (j *SlipReportJob) drawSignature() {
	titles := [4]string{"Dibuat Oleh,", "Disetujui Oleh,", "Dikoreksi Oleh,", "Diketahui Oleh,"}
	const blankH = 5.0
	j.ensureSpace(6 + 4*blankH + 2*5 + 4)
	j.pdf.Ln(4)

	// 1/2 page width: names are short and wrapping a 4-column block narrower would clip them.
	w := j.tableW * 0.5 / 4
	j.pdf.SetFont(j.font.Family, "B", 8)
	for i, t := range titles {
		ln := 0
		if i == 3 {
			ln = 1
		}
		j.pdf.CellFormat(w, 6, j.tr(t), "1", ln, "C", false, 0, "")
	}
	// Open space for the handwritten signature.
	y0 := j.pdf.GetY()
	j.pdf.Rect(slipMarginL, y0, w*4, blankH*4, "D")
	for i := 1; i < 4; i++ {
		j.pdf.Line(slipMarginL+w*float64(i), y0, slipMarginL+w*float64(i), y0+blankH*4)
	}
	j.pdf.SetXY(slipMarginL, y0+blankH*4)

	j.pdf.SetFont(j.font.Family, "", 8)
	for _, src := range [][]string{j.meta.Nama, j.meta.Jabatan} {
		for i := 0; i < 4; i++ {
			v := ""
			if i < len(src) {
				v = src[i]
			}
			ln := 0
			if i == 3 {
				ln = 1
			}
			j.pdf.CellFormat(w, 5, j.tr(v), "1", ln, "C", false, 0, "")
		}
	}
}

func (j *SlipReportJob) drawTableHeader() {
	j.pdf.SetFont(j.font.Family, "B", slipFontPt+0.5)
	isUTF8 := j.font.UTF8FontPath != ""
	var lines [13][]string
	maxLines := 1
	for i, h := range slipColHeaders {
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, h, j.colW[i]-1.2)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*slipLineH + 3.3
	y0 := j.pdf.GetY()
	x := slipMarginL
	for i := range slipColHeaders {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, h, "D")
		for li, line := range lines[i] {
			j.pdf.SetXY(x+0.6, y0+(h-float64(len(lines[i]))*slipLineH)/2+float64(li)*slipLineH)
			j.pdf.CellFormat(w-1.2, slipLineH, line, "", 0, "C", false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(slipMarginL, y0+h)
}

func (j *SlipReportJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-slipMarginB {
		j.pdf.AddPage()
	}
}
