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
	pavMarginL = 8.0
	pavMarginT = 10.0
	pavMarginR = 8.0
	pavMarginB = 12.0
	pavFontPt  = 6.5
	pavLineH   = 3.2
	pavMinRowH = 4.5
)

// PAVRow is one row of the detail (journal line) or summary (per PAV) report.
// One struct serves both templates because the upstream stored procedures share most columns.
type PAVRow struct {
	JournalID         model.FlexString  `json:"journal_id"`
	JournalDate       string            `json:"journal_date"`
	JournalType       string            `json:"journal_type"`
	From              model.FlexString  `json:"from"`
	JournalIDDetail   model.FlexString  `json:"journal_id_detail"`
	JournalDateDetail string            `json:"journal_date_detail"`
	NoTransaction     model.FlexString  `json:"no_transaction"`
	NmAcc             model.FlexString  `json:"nm_acc"`
	NoAcc5            model.FlexString  `json:"no_acc5"`
	Debet             model.FlexDecimal `json:"debet"`
	Credit            model.FlexDecimal `json:"credit"`
	CurrencyDebet     model.FlexDecimal `json:"currency_debet"`
	CurrencyCredit    model.FlexDecimal `json:"currency_credit"`
	TransactionID     model.FlexString  `json:"transaction_id"`
	ShippingID        model.FlexString  `json:"shipping_id"`
	Notes             model.FlexString  `json:"notes"`
}

// pavSpec holds what differs between the two templates. The four amount columns
// must be at index pavAmountCol..pavAmountCol+3 so one totals routine fits both.
type pavSpec struct {
	defaultTitle string
	filename     string
	headers      []string
	ratios       []float64
	aligns       []string
	cells        func(r PAVRow) []string
}

const pavAmountCol = 7

// pavBPPTypeLabel turns the stored journal_type into the label users know.
// Unknown types are shown as is so no data is hidden.
func pavBPPTypeLabel(t string) string {
	switch t {
	case "BPPSupplier":
		return "BPP Supplier"
	case "BPPShipper":
		return "BPP Shipper"
	case "BPPOther":
		return "BPP Other"
	}
	return t
}

func pavAmounts(r PAVRow) []string {
	return []string{
		pdfkit.FormatDecimalEU(r.Debet.Decimal),
		pdfkit.FormatDecimalEU(r.Credit.Decimal),
		pdfkit.FormatDecimalEU(r.CurrencyDebet.Decimal),
		pdfkit.FormatDecimalEU(r.CurrencyCredit.Decimal),
	}
}

var pavDetailSpec = pavSpec{
	defaultTitle: "Outstanding PAV",
	filename:     "pav_outstanding_detail.pdf",
	headers: []string{"PAV ID", "PAV Date", "PAV Type", "From", "Journal ID", "Journal Date", "Account",
		"Debet", "Credit", "Currency Debet", "Currency Credit", "Transaction ID", "Shipping ID", "Notes"},
	ratios: []float64{0.07, 0.05, 0.06, 0.05, 0.07, 0.05, 0.13, 0.07, 0.07, 0.07, 0.07, 0.07, 0.07, 0.09},
	aligns: []string{"L", "L", "L", "L", "L", "L", "L", "R", "R", "R", "R", "L", "L", "L"},
	cells: func(r PAVRow) []string {
		acc := string(r.NoTransaction)
		if string(r.NmAcc) != "" {
			acc += "-" + string(r.NmAcc)
		}
		// journal_date_detail is "-" when no detail journal exists; FormatDate keeps non-dates as is.
		out := []string{
			string(r.JournalID),
			pdfkit.FormatDate(r.JournalDate, "02-01-2006"),
			r.JournalType,
			string(r.From),
			string(r.JournalIDDetail),
			pdfkit.FormatDate(r.JournalDateDetail, "02-01-2006"),
			acc,
		}
		out = append(out, pavAmounts(r)...)
		return append(out, string(r.TransactionID), string(r.ShippingID), string(r.Notes))
	},
}

var pavSummarySpec = pavSpec{
	defaultTitle: "Outstanding PAV Summary",
	filename:     "pav_outstanding_summary.pdf",
	headers: []string{"PAV ID", "PAV Date", "PAV Type", "Notes", "From", "ACC 5", "Journal ID",
		"Debet", "Credit", "Currency Debet", "Currency Credit"},
	ratios: []float64{0.09, 0.06, 0.08, 0.17, 0.07, 0.08, 0.09, 0.09, 0.09, 0.09, 0.09},
	aligns: []string{"L", "L", "L", "L", "L", "L", "L", "R", "R", "R", "R"},
	cells: func(r PAVRow) []string {
		out := []string{
			string(r.JournalID),
			pdfkit.FormatDate(r.JournalDate, "02-01-2006"),
			pavBPPTypeLabel(r.JournalType),
			string(r.Notes),
			string(r.From),
			string(r.NoAcc5),
			string(r.JournalIDDetail),
		}
		return append(out, pavAmounts(r)...)
	},
}

// PAVOutstandingJob streams PAV rows into the detail or summary PDF.
type PAVOutstandingJob struct {
	spec   pavSpec
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   model.ReportMeta
	colW   []float64
	tableW float64

	rowCount int
	totals   [4]decimal.Decimal
}

func newPAVJob(spec pavSpec, font pdfkit.FontConfig) *PAVOutstandingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &PAVOutstandingJob{spec: spec, font: font}
}

// NewPAVOutstandingDetailJob creates a job for the per-journal-line report.
func NewPAVOutstandingDetailJob(font pdfkit.FontConfig) *PAVOutstandingJob {
	return newPAVJob(pavDetailSpec, font)
}

// NewPAVOutstandingSummaryJob creates a job for the per-PAV report.
func NewPAVOutstandingSummaryJob(font pdfkit.FontConfig) *PAVOutstandingJob {
	return newPAVJob(pavSummarySpec, font)
}

// InitMeta decodes meta and starts the first page.
func (j *PAVOutstandingJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = j.spec.defaultTitle
	}
	return j.onMeta()
}

// DecodeRow decodes and draws one row.
func (j *PAVOutstandingJob) DecodeRow(dec *json.Decoder) error {
	var row PAVRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *PAVOutstandingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.spec.filename)
}

// Disposition returns "inline" or "attachment".
func (j *PAVOutstandingJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the totals (or the empty message) and writes the PDF.
func (j *PAVOutstandingJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.SetFont(j.font.Family, "", 8)
	if j.rowCount == 0 {
		j.pdf.CellFormat(j.tableW, 6, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.ensureSpace(6)
	j.pdf.SetFont(j.font.Family, "B", pavFontPt+0.5)
	left := 0.0
	for i := 0; i < pavAmountCol-1; i++ {
		left += j.colW[i]
	}
	j.pdf.CellFormat(left, 5.5, "", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.colW[pavAmountCol-1], 5.5, "Total", "1", 0, "R", false, 0, "")
	for i, t := range j.totals {
		ln := 0
		if i == len(j.totals)-1 {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[pavAmountCol+i], 5.5, pdfkit.FormatDecimalEU(t), "1", ln, "R", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *PAVOutstandingJob) onMeta() error {
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, pavMarginL, pavMarginT, pavMarginR, pavMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - pavMarginL - pavMarginR
	j.colW = make([]float64, len(j.spec.ratios))
	for i, r := range j.spec.ratios {
		j.colW[i] = r * j.tableW
	}

	// Header repeats from page 2; page 1 draws title and header itself.
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() > 1 {
			j.drawTableHeader()
		}
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 7, j.tableW, "")
	})

	pdf.AddPage()
	pdf.SetFont(j.font.Family, "B", 14)
	pdf.CellFormat(j.tableW, 8, j.tr(j.meta.ReportTitle), "", 1, "C", false, 0, "")
	pdf.SetFont(j.font.Family, "", 10)
	period := fmt.Sprintf("Periode : %s - %s",
		pdfkit.FormatDate(j.meta.SDate, "02-01-2006"), pdfkit.FormatDate(j.meta.Date, "02-01-2006"))
	pdf.CellFormat(j.tableW, 6, j.tr(period), "", 1, "L", false, 0, "")
	pdf.Ln(1.5)
	j.drawTableHeader()
	return pdf.Error()
}

func (j *PAVOutstandingJob) onRow(row PAVRow) error {
	j.rowCount++
	j.totals[0] = j.totals[0].Add(row.Debet.Decimal)
	j.totals[1] = j.totals[1].Add(row.Credit.Decimal)
	j.totals[2] = j.totals[2].Add(row.CurrencyDebet.Decimal)
	j.totals[3] = j.totals[3].Add(row.CurrencyCredit.Decimal)

	vals := j.spec.cells(row)
	j.pdf.SetFont(j.font.Family, "", pavFontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	lines := make([][]string, len(vals))
	maxLines := 1
	for i, v := range vals {
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-1.2)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	rowH := float64(maxLines)*pavLineH + 1.4
	if rowH < pavMinRowH {
		rowH = pavMinRowH
	}
	j.ensureSpace(rowH)

	y0 := j.pdf.GetY()
	x := pavMarginL
	for i := range vals {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, rowH, "D")
		for li, line := range lines[i] {
			j.pdf.SetXY(x+0.6, y0+0.7+float64(li)*pavLineH)
			j.pdf.CellFormat(w-1.2, pavLineH, line, "", 0, j.spec.aligns[i], false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(pavMarginL, y0+rowH)
	return j.pdf.Error()
}

func (j *PAVOutstandingJob) drawTableHeader() {
	j.pdf.SetFont(j.font.Family, "B", pavFontPt+0.5)
	last := len(j.spec.headers) - 1
	for i, h := range j.spec.headers {
		ln := 0
		if i == last {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[i], 6.5, j.tr(h), "1", ln, "C", false, 0, "")
	}
}

func (j *PAVOutstandingJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-pavMarginB {
		j.pdf.AddPage()
	}
}
