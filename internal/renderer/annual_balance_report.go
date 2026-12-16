package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

const (
	abMargin = 8.0
	abFontPt = 7.5
	abLineH  = 5.0
	abNameW  = 0.2
)

// AnnualBalanceMeta carries the year and the Trijaya title switch.
type AnnualBalanceMeta struct {
	model.ReportMeta
	Year    model.FlexString `json:"year"`
	Trijaya model.FlexString `json:"trijaya"`
}

type abLeaf struct {
	name string
	val  [12]decimal.Decimal
}

type abGroup3 struct {
	name   string
	val    [12]decimal.Decimal
	leaves []*abLeaf
	index  map[string]*abLeaf
}

type abGroup1 struct {
	name  string
	g3    []*abGroup3
	index map[string]*abGroup3
}

// AnnualBalanceJob buffers one cell per account and month, then draws the 12-month grid at the end.
type AnnualBalanceJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   AnnualBalanceMeta
	detail bool
	title  [2]string // [default, trijaya]
	file   string

	nameW, colW float64

	g1    []*abGroup1
	g1idx map[string]*abGroup1
}

func newAnnualBalanceJob(font pdfkit.FontConfig, detail bool, title [2]string, file string) *AnnualBalanceJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &AnnualBalanceJob{font: font, detail: detail, title: title, file: file, g1idx: map[string]*abGroup1{}}
}

// NewAnnualBalanceSummaryJob creates the Annual Balance (summary) job.
func NewAnnualBalanceSummaryJob(font pdfkit.FontConfig) *AnnualBalanceJob {
	return newAnnualBalanceJob(font, false, [2]string{"Annual Balance", "Neraca Tahunan"}, "annual-balance.pdf")
}

// NewAnnualBalanceDetailJob creates the Annual Balance (detail) job.
func NewAnnualBalanceDetailJob(font pdfkit.FontConfig) *AnnualBalanceJob {
	return newAnnualBalanceJob(font, true, [2]string{"Annual Balance Detail", "Neraca Perbandingan Detail"}, "annual-balance-detail.pdf")
}

// InitMeta decodes meta and prepares the PDF.
func (j *AnnualBalanceJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, abMargin, abMargin, abMargin, abMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr

	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*abMargin
	j.nameW = tableW * abNameW
	j.colW = (tableW - j.nameW) / 12
	return pdf.Error()
}

// DecodeRow decodes one row into the tree.
func (j *AnnualBalanceJob) DecodeRow(dec *json.Decoder) error {
	var row TrialRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}

	// urut counts down from December, like the old blades.
	var urut int
	if _, err := fmt.Sscanf(string(row.Urut), "%d", &urut); err != nil {
		return nil
	}
	col := 12 - urut
	if col < 0 || col > 11 {
		return nil
	}
	v := row.Debet.Add(row.InitialValue.Decimal).Sub(row.Credit.Decimal)

	g1 := j.g1idx[row.Header1]
	if g1 == nil {
		g1 = &abGroup1{name: row.Header1, index: map[string]*abGroup3{}}
		j.g1idx[row.Header1] = g1
		j.g1 = append(j.g1, g1)
	}
	g3 := g1.index[row.Header3]
	if g3 == nil {
		g3 = &abGroup3{name: row.Header3, index: map[string]*abLeaf{}}
		g1.index[row.Header3] = g3
		g1.g3 = append(g1.g3, g3)
	}

	// The old blades overwrite the summary cell but add up the header3 total in detail.
	if !j.detail {
		g3.val[col] = v
		return nil
	}
	g3.val[col] = g3.val[col].Add(v)
	leaf := g3.index[row.NmAcc]
	if leaf == nil {
		leaf = &abLeaf{name: row.NmAcc}
		g3.index[row.NmAcc] = leaf
		g3.leaves = append(g3.leaves, leaf)
	}
	leaf.val[col] = v
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *AnnualBalanceJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.file)
}

// Disposition returns "inline" or "attachment".
func (j *AnnualBalanceJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the buffered tree and writes the PDF.
func (j *AnnualBalanceJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	t := j.title[0]
	if string(j.meta.Trijaya) == "true" {
		t = j.title[1]
	}
	j.pdf.SetFont(j.font.Family, "B", 13)
	j.pdf.CellFormat(0, 8, j.tr(t), "", 1, "C", false, 0, "")
	j.pdf.Ln(2)
	j.drawPeriod()

	if len(j.g1) == 0 {
		j.pdf.Ln(2)
		j.pdf.SetFont(j.font.Family, "B", abFontPt+1.5)
		j.pdf.CellFormat(0, abLineH, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}

	for _, g1 := range j.g1 {
		j.span(g1.name, "B")
		var tot1 [12]decimal.Decimal
		for _, g3 := range g1.g3 {
			if j.detail {
				j.span(g3.name, "B")
				for _, l := range g3.leaves {
					j.line("   "+l.name, &l.val, "", "L")
				}
				j.line("Total "+g3.name, &g3.val, "B", "L")
			} else {
				j.line(g3.name, &g3.val, "", "L")
			}
			for i := range tot1 {
				tot1[i] = tot1[i].Add(g3.val[i])
			}
		}
		j.line("Total "+g1.name, &tot1, "B", "C")
	}
	return j.pdf.Output(w)
}

func (j *AnnualBalanceJob) drawPeriod() {
	j.pdf.SetFont(j.font.Family, "B", abFontPt)
	labels := []string{"Period :"}
	widths := []float64{j.nameW}
	for m := time.January; m <= time.December; m++ {
		labels = append(labels, m.String()+" "+string(j.meta.Year))
		widths = append(widths, j.colW)
	}
	maxLines := 1
	wrapped := make([][]string, len(labels))
	for i, l := range labels {
		wrapped[i] = j.wrap(l, widths[i])
		if len(wrapped[i]) > maxLines {
			maxLines = len(wrapped[i])
		}
	}
	h := float64(maxLines) * abLineH
	x, y := abMargin, j.pdf.GetY()
	for i, lines := range wrapped {
		j.pdf.Rect(x, y, widths[i], h, "D")
		align := "C"
		if i == 0 {
			align = "L"
		}
		top := y + (h-float64(len(lines))*abLineH)/2
		for k, s := range lines {
			j.pdf.SetXY(x, top+float64(k)*abLineH)
			j.pdf.CellFormat(widths[i], abLineH, s, "", 0, align, false, 0, "")
		}
		x += widths[i]
	}
	j.pdf.SetXY(abMargin, y+h)
}

func (j *AnnualBalanceJob) ensureRoom(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-abMargin {
		j.pdf.AddPage()
	}
}

func (j *AnnualBalanceJob) wrap(text string, w float64) []string {
	return pdfkit.SplitWrapped(j.pdf, j.tr, j.font.UTF8FontPath != "", text, w-2)
}

func (j *AnnualBalanceJob) span(label, style string) {
	j.pdf.SetFont(j.font.Family, style, abFontPt)
	w := j.nameW + 12*j.colW
	lines := j.wrap(label, w)
	h := float64(len(lines)) * abLineH
	j.ensureRoom(h)
	x, y := abMargin, j.pdf.GetY()
	j.pdf.Rect(x, y, w, h, "D")
	for k, s := range lines {
		j.pdf.SetXY(x, y+float64(k)*abLineH)
		j.pdf.CellFormat(w, abLineH, s, "", 0, "L", false, 0, "")
	}
	j.pdf.SetXY(x, y+h)
}

func (j *AnnualBalanceJob) line(label string, vals *[12]decimal.Decimal, style, align string) {
	j.pdf.SetFont(j.font.Family, style, abFontPt)
	lines := j.wrap(label, j.nameW)
	h := float64(len(lines)) * abLineH
	j.ensureRoom(h)
	x, y := abMargin, j.pdf.GetY()
	j.pdf.Rect(x, y, j.nameW, h, "D")
	for k, s := range lines {
		j.pdf.SetXY(x, y+float64(k)*abLineH)
		j.pdf.CellFormat(j.nameW, abLineH, s, "", 0, align, false, 0, "")
	}
	j.pdf.SetXY(x+j.nameW, y)
	for _, v := range vals {
		txt := strings.TrimSuffix(pdfkit.FormatDecimal(v.Round(0)), ".00")
		// Numbers cannot wrap, so shrink the font until the value fits.
		size := abFontPt
		for size > 4 {
			j.pdf.SetFont(j.font.Family, style, size)
			if j.pdf.GetStringWidth(txt) <= j.colW-1.5 {
				break
			}
			size -= 0.25
		}
		j.pdf.CellFormat(j.colW, h, txt, "1", 0, "R", false, 0, "")
	}
	j.pdf.SetXY(x, y+h)
}
