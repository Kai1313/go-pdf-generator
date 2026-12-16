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
	plMargin = 10.0
	plFontPt = 9.0
	plLineH  = 4.6
	// Indents in mm, converted from the 20/40/50px paddings of the old blades.
	plIndent2 = 5.0
	plIndent3 = 10.0
	plIndent4 = 12.5
)

// ProfitLossMeta carries the period. coa5 decides whether TOTAL PROFIT is shown.
type ProfitLossMeta struct {
	model.ReportMeta
	Month   model.FlexString `json:"month"`
	Year    model.FlexString `json:"year"`
	Trijaya model.FlexString `json:"trijaya"`
	Coa5    model.FlexString `json:"coa5"`
}

// ProfitLossRow is one stored-procedure row.
type ProfitLossRow struct {
	Header1      string            `json:"header1"`
	Header2      string            `json:"header2"`
	Header3      string            `json:"header3"`
	NmAcc        string            `json:"nm_acc"`
	Debet        model.FlexDecimal `json:"debet"`
	Credit       model.FlexDecimal `json:"credit"`
	InitialValue model.FlexDecimal `json:"initialValue"`
}

type plRow struct {
	h1, h2, h3 string
	name       string
	val        decimal.Decimal
}

// ProfitLossReportJob buffers rows because margins need the PENJUALAN total before the first line is drawn.
type ProfitLossReportJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   ProfitLossMeta
	detail bool
	title  [2]string // [default, trijaya]
	file   string

	colW [3]float64

	rows []plRow
	// Summary merges rows of the same header1|header2|header3 into one line.
	aggIdx map[string]int
	// The blades match PENJUALAN literally.
	sales  decimal.Decimal
	profit decimal.Decimal
}

func newProfitLossJob(font pdfkit.FontConfig, detail bool, title [2]string, file string) *ProfitLossReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &ProfitLossReportJob{font: font, detail: detail, title: title, file: file, aggIdx: map[string]int{}}
}

// NewProfitLossSummaryJob creates the Profit and Loss (summary) job.
func NewProfitLossSummaryJob(font pdfkit.FontConfig) *ProfitLossReportJob {
	return newProfitLossJob(font, false, [2]string{"Profit Loss", "Laba Rugi"}, "profit-loss.pdf")
}

// NewProfitLossDetailJob creates the Profit and Loss (detail) job.
func NewProfitLossDetailJob(font pdfkit.FontConfig) *ProfitLossReportJob {
	return newProfitLossJob(font, true, [2]string{"Profit Loss Detail", "Laba Rugi Detail"}, "profit-loss-detail.pdf")
}

// InitMeta decodes meta and prepares the PDF.
func (j *ProfitLossReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, plMargin, plMargin, plMargin, plMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr

	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*plMargin
	j.colW = [3]float64{tableW * 0.62, tableW * 0.22, tableW * 0.16}
	return pdf.Error()
}

// DecodeRow decodes one row and buffers it.
func (j *ProfitLossReportJob) DecodeRow(dec *json.Decoder) error {
	var r ProfitLossRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	v := r.Credit.Sub(r.Debet.Decimal).Add(r.InitialValue.Decimal)
	j.profit = j.profit.Add(v)
	if r.Header1 == "PENJUALAN" {
		j.sales = j.sales.Add(v)
	}

	if !j.detail {
		key := r.Header1 + "||" + r.Header2 + "||" + r.Header3
		if i, ok := j.aggIdx[key]; ok {
			j.rows[i].val = j.rows[i].val.Add(v)
			return nil
		}
		j.aggIdx[key] = len(j.rows)
	}
	j.rows = append(j.rows, plRow{h1: r.Header1, h2: r.Header2, h3: r.Header3, name: r.NmAcc, val: v})
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *ProfitLossReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.file)
}

// Disposition returns "inline" or "attachment".
func (j *ProfitLossReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the report and writes the PDF.
func (j *ProfitLossReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	j.drawTitle()

	if len(j.rows) == 0 {
		j.pdf.Ln(2)
		j.pdf.SetFont(j.font.Family, "B", plFontPt)
		j.pdf.CellFormat(0, plLineH, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}

	if j.detail {
		j.renderDetail()
	} else {
		j.renderSummary()
	}

	c := string(j.meta.Coa5)
	if c == "" || c == "all" {
		j.blank()
		j.amount("TOTAL PROFIT", 0, "B", 11, j.profit, j.profitMargin())
	}
	return j.pdf.Output(w)
}

func (j *ProfitLossReportJob) drawTitle() {
	t := j.title[0]
	if string(j.meta.Trijaya) == "true" {
		t = j.title[1]
	}
	j.pdf.SetFont(j.font.Family, "B", 13)
	j.pdf.CellFormat(0, 8, j.tr(t), "", 1, "C", false, 0, "")
	j.pdf.SetFont(j.font.Family, "B", 10)
	j.pdf.CellFormat(0, 6, j.tr("Period : "+monthLabel(j.meta.Month, j.meta.Year)), "", 1, "C", false, 0, "")
	j.pdf.Ln(2)
}

// renderSummary follows the state machine of profitandloss-summary.blade.php, including its closing totals after the loop.
func (j *ProfitLossReportJob) renderSummary() {
	var last, typ, head3 string
	var groupTotal, head3Total, h1Total decimal.Decimal

	for _, d := range j.rows {
		if last == "" {
			j.heading(d.h1, 0, "B", "MARGIN")
			if typ == "" {
				j.heading(d.h2, plIndent2, "B", "")
			}
		}
		if head3 != d.h3 && head3 != "" {
			j.amount(head3, plIndent3, "", plFontPt, head3Total, j.margin(head3Total, false))
			head3Total = decimal.Zero
		}
		if typ != d.h2 && typ != "" {
			h1Total = h1Total.Add(groupTotal)
			j.amount("TOTAL "+typ, plIndent2, "BI", plFontPt, groupTotal, j.margin(groupTotal, false))
			if last != d.h1 && last != "" {
				j.amount("TOTAL "+last, 0, "B", plFontPt, h1Total, j.margin(h1Total, true))
				j.blank()
				h1Total = decimal.Zero
				j.heading(d.h1, 0, "B", "")
			} else {
				j.blank()
			}
			groupTotal = decimal.Zero
			j.heading(d.h2, plIndent2, "B", "")
		}
		groupTotal = groupTotal.Add(d.val)
		head3Total = head3Total.Add(d.val)
		head3, last, typ = d.h3, d.h1, d.h2
	}

	j.amount(head3, plIndent3, "", plFontPt, head3Total, j.margin(head3Total, false))
	h1Total = h1Total.Add(groupTotal)
	j.amount("TOTAL "+typ, plIndent2, "BI", plFontPt, groupTotal, j.margin(groupTotal, false))
	j.amount("TOTAL "+last, 0, "B", plFontPt, h1Total, j.margin(h1Total, true))
}

// renderDetail follows profitandloss-detail.blade.php. Its first row prints the header3 heading twice; kept so the PDF matches the old output.
func (j *ProfitLossReportJob) renderDetail() {
	var h1, h2, h3 string
	var groupTotal, head3Total, h1Total decimal.Decimal

	for _, d := range j.rows {
		if h1 == "" {
			j.heading(strings.ToUpper(d.h1), 0, "BIU", "MARGIN")
			j.heading(d.h2, plIndent2, "B", "")
			j.heading(d.h3, plIndent3, "IU", "")
		}
		if h3 != d.h3 && h3 != "" {
			j.amount("TOTAL "+h3, plIndent3, "IU", plFontPt, head3Total, j.margin(head3Total, false))
			head3Total = decimal.Zero
		}
		if h2 != d.h2 && h2 != "" {
			h1Total = h1Total.Add(groupTotal)
			j.amount("TOTAL "+h2, plIndent2, "B", plFontPt, groupTotal, j.margin(groupTotal, false))
			if h1 != d.h1 && h1 != "" {
				j.amount("TOTAL "+h1, 0, "BIU", plFontPt, h1Total, j.margin(h1Total, false))
				j.blank()
				h1Total = decimal.Zero
				j.heading(strings.ToUpper(d.h1), 0, "BIU", "")
			} else {
				j.blank()
			}
			groupTotal = decimal.Zero
			j.heading(d.h2, plIndent2, "B", "")
		}
		if h3 != d.h3 {
			if h2 == d.h3 {
				j.blank()
			}
			j.heading(d.h3, plIndent3, "IU", "")
		}
		j.amount(d.name, plIndent4, "", plFontPt, d.val, j.margin(d.val, false))

		groupTotal = groupTotal.Add(d.val)
		head3Total = head3Total.Add(d.val)
		h1, h2, h3 = d.h1, d.h2, d.h3
	}

	h1Total = h1Total.Add(groupTotal)
	j.amount("TOTAL "+h3, plIndent3, "IU", plFontPt, head3Total, j.margin(head3Total, false))
	j.amount("TOTAL "+h2, plIndent2, "B", plFontPt, groupTotal, j.margin(groupTotal, false))
	j.amount("TOTAL "+h1, 0, "BIU", plFontPt, h1Total, j.margin(h1Total, false))
}

// margin formats v as a percentage of sales. The summary blade prints zero as "(0.00)%" and tests the sign of the
// section total, not of the percentage, for TOTAL header1 lines (byValue); the detail blade prints "0.00%".
func (j *ProfitLossReportJob) margin(v decimal.Decimal, byValue bool) string {
	if j.sales.IsZero() {
		return "0.00%"
	}
	pct := v.Mul(decimal.NewFromInt(100)).Div(j.sales)
	basis := pct
	if byValue {
		basis = v
	}
	positive := basis.IsPositive()
	if j.detail {
		positive = !pct.IsNegative()
	}
	if positive {
		return pdfkit.FormatDecimal(pct) + "%"
	}
	return "(" + pdfkit.FormatDecimal(pct.Abs()) + ")%"
}

// Both blades treat a zero TOTAL PROFIT margin as non-negative.
func (j *ProfitLossReportJob) profitMargin() string {
	if j.sales.IsZero() {
		return "0.00%"
	}
	pct := j.profit.Mul(decimal.NewFromInt(100)).Div(j.sales)
	if pct.IsNegative() {
		return "(" + pdfkit.FormatDecimal(pct.Abs()) + ")%"
	}
	return pdfkit.FormatDecimal(pct) + "%"
}

// Zero prints in parentheses, like the old blades.
func plAmount(v decimal.Decimal) string {
	if v.IsPositive() {
		return pdfkit.FormatDecimal(v)
	}
	return "(" + pdfkit.FormatDecimal(v.Abs()) + ")"
}

func (j *ProfitLossReportJob) ensureRoom() {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+plLineH > pageH-plMargin {
		j.pdf.AddPage()
	}
}

func (j *ProfitLossReportJob) heading(label string, indent float64, style, marginLabel string) {
	j.ensureRoom()
	j.pdf.SetFont(j.font.Family, style, plFontPt)
	j.pdf.SetX(plMargin + indent)
	j.pdf.CellFormat(j.colW[0]+j.colW[1]-indent, plLineH, j.tr(label), "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.colW[2], plLineH, marginLabel, "", 1, "R", false, 0, "")
}

func (j *ProfitLossReportJob) amount(label string, indent float64, style string, size float64, v decimal.Decimal, pct string) {
	j.ensureRoom()
	j.pdf.SetFont(j.font.Family, style, size)
	j.pdf.SetX(plMargin + indent)
	j.pdf.CellFormat(j.colW[0]-indent, plLineH, j.tr(label), "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.colW[1], plLineH, plAmount(v), "", 0, "R", false, 0, "")
	j.pdf.CellFormat(j.colW[2], plLineH, pct, "", 1, "R", false, 0, "")
}

func (j *ProfitLossReportJob) blank() {
	j.ensureRoom()
	j.pdf.Ln(plLineH)
}
