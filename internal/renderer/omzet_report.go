package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

const (
	omzetMargin   = 10.0
	omzetLineH    = 2.4
	omzetPadV     = 2.6
	omzetHeadH    = 4.0
	omzetBodyPt   = 5.0
	omzetHeadPt   = 4.2
	omzetTotalKey = "TOTAL CV COKRO BERSATU"
)

var omzetMonthKeys = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

var omzetMonthHeaders = [12]string{
	"JANUARI", "FEBRUARI", "MARET", "APRIL", "MEI", "JUNI",
	"JULI", "AGUSTUS", "SEPTEMBER", "OKTOBER", "NOVEMBER", "DESEMBER",
}

// OmzetMeta carries the report year.
type OmzetMeta struct {
	model.ReportMeta
	Year model.FlexString `json:"year"`
}

// OmzetJob renders "LAPORAN ANALISA OMZET". Port of the reportAnalyzer/omzet blade.
type OmzetJob struct {
	fontCfg pdfkit.FontConfig
	meta    OmzetMeta
	pdf     *fpdf.Fpdf
	tr      func(string) string
	widths  [28]float64
	started bool
	no      int
	prevHdr string
}

// NewOmzetJob creates a fresh renderer job.
func NewOmzetJob(font pdfkit.FontConfig) *OmzetJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &OmzetJob{fontCfg: font, no: 1}
}

// InitMeta decodes meta and prepares the PDF.
func (j *OmzetJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, omzetMargin, omzetMargin, omzetMargin, omzetMargin, j.fontCfg)
	if err != nil {
		return err
	}
	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*omzetMargin
	j.widths[0] = 0.02 * tableW
	j.widths[1] = 0.054 * tableW
	for i := 2; i < 28; i++ {
		j.widths[i] = 0.035 * tableW
	}
	pdf.SetCellMargin(0)
	j.pdf, j.tr = pdf, tr
	// PHP (int) of a non-numeric year is 0, so the blade prints -1.
	y, _ := strconv.Atoi(strings.TrimSpace(string(j.meta.Year)))
	j.prevHdr = fmt.Sprintf("TERHADAP %d", y-1)
	return pdf.Error()
}

func (j *OmzetJob) tableW() float64 {
	w := 0.0
	for _, c := range j.widths {
		w += c
	}
	return w
}

func (j *OmzetJob) box(x, y, w, h float64) {
	j.pdf.Rect(x, y, w, h, "DF")
}

// headCell draws a wrapped, centered header cell.
func (j *OmzetJob) headCell(x, y, w, h float64, text string) {
	j.pdf.SetFont(j.fontCfg.Family, "B", omzetHeadPt)
	j.box(x, y, w, h)
	lines := pdfkit.SplitWrapped(j.pdf, j.tr, j.fontCfg.UTF8FontPath != "", text, w-1)
	lh := omzetLineH
	top := y + (h-lh*float64(len(lines)))/2
	for i, l := range lines {
		j.pdf.SetXY(x+0.5, top+lh*float64(i))
		j.pdf.CellFormat(w-1, lh, l, "", 0, "C", false, 0, "")
	}
}

func (j *OmzetJob) drawHeader() {
	x0, y0 := omzetMargin, j.pdf.GetY()
	j.pdf.SetFillColor(0xd9, 0xd9, 0xd9)
	h2 := 2*omzetLineH + 1.6
	j.headCell(x0, y0, j.widths[0], omzetHeadH+h2, "NO")
	j.headCell(x0+j.widths[0], y0, j.widths[1], omzetHeadH+h2, "NAMA OUTLET")
	x := x0 + j.widths[0] + j.widths[1]
	for i := 0; i < 13; i++ {
		title := "TOTAL"
		if i < 12 {
			title = omzetMonthHeaders[i]
		}
		j.headCell(x, y0, j.widths[2+2*i]+j.widths[3+2*i], omzetHeadH, title)
		j.headCell(x, y0+omzetHeadH, j.widths[2+2*i], h2, j.prevHdr)
		j.headCell(x+j.widths[2+2*i], y0+omzetHeadH, j.widths[3+2*i], h2, "TERHADAP TARGET")
		x += j.widths[2+2*i] + j.widths[3+2*i]
	}
	j.pdf.SetXY(x0, y0+omzetHeadH+h2)
}

func (j *OmzetJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.fontCfg.Family, "B", 10)
	j.pdf.CellFormat(j.tableW(), 7, j.tr("LAPORAN ANALISA OMZET"), "", 1, "C", false, 0, "")
	j.pdf.SetFont(j.fontCfg.Family, "", 7.5)
	j.pdf.CellFormat(j.tableW(), 4, j.tr("TAHUN "+string(j.meta.Year)), "", 1, "C", false, 0, "")
	j.pdf.CellFormat(j.tableW(), 4, j.tr("(DALAM BENTUK PROSENTASE)"), "", 1, "C", false, 0, "")
	j.pdf.Ln(4)
	j.drawHeader()
}

// formatOmzetPct mirrors ReportController::formatOmzetPct: negatives in parentheses, zero as "0%".
func formatOmzetPct(d decimal.Decimal) string {
	if d.IsZero() {
		return "0%"
	}
	if d.IsNegative() {
		return "(" + pdfkit.FormatDecimal(d.Abs()) + "%)"
	}
	return pdfkit.FormatDecimal(d) + "%"
}

func (j *OmzetJob) lines(w float64, s, style string) []string {
	j.pdf.SetFont(j.fontCfg.Family, style, omzetBodyPt)
	return pdfkit.SplitWrapped(j.pdf, j.tr, j.fontCfg.UTF8FontPath != "", s, w-1)
}

func (j *OmzetJob) text(x, y, w, h float64, lines []string, align, style string) {
	j.pdf.SetFont(j.fontCfg.Family, style, omzetBodyPt)
	j.box(x, y, w, h)
	top := y + (h-omzetLineH*float64(len(lines)))/2
	for i, l := range lines {
		j.pdf.SetXY(x+0.5, top+omzetLineH*float64(i))
		j.pdf.CellFormat(w-1, omzetLineH, l, "", 0, align, false, 0, "")
	}
}

// DecodeRow draws one outlet row.
func (j *OmzetJob) DecodeRow(dec *json.Decoder) error {
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	var desc string
	if v, ok := raw["Description"]; ok {
		var fs model.FlexString
		if err := json.Unmarshal(v, &fs); err != nil {
			return fmt.Errorf("%w: decode Description: %v", model.ErrInvalidPayload, err)
		}
		desc = string(fs)
	}
	val := func(key string) (decimal.Decimal, error) {
		var fd model.FlexDecimal
		if v, ok := raw[key]; ok {
			if err := json.Unmarshal(v, &fd); err != nil {
				return decimal.Zero, fmt.Errorf("%w: decode %s: %v", model.ErrInvalidPayload, key, err)
			}
		}
		return fd.Decimal, nil
	}
	var vals [26]decimal.Decimal
	for i, m := range omzetMonthKeys {
		var err error
		if vals[2*i], err = val(m + "Prev"); err != nil {
			return err
		}
		if vals[2*i+1], err = val(m + "Target"); err != nil {
			return err
		}
	}
	var err error
	if vals[24], err = val("TotalPrev"); err != nil {
		return err
	}
	if vals[25], err = val("TotalTarget"); err != nil {
		return err
	}

	j.start()
	isTotal := desc == omzetTotalKey
	style := ""
	if isTotal {
		style = "B"
	}
	nameW := j.widths[1]
	if isTotal {
		nameW += j.widths[0]
	}
	nameLines := j.lines(nameW, desc, style)
	rowH := omzetLineH*float64(len(nameLines)) + omzetPadV
	if min := omzetLineH + omzetPadV; rowH < min {
		rowH = min
	}
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+rowH > pageH-omzetMargin {
		j.pdf.AddPage()
		j.drawHeader()
	}
	if isTotal {
		j.pdf.SetFillColor(0xf0, 0xf0, 0xf0)
	} else {
		j.pdf.SetFillColor(0xff, 0xff, 0xff)
	}
	x0, y0 := omzetMargin, j.pdf.GetY()
	if isTotal {
		j.text(x0, y0, nameW, rowH, nameLines, "C", style)
	} else {
		j.text(x0, y0, j.widths[0], rowH, []string{strconv.Itoa(j.no)}, "C", style)
		j.text(x0+j.widths[0], y0, j.widths[1], rowH, nameLines, "L", style)
		j.no++
	}
	x := x0 + j.widths[0] + j.widths[1]
	for i, v := range vals {
		j.text(x, y0, j.widths[2+i], rowH, []string{formatOmzetPct(v)}, "R", style)
		x += j.widths[2+i]
	}
	j.pdf.SetXY(x0, y0+rowH)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *OmzetJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "omzet-analysis.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *OmzetJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo writes the PDF. Empty data still prints title and header, like the blade.
func (j *OmzetJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	return j.pdf.Output(w)
}
