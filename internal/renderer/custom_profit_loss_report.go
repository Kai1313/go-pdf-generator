package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

const cpNameW = 0.2

// CustomProfitLossMeta carries the month range. The stored procedure echoes these fields at the top level.
type CustomProfitLossMeta struct {
	model.ReportMeta
	StartMonth model.FlexString `json:"start_month"`
	StartYear  model.FlexString `json:"start_year"`
	EndMonth   model.FlexString `json:"end_month"`
	EndYear    model.FlexString `json:"end_year"`
}

// CustomProfitLossRow is one stored-procedure row: one account group in one month.
type CustomProfitLossRow struct {
	Header1     string            `json:"header1"`
	Header2     string            `json:"header2"`
	Header3     string            `json:"header3"`
	NmAcc       string            `json:"nm_acc"`
	Month       model.FlexString  `json:"bulan"`
	Year        model.FlexString  `json:"tahun"`
	Ordering    model.FlexString  `json:"ordering"`
	HeaderOrder model.FlexString  `json:"header_order"`
	AvgBefore   model.FlexDecimal `json:"AVG_BEFORE"`
	Balance     model.FlexDecimal `json:"Balance"`
	ValueTarget model.FlexDecimal `json:"value_target"`
}

// cpRow is one pivoted group: the months are summed into a column per month.
type cpRow struct {
	h1, h2, h3, name string
	ordering, hOrder *decimal.Decimal
	avgBefore        decimal.Decimal
	months           map[int]decimal.Decimal
	total            decimal.Decimal
	target           decimal.Decimal
}

// cpLine is one printed line. Cells are already formatted like the old blade printed them.
type cpLine struct {
	kind  apKind
	level int
	label string
	cells []string
}

// CustomProfitLossJob buffers all rows because every margin needs the PENJUALAN totals before the first line is drawn.
type CustomProfitLossJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   CustomProfitLossMeta
	detail bool
	file   string

	labelW, amtW, pctW float64
	filledNow          bool

	keys   []int // year*100+month, in column order
	labels []string
	rows   []CustomProfitLossRow
}

func newCustomProfitLossJob(font pdfkit.FontConfig, detail bool, file string) *CustomProfitLossJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &CustomProfitLossJob{font: font, detail: detail, file: file}
}

// NewCustomProfitLossSummaryJob creates the Profit and Loss Custom Range (summary) job.
func NewCustomProfitLossSummaryJob(font pdfkit.FontConfig) *CustomProfitLossJob {
	return newCustomProfitLossJob(font, false, "profit-loss-custom.pdf")
}

// NewCustomProfitLossDetailJob creates the Profit and Loss Custom Range (detail) job.
func NewCustomProfitLossDetailJob(font pdfkit.FontConfig) *CustomProfitLossJob {
	return newCustomProfitLossJob(font, true, "profit-loss-custom-detail.pdf")
}

func cpAtoi(s model.FlexString) (int, error) {
	return strconv.Atoi(strings.TrimSpace(string(s)))
}

// InitMeta decodes meta, builds the month columns and prepares the PDF.
func (j *CustomProfitLossJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	sm, e1 := cpAtoi(j.meta.StartMonth)
	sy, e2 := cpAtoi(j.meta.StartYear)
	em, e3 := cpAtoi(j.meta.EndMonth)
	ey, e4 := cpAtoi(j.meta.EndYear)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || sm < 1 || sm > 12 || em < 1 || em > 12 {
		return fmt.Errorf("%w: start_month, start_year, end_month and end_year are required", model.ErrInvalidPayload)
	}
	if sy*12+sm > ey*12+em {
		return fmt.Errorf("%w: start of range is after the end", model.ErrInvalidPayload)
	}
	for i := sy*12 + sm - 1; i <= ey*12+em-1; i++ {
		y, m := i/12, i%12+1
		j.keys = append(j.keys, y*100+m)
		j.labels = append(j.labels, apMonths[m-1]+" "+strconv.Itoa(y))
	}

	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, apMargin, apMargin, apMargin, apMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr

	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*apMargin
	j.labelW = tableW * cpNameW
	amtCols := 1 + len(j.keys) + 3 // average, months, pencapaian/budget/penyerapan
	j.amtW = (tableW - j.labelW) / (float64(amtCols) * (1 + apPctRatio))
	j.pctW = j.amtW * apPctRatio
	return pdf.Error()
}

// DecodeRow decodes one row and buffers it.
func (j *CustomProfitLossJob) DecodeRow(dec *json.Decoder) error {
	var r CustomProfitLossRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.rows = append(j.rows, r)
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *CustomProfitLossJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.file)
}

// Disposition returns "inline" or "attachment".
func (j *CustomProfitLossJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// pivot follows the old controller: one row per group with a value per month.
// Summary sums AVG_BEFORE over every month row and divides by the month count later; detail keeps the first one.
func (j *CustomProfitLossJob) pivot() []*cpRow {
	idx := map[string]*cpRow{}
	var out []*cpRow
	for _, r := range j.rows {
		key := r.Header1 + "|" + r.Header2 + "|" + r.Header3
		if j.detail {
			key += "|" + r.NmAcc
		}
		g := idx[key]
		if g == nil {
			g = &cpRow{
				h1: strings.TrimSpace(r.Header1), h2: strings.TrimSpace(r.Header2), h3: strings.TrimSpace(r.Header3),
				ordering: cpOrder(r.Ordering), hOrder: cpOrder(r.HeaderOrder),
				target: r.ValueTarget.Decimal, months: map[int]decimal.Decimal{},
			}
			if j.detail {
				g.name = r.NmAcc
				g.avgBefore = r.AvgBefore.Decimal
			}
			idx[key] = g
			out = append(out, g)
		}
		if !j.detail {
			g.avgBefore = g.avgBefore.Add(r.AvgBefore.Decimal)
		}
		y, _ := cpAtoi(r.Year)
		m, _ := cpAtoi(r.Month)
		g.months[y*100+m] = r.Balance.Decimal
		g.total = g.total.Add(r.Balance.Decimal)
	}
	return out
}

// cpOrder parses a sort key; the service sends numbers as strings. Empty or non-numeric means no key.
func cpOrder(s model.FlexString) *decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(string(s)))
	if err != nil {
		return nil
	}
	return &d
}

// cpLess orders nil last. Summary sorts by header_order then ordering; detail the other way round.
func cpLess(a, b *decimal.Decimal) (less, decided bool) {
	switch {
	case a == nil && b == nil:
		return false, false
	case a == nil:
		return false, true
	case b == nil:
		return true, true
	case a.Equal(*b):
		return false, false
	}
	return a.LessThan(*b), true
}

func (j *CustomProfitLossJob) ordered() []*cpRow {
	rows := j.pivot()
	sort.SliceStable(rows, func(x, y int) bool {
		a, b := rows[x], rows[y]
		first, second := [2]*decimal.Decimal{a.hOrder, b.hOrder}, [2]*decimal.Decimal{a.ordering, b.ordering}
		if j.detail {
			first, second = second, first
		}
		if l, ok := cpLess(first[0], first[1]); ok {
			return l
		}
		l, _ := cpLess(second[0], second[1])
		return l
	})
	return rows
}

// cpAmt formats like the blade's formatter(): negative amounts in brackets, negative percentages with a minus sign.
func cpAmt(d decimal.Decimal) string {
	if d.IsNegative() {
		return "(" + pdfkit.FormatDecimal(d.Neg()) + ")"
	}
	return pdfkit.FormatDecimal(d)
}

func cpPct(d decimal.Decimal) string { return pdfkit.FormatDecimal(d) + "%" }

// cpDiv is the blade's safeDivide(): zero when the denominator is zero.
func cpDiv(num, den decimal.Decimal) decimal.Decimal {
	if den.IsZero() {
		return decimal.Zero
	}
	return num.Div(den)
}

func cpDiv100(num, den decimal.Decimal) decimal.Decimal {
	return cpDiv(num, den).Mul(decimal.NewFromInt(100))
}

// build is a port of profitandlossCustomRange-{summary,detail}.blade.php and its controller prelude.
// It is a state machine over the sorted rows and keeps the old behaviour on purpose: headers are detected by
// adjacent rows (not regrouped), and some margins use the same odd formulas as the blade.
func (j *CustomProfitLossJob) build() []cpLine {
	list := j.ordered()
	if len(list) == 0 {
		return nil
	}
	n := len(j.keys)
	zero := decimal.Zero
	totalMonth := decimal.NewFromInt(int64(n))

	totalPenjualan := make([]decimal.Decimal, n)
	var totalPenjualanAvg, subtotalPenjualan, totalValueBudget decimal.Decimal
	for _, r := range list {
		if r.h1 != "PENJUALAN" {
			continue
		}
		totalPenjualanAvg = totalPenjualanAvg.Add(r.avgBefore)
		for i, k := range j.keys {
			totalPenjualan[i] = totalPenjualan[i].Add(r.months[k])
		}
		subtotalPenjualan = subtotalPenjualan.Add(r.total)
		totalValueBudget = totalValueBudget.Add(r.target)
	}
	if totalPenjualanAvg.IsZero() {
		totalPenjualanAvg = decimal.NewFromInt(1)
	}

	totalHeader1 := make([]decimal.Decimal, n)
	totalHeader2 := make([]decimal.Decimal, n)
	totalHeader3 := make([]decimal.Decimal, n)
	totalPerMonth := make([]decimal.Decimal, n)

	var avgH1, avgH2, avgH3, penH1, penH2, penH3, budH1, budH2, budH3 decimal.Decimal
	var totalAvgBefore, totalPenjualanMonth decimal.Decimal
	var lastH1, lastH2, lastH3 string

	// total builds a header-total line from per-month sums, resetting nothing itself.
	total := func(kind apKind, level int, label string, avg decimal.Decimal, months []decimal.Decimal, pen, bud, penyerapan, mPenyerapan decimal.Decimal) cpLine {
		c := []string{cpAmt(cpDiv(avg, totalMonth)), cpPct(cpDiv100(avg, totalPenjualanAvg))}
		for i := range months {
			p := zero
			if !months[i].IsZero() {
				p = cpDiv100(months[i], totalPenjualan[i])
			}
			c = append(c, cpAmt(months[i]), cpPct(p))
		}
		c = append(c,
			cpAmt(pen), cpPct(cpDiv100(pen, subtotalPenjualan)),
			cpAmt(bud), cpPct(cpDiv100(bud, totalValueBudget)),
			cpAmt(penyerapan), cpPct(mPenyerapan),
		)
		return cpLine{kind: kind, level: level, label: label, cells: c}
	}
	snapshot := func(a []decimal.Decimal) []decimal.Decimal { return append([]decimal.Decimal(nil), a...) }

	var lines []cpLine
	for idx, r := range list {
		var next *cpRow
		if idx+1 < len(list) {
			next = list[idx+1]
		}
		last := next == nil

		if lastH1 == "" || lastH1 != r.h1 {
			lines = append(lines, cpLine{kind: apHeader, level: 1, label: r.h1})
		}
		if lastH2 == "" || lastH2 != r.h2 {
			lines = append(lines, cpLine{kind: apHeader, level: 2, label: r.h2})
		}

		if j.detail {
			if lastH3 != r.h3 {
				lines = append(lines, cpLine{kind: apHeader, level: 3, label: r.h3})
			}
			c := []string{cpAmt(cpDiv(r.avgBefore, totalMonth)), cpPct(cpDiv100(r.avgBefore, totalPenjualanAvg))}
			for i, k := range j.keys {
				v := r.months[k]
				totalHeader3[i] = totalHeader3[i].Add(v)
				p := zero
				if !totalPenjualan[i].IsZero() {
					p = v.Div(totalPenjualan[i]).Mul(decimal.NewFromInt(100))
				}
				c = append(c, cpAmt(v), cpPct(p))
			}
			// The blade divides the account total, not the penyerapan, by the budget for the last margin.
			c = append(c,
				cpAmt(r.total), cpPct(cpDiv100(r.total, subtotalPenjualan)),
				cpAmt(r.target), cpPct(cpDiv100(r.target, totalValueBudget)),
				cpAmt(r.total.Sub(r.target)), cpPct(cpDiv100(r.total, totalValueBudget)),
			)
			lines = append(lines, cpLine{kind: apDetail, label: r.name, cells: c})
			avgH3 = avgH3.Add(r.avgBefore)
			penH3 = penH3.Add(r.total)
			budH3 = budH3.Add(r.target)

			if last || r.h3 != next.h3 {
				m := snapshot(totalHeader3)
				lines = append(lines, total(apSubtotal, 3, "TOTAL "+r.h3, avgH3, m, penH3, budH3,
					penH3.Sub(avgH3), cpDiv100(budH3, totalValueBudget)))
				for i := range totalHeader3 {
					totalHeader2[i] = totalHeader2[i].Add(totalHeader3[i])
					totalHeader3[i] = zero
				}
				avgH2, avgH3 = avgH2.Add(avgH3), zero
				penH2, penH3 = penH2.Add(penH3), zero
				budH2, budH3 = budH2.Add(budH3), zero
			}
		} else if lastH3 != r.h3 {
			c := []string{cpAmt(cpDiv(r.avgBefore, totalMonth)), cpPct(cpDiv100(r.avgBefore, totalPenjualanAvg))}
			var pen decimal.Decimal
			for i, k := range j.keys {
				v := r.months[k]
				totalHeader2[i] = totalHeader2[i].Add(v)
				pen = pen.Add(v)
				p := zero
				if !totalPenjualan[i].IsZero() {
					p = v.Div(totalPenjualan[i]).Mul(decimal.NewFromInt(100))
				}
				c = append(c, cpAmt(v), cpPct(p))
			}
			c = append(c,
				cpAmt(pen), cpPct(cpDiv100(pen, subtotalPenjualan)),
				cpAmt(r.target), cpPct(cpDiv100(r.target, totalValueBudget)),
				cpAmt(r.total.Sub(r.target)), cpPct(cpDiv100(r.total.Sub(r.target), totalValueBudget)),
			)
			lines = append(lines, cpLine{kind: apDetail, label: r.h3, cells: c})
			avgH2 = avgH2.Add(r.avgBefore)
			penH2 = penH2.Add(pen)
			budH2 = budH2.Add(r.target)
		}

		h2Total := last || r.h2 != next.h2
		if j.detail {
			h2Total = last || (r.h2 != next.h2 && r.h3 != next.h3)
		}
		if h2Total {
			m := snapshot(totalHeader2)
			lines = append(lines, total(apSubtotal, 2, "TOTAL "+r.h2, avgH2, m, penH2, budH2,
				penH2.Sub(avgH2), cpDiv100(budH2, totalValueBudget)))
			for i := range totalHeader2 {
				totalHeader1[i] = totalHeader1[i].Add(totalHeader2[i])
				totalHeader2[i] = zero
			}
			avgH1, avgH2 = avgH1.Add(avgH2), zero
			penH1, penH2 = penH1.Add(penH2), zero
			budH1, budH2 = budH1.Add(budH2), zero
		}

		h1Total := last || (r.h1 != next.h1 && r.h2 != next.h2)
		if j.detail {
			h1Total = last || (r.h1 != next.h1 && r.h2 != next.h2 && r.h3 != next.h3)
		}
		if h1Total {
			m := snapshot(totalHeader1)
			lines = append(lines, total(apSubtotal, 1, "TOTAL "+r.h1, avgH1, m, penH1, budH1,
				penH1.Sub(avgH1), cpDiv100(budH1, totalValueBudget)))
			for i := range totalHeader1 {
				totalPerMonth[i] = totalPerMonth[i].Add(totalHeader1[i])
				totalHeader1[i] = zero
			}
			totalAvgBefore = totalAvgBefore.Add(avgH1)
			avgH1 = zero
			totalPenjualanMonth = totalPenjualanMonth.Add(penH1)
			penH1 = zero
			budH1 = zero
		}
		lastH1, lastH2, lastH3 = r.h1, r.h2, r.h3
	}

	// LABA RUGI PER BULAN. The three last margins divide by the last month's sales, like the blade; two of them
	// index a scalar there, so they always print 0.
	lastSales := totalPenjualan[n-1]
	c := []string{cpAmt(cpDiv(totalAvgBefore, totalMonth)), cpPct(cpDiv100(totalAvgBefore, totalPenjualanAvg))}
	var profit decimal.Decimal
	for i := range totalPerMonth {
		profit = profit.Add(totalPerMonth[i])
		c = append(c, cpAmt(totalPerMonth[i]), cpPct(cpDiv100(totalPerMonth[i], totalPenjualan[i])))
	}
	diff := totalPenjualanMonth.Sub(totalValueBudget)
	pen := zero
	if !lastSales.IsZero() {
		pen = diff.Div(lastSales).Mul(decimal.NewFromInt(100))
	}
	c = append(c,
		cpAmt(totalPenjualanMonth), cpPct(zero),
		cpAmt(totalValueBudget), cpPct(zero),
		cpAmt(diff), cpAmt(pen)+"%",
	)
	return append(lines,
		cpLine{kind: apGrandMonthly, label: "LABA RUGI PER BULAN", cells: c},
		cpLine{kind: apGrandYear, label: j.rangeLabel(), cells: []string{cpAmt(profit)}},
	)
}

func (j *CustomProfitLossJob) rangeLabel() string {
	name := func(m model.FlexString) string {
		n, _ := cpAtoi(m)
		return time.Month(n).String()
	}
	return fmt.Sprintf("LR From %s %s / %s %s Total : ", name(j.meta.StartMonth), j.meta.StartYear, name(j.meta.EndMonth), j.meta.EndYear)
}

// RenderTo draws the report and writes the PDF.
func (j *CustomProfitLossJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", apFontPt+5)
	j.pdf.CellFormat(0, 8, "Laba Rugi Custom", "", 1, "L", false, 0, "")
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

func (j *CustomProfitLossJob) headLabels() []string {
	out := []string{"AVERAGE TAHUN SEBELUMNYA", "MARGIN AVERAGE SEBELUMNYA"}
	for _, m := range j.labels {
		out = append(out, m, "MARGIN "+m+" %")
	}
	return append(out,
		"PENCAPAIAN", "MARGIN PENCAPAIAN",
		"BUDGET", "MARGIN BUDGET AVERAGE",
		"PENYERAPAN", "MARGIN PENYERAPAN",
	)
}

// colWidth alternates amount and margin columns after the label.
func (j *CustomProfitLossJob) colWidth(i int) float64 {
	if i%2 == 0 {
		return j.amtW
	}
	return j.pctW
}

func (j *CustomProfitLossJob) bodyW() float64 {
	var w float64
	for i := range j.headLabels() {
		w += j.colWidth(i)
	}
	return w
}

func (j *CustomProfitLossJob) wrap(text string, w float64) []string {
	return pdfkit.SplitWrapped(j.pdf, j.tr, j.font.UTF8FontPath != "", text, w-2)
}

func (j *CustomProfitLossJob) drawHead() {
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
		wrapped[i] = j.wrap(l, widths[i])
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

// fitCell prints a number that cannot wrap, shrinking the font until it fits.
func (j *CustomProfitLossJob) fitCell(w, h float64, s, style string) {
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

func (j *CustomProfitLossJob) drawLine(l cpLine) {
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
			indent = apIndent3
		}
	case l.kind == apGrandMonthly:
		j.pdf.SetFillColor(224, 224, 224)
	case l.kind == apGrandYear:
		filled = false
		style = "B"
	default:
		filled = j.detail
		j.pdf.SetFillColor(224, 224, 224)
		indent = apIndent3
		if j.detail {
			indent = apIndent4
		}
	}
	j.filledNow = filled
	j.pdf.SetFont(j.font.Family, style, apFontPt)

	labelW := j.labelW
	if l.kind == apHeader {
		labelW += j.bodyW()
	}
	if l.kind == apGrandYear {
		labelW = j.labelW + j.colWidth(0) + j.colWidth(1)
		indent = 0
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
	mode := "D"
	if filled {
		mode = "DF"
	}
	if l.kind == apGrandYear {
		// Plain right-aligned caption, no box, like the blade.
		j.pdf.SetXY(x, y)
		j.pdf.CellFormat(labelW, h, l.label, "", 0, "R", false, 0, "")
		j.pdf.CellFormat(j.amtW, h, l.cells[0], "1", 1, "R", false, 0, "")
		return
	}
	j.pdf.Rect(x, y, labelW, h, mode)
	for k, s := range lines {
		j.pdf.SetXY(x+indent, y+float64(k)*apLineH)
		j.pdf.CellFormat(labelW-indent, apLineH, s, "", 0, "L", false, 0, "")
	}
	if l.kind == apHeader {
		j.pdf.SetXY(x, y+h)
		return
	}

	j.pdf.SetXY(x+labelW, y)
	for i, s := range l.cells {
		j.fitCell(j.colWidth(i), h, s, style)
	}
	j.pdf.SetXY(x, y+h)
	if l.kind == apGrandMonthly {
		j.pdf.Ln(2 * apLineH)
	}
}
