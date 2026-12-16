package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

const (
	apMargin = 10.0
	apFontPt = 7.0
	apLineH  = 4.4
	apNameW  = 0.08
	// Width of a margin column relative to an amount column.
	apPctRatio = 0.6
	// Indents in mm, converted from the paddings of the old blades.
	apIndent2 = 5.0
	apIndent3 = 10.0
	apIndent4 = 15.0
)

var apMonths = [12]string{"JANUARI", "FEBRUARI", "MARET", "APRIL", "MEI", "JUNI", "JULI", "AGUSTUS", "SEPTEMBER", "OKTOBER", "NOVEMBER", "DESEMBER"}

// AnnualProfitLossMeta carries the year and the coa5 filter. The average columns only show without a specific coa5.
type AnnualProfitLossMeta struct {
	model.ReportMeta
	Year model.FlexString `json:"year"`
	Coa5 model.FlexString `json:"coa5"`
}

// AnnualProfitLossRow is one stored-procedure row. B01..B12 are the monthly amounts.
type AnnualProfitLossRow struct {
	Header1     string            `json:"header1"`
	Header2     string            `json:"header2"`
	Header3     string            `json:"header3"`
	NmAcc       string            `json:"nm_acc"`
	Ordering    model.FlexString  `json:"ordering"`
	HeaderOrder model.FlexString  `json:"header_order"`
	AvgBefore   model.FlexDecimal `json:"AVG_BEFORE"`
	B01         model.FlexDecimal `json:"B01"`
	B02         model.FlexDecimal `json:"B02"`
	B03         model.FlexDecimal `json:"B03"`
	B04         model.FlexDecimal `json:"B04"`
	B05         model.FlexDecimal `json:"B05"`
	B06         model.FlexDecimal `json:"B06"`
	B07         model.FlexDecimal `json:"B07"`
	B08         model.FlexDecimal `json:"B08"`
	B09         model.FlexDecimal `json:"B09"`
	B10         model.FlexDecimal `json:"B10"`
	B11         model.FlexDecimal `json:"B11"`
	B12         model.FlexDecimal `json:"B12"`
	Total       model.FlexDecimal `json:"total"`
	ValueTarget model.FlexDecimal `json:"value_target"`
}

type apRow struct {
	h1, h2, h3 string
	name       string
	order      decimal.Decimal
	avgBefore  decimal.Decimal
	months     [12]decimal.Decimal
	total      decimal.Decimal
	target     decimal.Decimal
}

type apKind int

const (
	apHeader apKind = iota
	apSubtotal
	apDetail
	apGrandMonthly
	apGrandYear
)

// apLine is one printed line. Margins are ratios, not percentages.
type apLine struct {
	kind   apKind
	level  int
	label  string
	avg    decimal.Decimal
	mAvg   decimal.Decimal
	months [12]decimal.Decimal
	mMonth [12]decimal.Decimal
	total  decimal.Decimal
	mTotal decimal.Decimal
	target decimal.Decimal
	mTgt   decimal.Decimal
	pen    decimal.Decimal
	mPen   decimal.Decimal
}

type apTotals struct {
	avg    decimal.Decimal
	months [12]decimal.Decimal
	total  decimal.Decimal
	target decimal.Decimal
}

// AnnualProfitLossJob buffers all rows because every margin needs the PENJUALAN totals before the first line is drawn.
type AnnualProfitLossJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   AnnualProfitLossMeta
	detail bool
	file   string

	labelW, amtW, pctW float64
	showAvg            bool
	filledNow          bool

	rows []apRow
}

func newAnnualProfitLossJob(font pdfkit.FontConfig, detail bool, file string) *AnnualProfitLossJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &AnnualProfitLossJob{font: font, detail: detail, file: file}
}

// NewAnnualProfitLossSummaryJob creates the Annual Profit and Loss (summary) job.
func NewAnnualProfitLossSummaryJob(font pdfkit.FontConfig) *AnnualProfitLossJob {
	return newAnnualProfitLossJob(font, false, "annual-profit-loss.pdf")
}

// NewAnnualProfitLossDetailJob creates the Annual Profit and Loss (detail) job.
func NewAnnualProfitLossDetailJob(font pdfkit.FontConfig) *AnnualProfitLossJob {
	return newAnnualProfitLossJob(font, true, "annual-profit-loss-detail.pdf")
}

// InitMeta decodes meta and prepares the PDF.
func (j *AnnualProfitLossJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, apMargin, apMargin, apMargin, apMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr

	c := strings.ToLower(strings.TrimSpace(string(j.meta.Coa5)))
	j.showAvg = c == "" || c == "all"

	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*apMargin
	j.labelW = tableW * apNameW
	amtCols := 13
	if j.showAvg {
		amtCols = 14
	}
	amtCols += 3 // pencapaian, budget, penyerapan
	j.amtW = (tableW - j.labelW) / (float64(amtCols) * (1 + apPctRatio))
	j.pctW = j.amtW * apPctRatio
	return pdf.Error()
}

// DecodeRow decodes one row and buffers it.
func (j *AnnualProfitLossJob) DecodeRow(dec *json.Decoder) error {
	var r AnnualProfitLossRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	row := apRow{
		h1: r.Header1, h2: r.Header2, h3: r.Header3, name: r.NmAcc,
		avgBefore: r.AvgBefore.Decimal, total: r.Total.Decimal, target: r.ValueTarget.Decimal,
		order: apOrder(r.Ordering, r.HeaderOrder),
	}
	row.months = [12]decimal.Decimal{
		r.B01.Decimal, r.B02.Decimal, r.B03.Decimal, r.B04.Decimal, r.B05.Decimal, r.B06.Decimal,
		r.B07.Decimal, r.B08.Decimal, r.B09.Decimal, r.B10.Decimal, r.B11.Decimal, r.B12.Decimal,
	}
	j.rows = append(j.rows, row)
	return nil
}

// apOrder uses ordering unless it is empty or zero, then header_order; rows without either go last.
func apOrder(ordering, headerOrder model.FlexString) decimal.Decimal {
	if d, err := decimal.NewFromString(strings.TrimSpace(string(ordering))); err == nil && !d.IsZero() {
		return d
	}
	if d, err := decimal.NewFromString(strings.TrimSpace(string(headerOrder))); err == nil {
		return d
	}
	return decimal.NewFromInt(999999)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *AnnualProfitLossJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.file)
}

// Disposition returns "inline" or "attachment".
func (j *AnnualProfitLossJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

type apGroup struct {
	name string
	kids []*apGroup
	idx  map[string]*apGroup
	rows []apRow
}

func (g *apGroup) child(name string) *apGroup {
	if c := g.idx[name]; c != nil {
		return c
	}
	c := &apGroup{name: name, idx: map[string]*apGroup{}}
	g.idx[name] = c
	g.kids = append(g.kids, c)
	return c
}

// ordered sorts by (order, header1) and then groups by first appearance, like the old controller.
func (j *AnnualProfitLossJob) ordered() []apRow {
	rows := append([]apRow(nil), j.rows...)
	sort.SliceStable(rows, func(a, b int) bool {
		if c := rows[a].order.Cmp(rows[b].order); c != 0 {
			return c < 0
		}
		return rows[a].h1 < rows[b].h1
	})
	root := &apGroup{idx: map[string]*apGroup{}}
	for _, r := range rows {
		g3 := root.child(r.h1).child(r.h2).child(r.h3)
		g3.rows = append(g3.rows, r)
	}
	var out []apRow
	for _, g1 := range root.kids {
		for _, g2 := range g1.kids {
			for _, g3 := range g2.kids {
				out = append(out, g3.rows...)
			}
		}
	}
	return out
}

func apRatio(num, den decimal.Decimal) decimal.Decimal {
	if den.IsZero() {
		return decimal.Zero
	}
	return num.Div(den)
}

// build follows buildAnnualProfitLossReportData in ReportController.php.
func (j *AnnualProfitLossJob) build() []apLine {
	list := j.ordered()

	var salesAvg, salesTotal, salesTarget decimal.Decimal
	var salesMonths [12]decimal.Decimal
	for _, r := range list {
		if r.h1 != "PENJUALAN" {
			continue
		}
		salesAvg = salesAvg.Add(r.avgBefore)
		for m := range salesMonths {
			salesMonths[m] = salesMonths[m].Add(r.months[m])
		}
		salesTotal = salesTotal.Add(r.total)
		salesTarget = salesTarget.Add(r.target)
	}

	var lines []apLine
	var levels [4]apTotals
	var lastH1, lastH2, lastH3 string
	var gAvg, gTotal, gTarget, gPen decimal.Decimal
	var gMonths [12]decimal.Decimal
	twelve := decimal.NewFromInt(12)

	subtotal := func(level int, label string) {
		t := levels[level]
		l := apLine{
			kind: apSubtotal, level: level, label: "TOTAL " + label,
			avg: t.avg, mAvg: apRatio(t.avg.Mul(twelve), salesAvg),
			months: t.months, total: t.total, mTotal: apRatio(t.total, salesTotal),
			target: t.target, mTgt: apRatio(t.target, salesTarget),
			pen: t.total.Sub(t.target),
		}
		l.mPen = apRatio(l.pen, t.target)
		for m := range l.mMonth {
			l.mMonth[m] = apRatio(t.months[m], salesMonths[m])
		}
		lines = append(lines, l)
		levels[level] = apTotals{}
	}
	header := func(level int, label string) {
		lines = append(lines, apLine{kind: apHeader, level: level, label: label})
	}

	for _, r := range list {
		h1, h2, h3 := strings.TrimSpace(r.h1), strings.TrimSpace(r.h2), strings.TrimSpace(r.h3)

		if lastH1 != h1 {
			if lastH1 != "" {
				if j.detail && lastH3 != "" {
					subtotal(3, lastH3)
					lastH3 = ""
				}
				if lastH2 != "" {
					subtotal(2, lastH2)
					lastH2 = ""
				}
				subtotal(1, lastH1)
			}
			header(1, h1)
			lastH1, lastH2, lastH3 = h1, "", ""
		}
		if lastH2 != h2 {
			if lastH2 != "" {
				if j.detail && lastH3 != "" {
					subtotal(3, lastH3)
					lastH3 = ""
				}
				subtotal(2, lastH2)
			}
			header(2, h2)
			lastH2, lastH3 = h2, ""
		}
		if j.detail && lastH3 != h3 {
			if lastH3 != "" {
				subtotal(3, lastH3)
			}
			if h3 != "" {
				header(3, h3)
				lastH3 = h3
			} else {
				lastH3 = ""
			}
		}

		avg := r.avgBefore.Div(twelve)
		pen := r.total.Sub(r.target)
		l := apLine{
			kind: apDetail, label: r.h3,
			avg: avg, mAvg: apRatio(r.avgBefore, salesAvg),
			months: r.months, total: r.total, mTotal: apRatio(r.total, salesTotal),
			target: r.target, mTgt: apRatio(r.target, salesTarget),
			pen: pen, mPen: apRatio(pen, r.target),
		}
		if j.detail {
			l.label = r.name
		}
		for m := range l.mMonth {
			l.mMonth[m] = apRatio(r.months[m], salesMonths[m])
		}
		lines = append(lines, l)

		upTo := 2
		if j.detail && lastH3 != "" {
			upTo = 3
		}
		for lv := 1; lv <= upTo; lv++ {
			t := &levels[lv]
			t.avg = t.avg.Add(avg)
			for m := range t.months {
				t.months[m] = t.months[m].Add(r.months[m])
			}
			t.total = t.total.Add(r.total)
			t.target = t.target.Add(r.target)
		}
		gAvg = gAvg.Add(avg)
		for m := range gMonths {
			gMonths[m] = gMonths[m].Add(r.months[m])
		}
		gTotal = gTotal.Add(r.total)
		gTarget = gTarget.Add(r.target)
		gPen = gPen.Add(pen)
	}

	if len(list) == 0 {
		return lines
	}
	if j.detail && lastH3 != "" {
		subtotal(3, lastH3)
	}
	if lastH2 != "" {
		subtotal(2, lastH2)
	}
	if lastH1 != "" {
		subtotal(1, lastH1)
	}

	gl := apLine{
		kind: apGrandMonthly, label: "LABA RUGI PER BULAN: ",
		avg: gAvg, mAvg: apRatio(gAvg.Mul(twelve), salesAvg),
		months: gMonths, total: gTotal, mTotal: apRatio(gTotal, salesTotal),
		target: gTarget, mTgt: apRatio(gTarget, salesTarget),
		pen: gPen, mPen: apRatio(gPen, gTarget),
	}
	var yearSum decimal.Decimal
	for m := range gMonths {
		gl.mMonth[m] = apRatio(gMonths[m], salesMonths[m])
		yearSum = yearSum.Add(gMonths[m])
	}
	lines = append(lines, gl, apLine{kind: apGrandYear, label: "LR " + string(j.meta.Year) + " Total : ", total: yearSum})
	return lines
}

// RenderTo draws the report and writes the PDF.
func (j *AnnualProfitLossJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	j.drawHead()

	lines := j.build()
	if len(lines) == 0 {
		j.pdf.Ln(2)
		j.pdf.SetFont(j.font.Family, "B", apFontPt+2)
		j.pdf.CellFormat(0, apLineH, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	for _, l := range lines {
		j.drawLine(l)
	}
	return j.pdf.Output(w)
}

func (j *AnnualProfitLossJob) headLabels() []string {
	year := string(j.meta.Year)
	before := year
	if y, err := strconv.Atoi(year); err == nil {
		before = strconv.Itoa(y - 1)
	}
	budgetMargin := "MARGIN BUDGET AVERAGE " + year
	if j.detail {
		budgetMargin = "MARGIN BUDGET TAHUN " + year
	}
	var out []string
	if j.showAvg {
		out = append(out, "AVERAGE TAHUN "+before, "MARGIN AVERAGE "+before)
	}
	for _, m := range apMonths {
		out = append(out, m, "MARGIN "+m+" %")
	}
	return append(out,
		"PENCAPAIAN "+year, "MARGIN PENCAPAIAN "+year,
		"BUDGET TAHUN "+year, budgetMargin,
		"PENYERAPAN TAHUN "+year, "MARGIN PENYERAPAN "+year,
	)
}

// colWidth alternates amount and margin columns after the label.
func (j *AnnualProfitLossJob) colWidth(i int) float64 {
	if i%2 == 0 {
		return j.amtW
	}
	return j.pctW
}

func (j *AnnualProfitLossJob) drawHead() {
	labels := append([]string{"KETERANGAN"}, j.headLabels()...)
	widths := make([]float64, len(labels))
	widths[0] = j.labelW
	for i := 1; i < len(labels); i++ {
		widths[i] = j.colWidth(i - 1)
	}

	j.pdf.SetFont(j.font.Family, "B", apFontPt)
	wrapped := make([][]string, len(labels))
	maxLines := 1
	for i, l := range labels {
		wrapped[i] = pdfkit.SplitWrapped(j.pdf, j.tr, j.font.UTF8FontPath != "", l, widths[i]-2)
		if len(wrapped[i]) > maxLines {
			maxLines = len(wrapped[i])
		}
	}
	h := float64(maxLines) * apLineH
	x, y := apMargin, j.pdf.GetY()
	j.pdf.SetFillColor(224, 224, 224)
	for i, lines := range wrapped {
		j.pdf.Rect(x, y, widths[i], h, "DF")
		top := y + (h-float64(len(lines))*apLineH)/2
		for k, s := range lines {
			j.pdf.SetXY(x, top+float64(k)*apLineH)
			j.pdf.CellFormat(widths[i], apLineH, s, "", 0, "C", false, 0, "")
		}
		x += widths[i]
	}
	j.pdf.SetXY(apMargin, y+h)
}

func apPct(r decimal.Decimal) string {
	return pdfkit.FormatDecimal(r.Mul(decimal.NewFromInt(100))) + "%"
}

func (j *AnnualProfitLossJob) cells(l apLine) []string {
	var out []string
	if j.showAvg {
		out = append(out, pdfkit.FormatDecimal(l.avg), apPct(l.mAvg))
	}
	for m := range l.months {
		out = append(out, pdfkit.FormatDecimal(l.months[m]), apPct(l.mMonth[m]))
	}
	return append(out,
		pdfkit.FormatDecimal(l.total), apPct(l.mTotal),
		pdfkit.FormatDecimal(l.target), apPct(l.mTgt),
		pdfkit.FormatDecimal(l.pen), apPct(l.mPen),
	)
}

func (j *AnnualProfitLossJob) bodyW() float64 {
	n := len(j.headLabels())
	var w float64
	for i := 0; i < n; i++ {
		w += j.colWidth(i)
	}
	return w
}

// wrap splits text to the cell width using the current font.
func (j *AnnualProfitLossJob) wrap(text string, w float64) []string {
	return pdfkit.SplitWrapped(j.pdf, j.tr, j.font.UTF8FontPath != "", text, w-2)
}

// fitCell prints a number that cannot wrap, shrinking the font until it fits.
func (j *AnnualProfitLossJob) fitCell(w, h float64, s, style string) {
	size := apFontPt
	for size > 4 {
		j.pdf.SetFont(j.font.Family, style, size)
		if j.pdf.GetStringWidth(s) <= w-1.5 {
			break
		}
		size -= 0.25
	}
	j.pdf.CellFormat(w, h, s, "1", 0, "R", j.filledNow, 0, "")
	j.pdf.SetFont(j.font.Family, style, apFontPt)
}

// labelBox draws a bordered label cell with wrapped text, indented, in the given height.
func (j *AnnualProfitLossJob) labelBox(x, y, w, h, indent float64, lines []string, filled bool) {
	mode := "D"
	if filled {
		mode = "DF"
	}
	j.pdf.Rect(x, y, w, h, mode)
	for k, s := range lines {
		j.pdf.SetXY(x+indent, y+float64(k)*apLineH)
		j.pdf.CellFormat(w-indent, apLineH, s, "", 0, "L", false, 0, "")
	}
}

func (j *AnnualProfitLossJob) drawLine(l apLine) {
	style, indent := "", 0.0
	filled := true
	switch {
	case l.kind == apHeader || l.kind == apSubtotal:
		switch l.level {
		case 1:
			j.pdf.SetFillColor(0, 255, 255)
			style = "BIU"
		case 2:
			j.pdf.SetFillColor(192, 192, 192)
			style, indent = "B", apIndent2
		default:
			j.pdf.SetFillColor(173, 216, 230)
			style, indent = "BI", apIndent3
		}
	case l.kind == apGrandMonthly:
		j.pdf.SetFillColor(227, 226, 225)
		style = "B"
	case l.kind == apGrandYear:
		filled = false
		style = "B"
	default:
		filled = false
		indent = apIndent3
		if j.detail {
			indent = apIndent4
		}
	}
	j.filledNow = filled
	j.pdf.SetFont(j.font.Family, style, apFontPt)

	// Header lines span the whole row; the others wrap inside the label column.
	labelW := j.labelW
	if l.kind == apHeader {
		labelW += j.bodyW()
	}
	lines := j.wrap(l.label, labelW-indent)
	h := float64(len(lines)) * apLineH

	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-apMargin {
		j.pdf.AddPage()
		j.drawHead()
		j.pdf.SetFont(j.font.Family, style, apFontPt)
	}
	x, y := apMargin, j.pdf.GetY()
	j.labelBox(x, y, labelW, h, indent, lines, filled)

	switch l.kind {
	case apHeader:
		j.pdf.SetXY(x, y+h)
		return
	case apGrandYear:
		j.pdf.SetXY(x+labelW, y)
		j.pdf.CellFormat(j.bodyW(), h, pdfkit.FormatDecimal(l.total), "1", 1, "L", false, 0, "")
		return
	}

	j.pdf.SetXY(x+labelW, y)
	for i, s := range j.cells(l) {
		j.fitCell(j.colWidth(i), h, s, style)
	}
	j.pdf.SetXY(x, y+h)
	if l.kind == apGrandMonthly {
		j.pdf.Ln(2 * apLineH)
	}
}
