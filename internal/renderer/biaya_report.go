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
	biayaMargin = 10.0
	biayaFontPt = 7.5
	biayaLineH  = 4.2
)

var biayaMonthHeaders = [12]string{
	"JANUARI", "FEBRUARI", "MARET", "APRIL", "MEI", "JUNI",
	"JULI", "AGUSTUS", "SEPTEMBER", "OKTOBER", "NOVEMBER", "DESEMBER",
}

// biayaTable draws bordered rows with fixed column widths. Shared by the yearly and monthly cost reports.
type biayaTable struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	widths []float64
	// Columns from textCols on are numbers: right-aligned and shrunk to fit instead of wrapped.
	textCols int
	// numCols overrides textCols when numbers and text columns are mixed.
	numCols []bool
	header  []string
	started  bool
	title    []string
}

func (t *biayaTable) setup(meta model.ReportMeta, font pdfkit.FontConfig, ratios []float64, textCols int, header, title []string) error {
	pdf, tr, err := pdfkit.NewPDF(meta.Orientation, meta.Paper, biayaMargin, biayaMargin, biayaMargin, biayaMargin, font)
	if err != nil {
		return err
	}
	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*biayaMargin
	t.widths = make([]float64, len(ratios))
	for i, r := range ratios {
		t.widths[i] = r * tableW
	}
	t.pdf, t.tr, t.font = pdf, tr, font
	t.textCols, t.header, t.title = textCols, header, title
	return pdf.Error()
}

func (t *biayaTable) isNumeric(i int) bool {
	if t.numCols != nil {
		return t.numCols[i]
	}
	return i >= t.textCols
}

// drawSpanRow draws a row whose first `span` columns are merged into one cell. Used for "Total" rows.
func (t *biayaTable) drawSpanRow(span, textCols int, cells []string, style string) {
	merged := []float64{0}
	for _, w := range t.widths[:span] {
		merged[0] += w
	}
	merged = append(merged, t.widths[span:]...)
	// A page break inside drawRow would redraw the header with the merged widths.
	t.ensureRoom(2*biayaLineH + 2)
	w, tc, nc := t.widths, t.textCols, t.numCols
	t.widths, t.textCols, t.numCols = merged, textCols, nil
	t.drawRow(cells, style, false)
	t.widths, t.textCols, t.numCols = w, tc, nc
}

func (t *biayaTable) tableW() float64 {
	w := 0.0
	for _, c := range t.widths {
		w += c
	}
	return w
}

// start adds page 1 with the centered title lines and the table header.
func (t *biayaTable) start() {
	if t.started {
		return
	}
	t.started = true
	t.pdf.AddPage()
	t.pdf.SetFont(t.font.Family, "B", 12)
	for _, line := range t.title {
		t.pdf.CellFormat(t.tableW(), 6, t.tr(line), "", 1, "C", false, 0, "")
	}
	t.pdf.Ln(2)
	t.drawRow(t.header, "B", true)
}

func (t *biayaTable) ensureRoom(h float64) {
	_, pageH := t.pdf.GetPageSize()
	if t.pdf.GetY()+h > pageH-biayaMargin {
		t.pdf.AddPage()
		t.drawRow(t.header, "B", true)
	}
}

func (t *biayaTable) drawRow(cells []string, style string, header bool) {
	t.pdf.SetFont(t.font.Family, style, biayaFontPt)
	isUTF8 := t.font.UTF8FontPath != ""
	lines := make([][]string, len(cells))
	maxLines := 1
	for i, c := range cells {
		if !t.isNumeric(i) || header {
			lines[i] = pdfkit.SplitWrapped(t.pdf, t.tr, isUTF8, c, t.widths[i]-2)
		} else {
			lines[i] = []string{c}
		}
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*biayaLineH + 0.8
	if !header {
		t.ensureRoom(h)
	}
	x0, y0 := biayaMargin, t.pdf.GetY()
	x := x0
	for i, ls := range lines {
		w := t.widths[i]
		t.pdf.Rect(x, y0, w, h, "D")
		align := "L"
		if header {
			align = "C"
		} else if t.isNumeric(i) {
			align = "R"
			// Numbers cannot wrap, so shrink the font until the value fits.
			size := biayaFontPt
			for size > 4 {
				t.pdf.SetFont(t.font.Family, style, size)
				if t.pdf.GetStringWidth(ls[0]) <= w-2.5 {
					break
				}
				size -= 0.25
			}
		}
		top := y0 + (h-float64(len(ls))*biayaLineH)/2
		for k, s := range ls {
			t.pdf.SetXY(x+1, top+float64(k)*biayaLineH)
			t.pdf.CellFormat(w-2, biayaLineH, s, "", 0, align, false, 0, "")
		}
		t.pdf.SetFont(t.font.Family, style, biayaFontPt)
		x += w
	}
	t.pdf.SetXY(x0, y0+h)
}

// drawEmpty draws one "Data tidak ditemukan" row under the header.
func (t *biayaTable) drawEmpty() {
	t.start()
	y := t.pdf.GetY()
	t.pdf.Rect(biayaMargin, y, t.tableW(), 6, "D")
	t.pdf.SetFont(t.font.Family, "", biayaFontPt+1)
	t.pdf.CellFormat(t.tableW(), 6, "Data tidak ditemukan", "", 1, "C", false, 0, "")
}

// biayaAccounting shows non-positive values in parentheses, like the old monthly blade (zero too).
func biayaAccounting(d decimal.Decimal) string {
	if d.IsPositive() {
		return pdfkit.FormatDecimalEU(d)
	}
	return "(" + pdfkit.FormatDecimalEU(d.Abs()) + ")"
}

func biayaDisposition(m model.ReportMeta) string {
	if m.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// BiayaTahunanMeta carries the report year.
type BiayaTahunanMeta struct {
	model.ReportMeta
	Year model.FlexString `json:"year"`
}

// BiayaTahunanRow is one cost account with one amount per month.
type BiayaTahunanRow struct {
	NmAcc  string            `json:"nm_acc"`
	NoAcc4 model.FlexString  `json:"no_acc4"`
	Jan    model.FlexDecimal `json:"jan"`
	Feb    model.FlexDecimal `json:"feb"`
	Mar    model.FlexDecimal `json:"mar"`
	Apr    model.FlexDecimal `json:"apr"`
	May    model.FlexDecimal `json:"may"`
	Jun    model.FlexDecimal `json:"jun"`
	Jul    model.FlexDecimal `json:"jul"`
	Aug    model.FlexDecimal `json:"aug"`
	Sep    model.FlexDecimal `json:"sep"`
	Okt    model.FlexDecimal `json:"okt"`
	Nov    model.FlexDecimal `json:"nov"`
	Des    model.FlexDecimal `json:"des"`
}

func (r BiayaTahunanRow) months() [12]decimal.Decimal {
	return [12]decimal.Decimal{
		r.Jan.Decimal, r.Feb.Decimal, r.Mar.Decimal, r.Apr.Decimal, r.May.Decimal, r.Jun.Decimal,
		r.Jul.Decimal, r.Aug.Decimal, r.Sep.Decimal, r.Okt.Decimal, r.Nov.Decimal, r.Des.Decimal,
	}
}

// BiayaTahunanJob streams the "Report Biaya Tahunan" rows straight into the table.
type BiayaTahunanJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	meta    BiayaTahunanMeta
	rows    int
	totals  [12]decimal.Decimal
	grand   decimal.Decimal
}

// NewBiayaTahunanJob creates a fresh renderer job.
func NewBiayaTahunanJob(font pdfkit.FontConfig) *BiayaTahunanJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &BiayaTahunanJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *BiayaTahunanJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	ratios := []float64{0.17, 0.07}
	header := []string{"URAIAN", "NO PERK"}
	for _, m := range biayaMonthHeaders {
		ratios = append(ratios, 0.06)
		header = append(header, m)
	}
	ratios = append(ratios, 0.07)
	header = append(header, "TOTAL")
	return j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg, ratios, 2, header,
		[]string{"Report Biaya Tahunan " + string(j.meta.Year)})
}

// DecodeRow draws one account row and adds it to the totals.
func (j *BiayaTahunanJob) DecodeRow(dec *json.Decoder) error {
	var row BiayaTahunanRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.start()
	j.rows++

	cells := []string{row.NmAcc, string(row.NoAcc4)}
	rowTotal := decimal.Zero
	for i, v := range row.months() {
		j.totals[i] = j.totals[i].Add(v)
		rowTotal = rowTotal.Add(v)
		cells = append(cells, pdfkit.FormatDecimalEU(v))
	}
	j.grand = j.grand.Add(rowTotal)
	cells = append(cells, pdfkit.FormatDecimalEU(rowTotal))
	j.drawRow(cells, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *BiayaTahunanJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "biaya-tahunan.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *BiayaTahunanJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *BiayaTahunanJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rows == 0 {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	cells := []string{"Total", ""}
	for _, v := range j.totals {
		cells = append(cells, pdfkit.FormatDecimalEU(v))
	}
	cells = append(cells, pdfkit.FormatDecimalEU(j.grand))
	j.drawRow(cells, "B", false)
	return j.pdf.Output(w)
}

// BiayaBulananMeta carries the month name (month_name, because the API body already has a numeric "month"), year and company.
type BiayaBulananMeta struct {
	model.ReportMeta
	MonthName model.FlexString `json:"month_name"`
	Year      model.FlexString `json:"year"`
	Company   struct {
		CompanyName string `json:"company_name"`
	} `json:"company"`
}

// BiayaBulananRow is one cost account with its monthly total.
type BiayaBulananRow struct {
	NmAcc  string            `json:"nm_acc"`
	NoAcc4 model.FlexString  `json:"no_acc4"`
	Total  model.FlexDecimal `json:"Total"`
}

// BiayaBulananJob streams the "Report Biaya Bulanan" rows straight into the table.
type BiayaBulananJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	meta    BiayaBulananMeta
	rows    int
	total   decimal.Decimal
}

// NewBiayaBulananJob creates a fresh renderer job.
func NewBiayaBulananJob(font pdfkit.FontConfig) *BiayaBulananJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &BiayaBulananJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *BiayaBulananJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg, []float64{0.6, 0.15, 0.25}, 2,
		[]string{"URAIAN", "NO. PERK", "TOTAL"},
		[]string{
			j.meta.Company.CompanyName,
			"Report Biaya Bulanan",
			fmt.Sprintf("Periode %s %s", j.meta.MonthName, j.meta.Year),
		})
}

// DecodeRow draws one account row and adds it to the total.
func (j *BiayaBulananJob) DecodeRow(dec *json.Decoder) error {
	var row BiayaBulananRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.start()
	j.rows++
	j.total = j.total.Add(row.Total.Decimal)
	j.drawRow([]string{row.NmAcc, string(row.NoAcc4), biayaAccounting(row.Total.Decimal)}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *BiayaBulananJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "biaya-bulanan.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *BiayaBulananJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *BiayaBulananJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rows == 0 {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	j.drawRow([]string{"Total", "", biayaAccounting(j.total)}, "B", false)
	return j.pdf.Output(w)
}
