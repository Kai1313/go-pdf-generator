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
	bsReturMargin = 10.0
	bsReturRowH   = 6.0
	bsReturFontPt = 8.0
)

var bsReturMonthHeaders = [12]string{
	"JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE",
	"JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER",
}

// AnnualBSReturMeta carries the report year.
type AnnualBSReturMeta struct {
	model.ReportMeta
	Year model.FlexString `json:"year"`
}

// AnnualBSReturRow is one description with a percentage per month.
type AnnualBSReturRow struct {
	Description string            `json:"Description"`
	Jan         model.FlexDecimal `json:"Jan"`
	Feb         model.FlexDecimal `json:"Feb"`
	Mar         model.FlexDecimal `json:"Mar"`
	Apr         model.FlexDecimal `json:"Apr"`
	May         model.FlexDecimal `json:"May"`
	Jun         model.FlexDecimal `json:"Jun"`
	Jul         model.FlexDecimal `json:"Jul"`
	Aug         model.FlexDecimal `json:"Aug"`
	Sep         model.FlexDecimal `json:"Sep"`
	Oct         model.FlexDecimal `json:"Oct"`
	Nov         model.FlexDecimal `json:"Nov"`
	Dec         model.FlexDecimal `json:"Dec"`
}

func (r AnnualBSReturRow) months() [12]decimal.Decimal {
	return [12]decimal.Decimal{
		r.Jan.Decimal, r.Feb.Decimal, r.Mar.Decimal, r.Apr.Decimal, r.May.Decimal, r.Jun.Decimal,
		r.Jul.Decimal, r.Aug.Decimal, r.Sep.Decimal, r.Oct.Decimal, r.Nov.Decimal, r.Dec.Decimal,
	}
}

// AnnualBSReturJob renders "BS RETUR ANALYSIS REPORT". Port of the reportAnalyzer blade.
type AnnualBSReturJob struct {
	fontCfg pdfkit.FontConfig
	meta    AnnualBSReturMeta
	pdf     *fpdf.Fpdf
	tr      func(string) string
	widths  [13]float64
	started bool
	totals  [12]decimal.Decimal
}

// NewAnnualBSReturJob creates a fresh renderer job.
func NewAnnualBSReturJob(font pdfkit.FontConfig) *AnnualBSReturJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &AnnualBSReturJob{fontCfg: font}
}
// InitMeta decodes meta and prepares the PDF.
func (j *AnnualBSReturJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, bsReturMargin, bsReturMargin, bsReturMargin, bsReturMargin, j.fontCfg)
	if err != nil {
		return err
	}
	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*bsReturMargin
	// Blade widths: first column 22%, month columns 6.5% each.
	j.widths[0] = 0.22 * tableW
	for i := 1; i < 13; i++ {
		j.widths[i] = 0.065 * tableW
	}
	j.pdf, j.tr = pdf, tr
	return pdf.Error()
}

func (j *AnnualBSReturJob) tableW() float64 {
	w := 0.0
	for _, c := range j.widths {
		w += c
	}
	return w
}

func (j *AnnualBSReturJob) cell(x, y, w, h float64, text, align, style string) {
	j.pdf.SetFont(j.fontCfg.Family, style, bsReturFontPt)
	j.pdf.Rect(x, y, w, h, "DF")
	j.pdf.SetXY(x+1.5, y)
	j.pdf.CellFormat(w-3, h, j.tr(text), "", 0, align, false, 0, "")
}

func (j *AnnualBSReturJob) setFill(grey int) {
	j.pdf.SetFillColor(grey, grey, grey)
}

func (j *AnnualBSReturJob) drawHeader() {
	x0, y0 := bsReturMargin, j.pdf.GetY()
	j.setFill(0xd9)
	j.cell(x0, y0, j.widths[0], 2*bsReturRowH, "OUTLET NAME", "C", "B")
	mw := j.tableW() - j.widths[0]
	j.cell(x0+j.widths[0], y0, mw, bsReturRowH, "MONTH", "C", "B")
	x := x0 + j.widths[0]
	for i, m := range bsReturMonthHeaders {
		j.cell(x, y0+bsReturRowH, j.widths[i+1], bsReturRowH, m, "C", "B")
		x += j.widths[i+1]
	}
	j.pdf.SetXY(x0, y0+2*bsReturRowH)
}

func (j *AnnualBSReturJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.fontCfg.Family, "B", 13)
	j.pdf.CellFormat(j.tableW(), 7, j.tr("BS RETUR ANALYSIS REPORT"), "", 1, "C", false, 0, "")
	j.pdf.SetFont(j.fontCfg.Family, "", 10)
	j.pdf.CellFormat(j.tableW(), 5, j.tr("YEAR : "+string(j.meta.Year)), "", 1, "C", false, 0, "")
	j.pdf.CellFormat(j.tableW(), 5, j.tr("(IN PERCENTAGE FORM)"), "", 1, "C", false, 0, "")
	j.pdf.Ln(4)
	j.drawHeader()
}

func (j *AnnualBSReturJob) drawRow(desc string, vals [12]decimal.Decimal) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+bsReturRowH > pageH-bsReturMargin {
		j.pdf.AddPage()
		j.drawHeader()
	}
	total := desc == "TOTAL"
	style, grey := "", 0xff
	if total {
		style, grey = "B", 0xf0
	}
	j.setFill(grey)
	x0, y0 := bsReturMargin, j.pdf.GetY()
	j.cell(x0, y0, j.widths[0], bsReturRowH, desc, "L", style)
	x := x0 + j.widths[0]
	for i, v := range vals {
		j.cell(x, y0, j.widths[i+1], bsReturRowH, pdfkit.FormatDecimal(v)+"%", "R", style)
		x += j.widths[i+1]
	}
	j.pdf.SetXY(x0, y0+bsReturRowH)
}

// DecodeRow draws one row and adds it to the totals.
func (j *AnnualBSReturJob) DecodeRow(dec *json.Decoder) error {
	var row AnnualBSReturRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.start()
	vals := row.months()
	for i, v := range vals {
		j.totals[i] = j.totals[i].Add(v)
	}
	j.drawRow(row.Description, vals)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *AnnualBSReturJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "annual-bs-retur.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *AnnualBSReturJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo draws the TOTAL row and writes the PDF. The blade adds it even when there are no rows.
func (j *AnnualBSReturJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	j.drawRow("TOTAL", j.totals)
	return j.pdf.Output(w)
}
