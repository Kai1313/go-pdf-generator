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
	balMargin  = 10.0
	balSpacerH = 1.6
	// Old blades use zoom 75%: 18px and 36px paddings become these mm indents.
	balIndentSub = 3.6
	balIndentAcc = 7.1
	// Share of a column used by the label; the amount gets the rest.
	balLabelFrac = 0.66
)

type balKind int

const (
	// Balance summary and detail (vertical): AKTIVA | PASIVA built from header2 -> header3 -> accounts groups.
	balSummaryTree balKind = iota
	balDetailTree
	// Detail (balance and initial balance, horizontal): old row-by-row state machine, two columns.
	balLegacyDetail
	balInitSummaryV
	balInitSummaryH
	balInitDetailV
)

type balSpec struct {
	kind        balKind
	title       [2]string // [default, trijaya]
	file        string
	company     bool
	periodLabel string
	periodPt    float64
}

// BalanceMeta carries the period and the labels the old blades print.
type BalanceMeta struct {
	model.ReportMeta
	Month   model.FlexString `json:"month"`
	Year    model.FlexString `json:"year"`
	Trijaya model.FlexString `json:"trijaya"`
	Company struct {
		Name string `json:"company_name"`
	} `json:"company"`
}

// BalanceRow is one stored-procedure row. Debet and Credit match "Debet"/"Credit" case-insensitively.
type BalanceRow struct {
	Header1      string            `json:"header1"`
	Header2      string            `json:"header2"`
	Header3      string            `json:"header3"`
	NmAcc        string            `json:"nm_acc"`
	Debet        model.FlexDecimal `json:"debet"`
	Credit       model.FlexDecimal `json:"credit"`
	InitialValue model.FlexDecimal `json:"initialValue"`
}

type balRow struct {
	h1, h2, h3, name string
	v                decimal.Decimal
}

type balLine struct {
	label, amt string
	style      string
	indent     float64
	center     bool
	fill       bool
	blank      bool
	h          float64
	// plainAmt keeps the amount regular while the label is styled (subtotal rows).
	plainAmt bool
}

type balCol []balLine

func (c *balCol) centered(label string) {
	*c = append(*c, balLine{label: label, style: "B", center: true})
}

func (c *balCol) head(label, style string, indent float64) {
	*c = append(*c, balLine{label: label, style: style, indent: indent})
}

func (c *balCol) item(label, amt string, indent float64) {
	*c = append(*c, balLine{label: label, amt: amt, indent: indent})
}

func (c *balCol) total(label, amt string, fill bool) {
	*c = append(*c, balLine{label: label, amt: amt, style: "B", fill: fill})
}

func (c *balCol) subtotal(label, amt string) {
	*c = append(*c, balLine{label: label, amt: amt, style: "IU", indent: balIndentSub, plainAmt: true})
}

func (c *balCol) blank(h float64) {
	*c = append(*c, balLine{blank: true, h: h})
}

// balSides is the built report. Single-column kinds only use left.
type balSides struct {
	left, right balCol
	two         bool
	// Boxes under the columns.
	lname, ltot, rname, rtot string
}

// BalanceReportJob buffers rows; every kind walks them once in RenderTo.
type BalanceReportJob struct {
	pdf  *fpdf.Fpdf
	font pdfkit.FontConfig
	tr   func(string) string
	meta BalanceMeta
	spec balSpec
	tabW float64
	rows []balRow
	// Sizes follow the old blades, see newBalanceJob.
	fontPt, lineH float64
}

func newBalanceJob(font pdfkit.FontConfig, spec balSpec) *BalanceReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	j := &BalanceReportJob{font: font, spec: spec, fontPt: 6.3, lineH: 3.4}
	switch spec.kind {
	case balDetailTree:
		j.fontPt, j.lineH = 5.4, 3.0
	case balInitSummaryV, balInitDetailV:
		j.fontPt, j.lineH = 8.4, 4.0
	}
	return j
}

func balSummarySpec(file string, periodPt float64) balSpec {
	return balSpec{kind: balSummaryTree, title: [2]string{"Balance Summary", "Neraca"}, file: file, periodLabel: "Period : ", periodPt: periodPt}
}

// NewBalanceSummaryVerticalJob creates the Balance Summary job for format_neraca = vertical.
func NewBalanceSummaryVerticalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSummarySpec("balance-summary.pdf", 7.8))
}

// NewBalanceSummaryHorizontalJob creates the Balance Summary job for the horizontal blade, which only differs in the period font.
func NewBalanceSummaryHorizontalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSummarySpec("balance-summary.pdf", 9.6))
}

// NewBalanceDetailVerticalJob creates the Balance Detail job for format_neraca = vertical.
func NewBalanceDetailVerticalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balDetailTree, title: [2]string{"Balance Detail", "Neraca Detail"}, file: "balance-detail.pdf", periodLabel: "Period : ", periodPt: 9.6})
}

// NewBalanceDetailHorizontalJob creates the Balance Detail job for the horizontal layout.
func NewBalanceDetailHorizontalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balLegacyDetail, title: [2]string{"Balance Detail", "Neraca Detail"}, file: "balance-detail.pdf", company: true, periodLabel: "Periode ", periodPt: 8.4})
}

// NewInitialBalanceSummaryVerticalJob creates the Initial Balance Summary job for the vertical layout.
func NewInitialBalanceSummaryVerticalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balInitSummaryV, title: [2]string{"Initial Balance Summary", "Neraca Awal"}, file: "initial-balance-summary.pdf", periodLabel: "Period : ", periodPt: 8.4})
}

// NewInitialBalanceSummaryHorizontalJob creates the Initial Balance Summary job for the horizontal layout.
func NewInitialBalanceSummaryHorizontalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balInitSummaryH, title: [2]string{"Initial Balance Summary", "Neraca Awal"}, file: "initial-balance-summary.pdf", company: true, periodLabel: "Periode ", periodPt: 8.4})
}

// NewInitialBalanceDetailVerticalJob creates the Initial Balance Detail job for the vertical layout.
func NewInitialBalanceDetailVerticalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balInitDetailV, title: [2]string{"Initial Balance Detail", "Neraca Awal Detail"}, file: "initial-balance-detail.pdf", periodLabel: "Period : ", periodPt: 8.4})
}

// NewInitialBalanceDetailHorizontalJob creates the Initial Balance Detail job for the horizontal layout; its blade equals the balance one apart from the title.
func NewInitialBalanceDetailHorizontalJob(font pdfkit.FontConfig) *BalanceReportJob {
	return newBalanceJob(font, balSpec{kind: balLegacyDetail, title: [2]string{"Initial Balance Detail", "Neraca Awal Detail"}, file: "initial-balance-detail.pdf", company: true, periodLabel: "Periode ", periodPt: 8.4})
}

// InitMeta decodes meta and prepares the PDF.
func (j *BalanceReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, balMargin, balMargin, balMargin, balMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr
	pageW, _ := pdf.GetPageSize()
	j.tabW = pageW - 2*balMargin
	return pdf.Error()
}

// DecodeRow decodes one row and buffers it.
func (j *BalanceReportJob) DecodeRow(dec *json.Decoder) error {
	var r BalanceRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	v := r.Debet.Add(r.InitialValue.Decimal).Sub(r.Credit.Decimal)
	j.rows = append(j.rows, balRow{h1: r.Header1, h2: r.Header2, h3: r.Header3, name: r.NmAcc, v: v})
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *BalanceReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.spec.file)
}

// Disposition returns "inline" or "attachment".
func (j *BalanceReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// Number formats. The blades disagree on whether zero is shown in parentheses, so each rule is kept.
func balGE0(v decimal.Decimal) string {
	if v.IsNegative() {
		return "(" + pdfkit.FormatDecimal(v.Abs()) + ")"
	}
	return pdfkit.FormatDecimal(v)
}

func balGT0(v decimal.Decimal) string {
	if v.IsPositive() {
		return pdfkit.FormatDecimal(v)
	}
	return "(" + pdfkit.FormatDecimal(v.Abs()) + ")"
}

// balNegGT0 is the PASIVA display: positive debit-side values are shown in parentheses.
func balNegGT0(v decimal.Decimal) string {
	if v.IsPositive() {
		return "(" + pdfkit.FormatDecimal(v) + ")"
	}
	return pdfkit.FormatDecimal(v.Neg())
}

func balSideFmt(h1 string, v decimal.Decimal) string {
	if h1 == "AKTIVA" {
		return balGE0(v)
	}
	return balNegGT0(v)
}

func isAktiva(h string) bool { return strings.ToUpper(strings.TrimSpace(h)) == "AKTIVA" }

func isPasiva(h string) bool {
	u := strings.ToUpper(strings.TrimSpace(h))
	return u == "PASIVA" || u == "PASSIVA"
}

type balSub struct {
	name  string
	accts []balRow
	total decimal.Decimal
}

type balGroup struct {
	name  string
	subs  []*balSub
	idx   map[string]*balSub
	total decimal.Decimal
}

// tree groups matching rows by trimmed header2 then header3, in first-seen order, like the PHP arrays.
func (j *BalanceReportJob) tree(match func(string) bool) ([]*balGroup, decimal.Decimal) {
	var groups []*balGroup
	gidx := map[string]*balGroup{}
	var total decimal.Decimal
	for _, r := range j.rows {
		if !match(r.h1) {
			continue
		}
		h2, h3 := strings.TrimSpace(r.h2), strings.TrimSpace(r.h3)
		g, ok := gidx[h2]
		if !ok {
			g = &balGroup{name: h2, idx: map[string]*balSub{}}
			gidx[h2] = g
			groups = append(groups, g)
		}
		s, ok := g.idx[h3]
		if !ok {
			s = &balSub{name: h3}
			g.idx[h3] = s
			g.subs = append(g.subs, s)
		}
		s.accts = append(s.accts, balRow{name: strings.TrimSpace(r.name), v: r.v})
		s.total = s.total.Add(r.v)
		g.total = g.total.Add(r.v)
		total = total.Add(r.v)
	}
	return groups, total
}

func (j *BalanceReportJob) buildTree(detail bool) balSides {
	side := func(title string, match func(string) bool, f func(decimal.Decimal) string) (balCol, string) {
		var c balCol
		groups, total := j.tree(match)
		c.centered(title)
		for _, g := range groups {
			c.head(g.name, "B", 0)
			for _, s := range g.subs {
				if detail {
					c.head(s.name, "IU", balIndentSub)
					for _, a := range s.accts {
						c.item(a.name, f(a.v), balIndentAcc)
					}
					c.subtotal("Total "+s.name, f(s.total))
					c.blank(balSpacerH)
				} else {
					c.item(s.name, f(s.total), 0)
				}
			}
			c.total("Total "+g.name, f(g.total), false)
			c.blank(balSpacerH)
		}
		return c, f(total)
	}

	aktivaFmt := balGE0
	pasivaFmt := balNegGT0
	if !detail {
		// The summary blade shows PASIVA as -value, with parentheses only when that is negative.
		pasivaFmt = func(v decimal.Decimal) string { return balGE0(v.Neg()) }
	}
	var s balSides
	s.two = true
	s.left, s.ltot = side("AKTIVA", isAktiva, aktivaFmt)
	s.right, s.rtot = side("PASIVA", isPasiva, pasivaFmt)
	s.lname, s.rname = "AKTIVA", "PASIVA"
	return s
}

// buildLegacyDetail follows balance-detail-horizontal.blade.php, including how it splits AKTIVA and PASIVA columns.
func (j *BalanceReportJob) buildLegacyDetail() balSides {
	var s balSides
	s.two = true
	cur := &s.left
	var last, typ, head3 string
	var totHead3, totGrand, ttotal decimal.Decimal
	totalFmt := func(h1 string, v decimal.Decimal) string {
		if h1 == "AKTIVA" {
			return balGT0(v)
		}
		return balNegGT0(v)
	}

	for _, d := range j.rows {
		if last == "" {
			cur.centered(d.h1)
			if typ == "" {
				cur.head(d.h2, "B", 0)
				if head3 == "" {
					cur.head(d.h3, "IU", 0)
				}
			}
		}
		if head3 != d.h3 && head3 != "" {
			cur.total("Total "+head3, totalFmt(last, totHead3), false)
			totHead3 = decimal.Zero
			cur.blank(j.lineH)
			if typ != d.h2 && typ != "" {
				ttotal = ttotal.Add(totGrand)
				cur.total("TOTAL "+typ, totalFmt(last, totGrand), false)
				totGrand = decimal.Zero
				cur.blank(j.lineH)
				cur.blank(j.lineH)
				if last != d.h1 && last != "" {
					s.lname, s.ltot = last, balGT0(ttotal)
					ttotal = decimal.Zero
					cur = &s.right
					cur.centered(d.h1)
				}
				cur.head(d.h2, "B", 0)
			}
			cur.head(d.h3, "IU", 0)
		}
		cur.item(d.name, balSideFmt(d.h1, d.v), 0)
		totGrand = totGrand.Add(d.v)
		totHead3 = totHead3.Add(d.v)
		head3, last, typ = d.h3, d.h1, d.h2
	}
	ttotal = ttotal.Add(totGrand)
	cur.total("Total "+head3, totalFmt(last, totHead3), false)
	cur.blank(j.lineH)
	cur.total("Total "+typ, totalFmt(last, totGrand), false)
	cur.blank(j.lineH)
	cur.blank(j.lineH)
	s.rname, s.rtot = last, balNegGT0(ttotal)
	return s
}

// buildInitSummaryH follows initialbalance-horizontal.blade.php.
func (j *BalanceReportJob) buildInitSummaryH() balSides {
	var s balSides
	s.two = true
	cur := &s.left
	var last, typ, head3 string
	var totGrand, ttotal decimal.Decimal

	for _, d := range j.rows {
		if last == "" {
			cur.centered(d.h1)
			if typ == "" {
				cur.head(d.h2, "B", 0)
			}
		}
		if head3 != d.h3 && head3 != "" && typ != d.h2 && typ != "" {
			ttotal = ttotal.Add(totGrand)
			cur.total("Total "+typ, balSideFmt(last, totGrand), false)
			totGrand = decimal.Zero
			cur.blank(j.lineH)
			if last != d.h1 && last != "" {
				s.lname, s.ltot = last, balGT0(ttotal)
				ttotal = decimal.Zero
				cur.blank(j.lineH)
				cur = &s.right
				cur.centered(d.h1)
			}
			cur.head(d.h2, "B", 0)
		}
		cur.item(d.h3, balSideFmt(d.h1, d.v), 0)
		totGrand = totGrand.Add(d.v)
		head3, last, typ = d.h3, d.h1, d.h2
	}
	ttotal = ttotal.Add(totGrand)
	cur.total("Total "+typ, balSideFmt(last, totGrand), false)
	cur.blank(j.lineH)
	s.rname, s.rtot = last, balNegGT0(ttotal)
	return s
}

// buildSingleColumn follows initialbalance.blade.php (detail=false) and initialbalance-detail.blade.php (detail=true).
func (j *BalanceReportJob) buildSingleColumn(detail bool) balSides {
	var s balSides
	c := &s.left
	var last, typ, head3 string
	var totHead3, totGrand, ttotal decimal.Decimal

	for _, d := range j.rows {
		if last == "" {
			c.centered(d.h1)
			if typ == "" {
				c.head(d.h2, "B", 0)
				if detail && head3 == "" {
					c.head(d.h3, "IU", 0)
				}
			}
		}
		if head3 != d.h3 && head3 != "" {
			if detail {
				c.total("Total "+head3, balGT0(totHead3), false)
				c.blank(j.lineH)
			}
			if typ != d.h2 && typ != "" {
				ttotal = ttotal.Add(totGrand)
				c.total("Total "+typ, balGT0(totGrand), false)
				totGrand = decimal.Zero
				if last != d.h1 && last != "" {
					c.total("Total "+last, balGT0(ttotal), true)
					ttotal = decimal.Zero
					c.centered(d.h1)
				}
				c.head(d.h2, "B", 0)
			}
			if detail {
				c.head(d.h3, "IU", 0)
			}
			totHead3 = decimal.Zero
		}
		label := d.h3
		if detail {
			label = d.name
		}
		c.item(label, balGT0(d.v), 0)
		totGrand = totGrand.Add(d.v)
		totHead3 = totHead3.Add(d.v)
		head3, last, typ = d.h3, d.h1, d.h2
	}
	ttotal = ttotal.Add(totGrand)
	if detail {
		c.total("Total "+head3, balGT0(totHead3), false)
	}
	c.total("Total "+typ, balGT0(totGrand), false)
	c.total("Total "+last, balGT0(ttotal), true)
	return s
}

func (j *BalanceReportJob) build() balSides {
	switch j.spec.kind {
	case balSummaryTree:
		return j.buildTree(false)
	case balDetailTree:
		return j.buildTree(true)
	case balLegacyDetail:
		return j.buildLegacyDetail()
	case balInitSummaryH:
		return j.buildInitSummaryH()
	case balInitDetailV:
		return j.buildSingleColumn(true)
	default:
		return j.buildSingleColumn(false)
	}
}

// RenderTo draws the report and writes the PDF.
func (j *BalanceReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	j.drawTitle()

	if len(j.rows) == 0 {
		j.pdf.Ln(2)
		j.pdf.SetFont(j.font.Family, "B", j.fontPt)
		j.pdf.CellFormat(0, j.lineH, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}

	s := j.build()
	if s.two {
		colW := j.tabW / 2 * 0.95
		gap := (j.tabW/2 - colW) / 2
		j.drawColumns(s.left, s.right, balMargin+gap, balMargin+j.tabW/2+gap, colW)
		j.drawBoxes(s, balMargin+gap, balMargin+j.tabW/2+gap, colW)
	} else {
		colW := j.tabW * 0.8
		j.drawColumns(s.left, nil, balMargin+(j.tabW-colW)/2, 0, colW)
	}
	return j.pdf.Output(w)
}

func (j *BalanceReportJob) drawTitle() {
	t := j.spec.title[0]
	if string(j.meta.Trijaya) == "true" {
		t = j.spec.title[1]
	}
	if j.spec.company {
		j.pdf.SetFont(j.font.Family, "B", 9.6)
		j.pdf.CellFormat(0, 5, j.tr(j.meta.Company.Name), "", 1, "C", false, 0, "")
	}
	j.pdf.SetFont(j.font.Family, "B", 9.6)
	j.pdf.CellFormat(0, 6, j.tr(t), "", 1, "C", false, 0, "")
	j.pdf.SetFont(j.font.Family, "B", j.spec.periodPt)
	j.pdf.CellFormat(0, 6, j.tr(j.spec.periodLabel+monthLabel(j.meta.Month, j.meta.Year)), "", 1, "C", false, 0, "")
	j.pdf.Ln(3)
}

func (j *BalanceReportJob) lineSize(l balLine, w float64) (float64, [][]byte) {
	if l.blank {
		return l.h, nil
	}
	j.pdf.SetFont(j.font.Family, l.style, j.fontPt)
	lw := w - l.indent
	if l.amt != "" {
		lw = w*balLabelFrac - l.indent
	}
	lines := j.pdf.SplitLines([]byte(j.tr(l.label)), lw)
	if len(lines) == 0 {
		lines = [][]byte{nil}
	}
	return float64(len(lines)) * j.lineH, lines
}

func (j *BalanceReportJob) drawLine(x, y, w, h float64, l balLine, lines [][]byte) {
	if l.blank {
		return
	}
	j.pdf.SetFont(j.font.Family, l.style, j.fontPt)
	if l.fill {
		j.pdf.SetFillColor(0, 205, 205)
	}
	j.pdf.SetXY(x, y)
	j.pdf.CellFormat(w, h, "", "1", 0, "", l.fill, 0, "")
	if l.fill {
		j.pdf.SetFillColor(255, 255, 255)
	}

	align, lx, lw := "L", x+l.indent, w-l.indent
	if l.center {
		align, lx = "C", x
	}
	if l.amt != "" {
		lw = w*balLabelFrac - l.indent
	}
	for i, ln := range lines {
		j.pdf.SetXY(lx, y+float64(i)*j.lineH)
		j.pdf.CellFormat(lw, j.lineH, string(ln), "", 0, align, false, 0, "")
	}
	if l.amt != "" {
		if l.plainAmt {
			j.pdf.SetFont(j.font.Family, "", j.fontPt)
		}
		aw := w * (1 - balLabelFrac)
		j.pdf.SetXY(x+w-aw, y)
		j.pdf.CellFormat(aw, j.lineH, l.amt, "", 0, "R", false, 0, "")
	}
}

type balCell struct {
	l     balLine
	h     float64
	lines [][]byte
}

// paginate splits one column into per-page chunks. Each column flows on its own, like the old table cells, so a short spacer on one side does not stretch to the row height on the other.
func (j *BalanceReportJob) paginate(col balCol, w, startY float64) [][]balCell {
	_, pageH := j.pdf.GetPageSize()
	bottom := pageH - balMargin
	var pages [][]balCell
	var cur []balCell
	y := startY
	for _, l := range col {
		h, lines := j.lineSize(l, w)
		if y+h > bottom && len(cur) > 0 {
			pages = append(pages, cur)
			cur, y = nil, balMargin
		}
		cur = append(cur, balCell{l, h, lines})
		y += h
	}
	return append(pages, cur)
}

// drawColumns draws the two columns side by side, page by page.
func (j *BalanceReportJob) drawColumns(left, right balCol, xl, xr, w float64) {
	y0 := j.pdf.GetY()
	lp := j.paginate(left, w, y0)
	rp := j.paginate(right, w, y0)
	n := len(lp)
	if len(rp) > n {
		n = len(rp)
	}
	var endY float64
	for p := 0; p < n; p++ {
		y := y0
		if p > 0 {
			j.pdf.AddPage()
			y = balMargin
		}
		endY = y
		for _, side := range []struct {
			pages [][]balCell
			x     float64
		}{{lp, xl}, {rp, xr}} {
			if p >= len(side.pages) {
				continue
			}
			cy := y
			for _, c := range side.pages[p] {
				j.drawLine(side.x, cy, w, c.h, c.l, c.lines)
				cy += c.h
			}
			if cy > endY {
				endY = cy
			}
		}
	}
	j.pdf.SetY(endY)
}

func (j *BalanceReportJob) drawBoxes(s balSides, xl, xr, w float64) {
	_, pageH := j.pdf.GetPageSize()
	j.pdf.Ln(2)
	if j.pdf.GetY()+j.lineH > pageH-balMargin {
		j.pdf.AddPage()
	}
	y := j.pdf.GetY()
	l := balLine{label: "Total " + s.lname, amt: s.ltot, style: "B", fill: true}
	r := balLine{label: "Total " + s.rname, amt: s.rtot, style: "B", fill: true}
	hl, ll := j.lineSize(l, w)
	hr, lr := j.lineSize(r, w)
	h := hl
	if hr > h {
		h = hr
	}
	j.drawLine(xl, y, w, h, l, ll)
	j.drawLine(xr, y, w, h, r, lr)
	j.pdf.SetY(y + h)
}
