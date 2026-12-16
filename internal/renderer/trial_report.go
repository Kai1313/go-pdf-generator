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
	trialMargin = 10.0
	trialFontPt = 9.0
	trialLineH  = 4.6
	trialNameW  = 0.43
)

type trialKind int

const (
	trialBalanceKind trialKind = iota
	trialProfitLossKind
)

// TrialMeta carries the three compared months. month2 is the oldest column.
type TrialMeta struct {
	model.ReportMeta
	Month   model.FlexString `json:"month"`
	Year    model.FlexString `json:"year"`
	Month1  model.FlexString `json:"month1"`
	Year1   model.FlexString `json:"year1"`
	Month2  model.FlexString `json:"month2"`
	Year2   model.FlexString `json:"year2"`
	Trijaya model.FlexString `json:"trijaya"`
}

// TrialRow is one stored-procedure row. urut 1 = selected month, 2 = month-1, 3 = month-2.
type TrialRow struct {
	Urut         model.FlexString  `json:"urut"`
	Header1      string            `json:"header1"`
	Header2      string            `json:"header2"`
	Header3      string            `json:"header3"`
	NmAcc        string            `json:"nm_acc"`
	Debet        model.FlexDecimal `json:"debet"`
	Credit       model.FlexDecimal `json:"credit"`
	InitialValue model.FlexDecimal `json:"initialValue"`
}

type trialLeaf struct {
	name string
	val  [3]decimal.Decimal
}

type trialGroup3 struct {
	name   string
	leaves []*trialLeaf
	index  map[string]*trialLeaf
}

type trialGroup2 struct {
	name string
	g3   []*trialGroup3
	idx  map[string]*trialGroup3
}

type trialGroup1 struct {
	name string
	g2   []*trialGroup2
	idx  map[string]*trialGroup2
}

// TrialReportJob buffers all rows (one per account and month, so small) and draws the tree at the end.
type TrialReportJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   TrialMeta
	kind   trialKind
	detail bool
	title  [2]string // [default, trijaya]
	file   string

	colW [4]float64

	g1    []*trialGroup1
	g1idx map[string]*trialGroup1
	// Total Profit ignores initial values, like the old blade.
	profit [3]decimal.Decimal
	rows   int
}

func newTrialJob(font pdfkit.FontConfig, kind trialKind, detail bool, title [2]string, file string) *TrialReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &TrialReportJob{font: font, kind: kind, detail: detail, title: title, file: file, g1idx: map[string]*trialGroup1{}}
}

// NewTrialBalanceSummaryJob creates the Trial Balance (summary) job.
func NewTrialBalanceSummaryJob(font pdfkit.FontConfig) *TrialReportJob {
	return newTrialJob(font, trialBalanceKind, false, [2]string{"Trial Balance Summary", "Perbandingan Neraca"}, "trial-balance.pdf")
}

// NewTrialBalanceDetailJob creates the Trial Balance (detail) job.
func NewTrialBalanceDetailJob(font pdfkit.FontConfig) *TrialReportJob {
	return newTrialJob(font, trialBalanceKind, true, [2]string{"Trial Balance Detail", "Neraca Perbandingan Detail"}, "trial-balance-detail.pdf")
}

// NewTrialProfitLossSummaryJob creates the Trial Profit and Loss (summary) job.
func NewTrialProfitLossSummaryJob(font pdfkit.FontConfig) *TrialReportJob {
	return newTrialJob(font, trialProfitLossKind, false, [2]string{"Trial Profit And Loss", "Laba Rugi Perbandingan"}, "trial-profit-loss.pdf")
}

// NewTrialProfitLossDetailJob creates the Trial Profit and Loss (detail) job.
func NewTrialProfitLossDetailJob(font pdfkit.FontConfig) *TrialReportJob {
	return newTrialJob(font, trialProfitLossKind, true, [2]string{"Trial Profit And Loss Detail", "Laba Rugi Perbandingan Detail"}, "trial-profit-loss-detail.pdf")
}

// InitMeta decodes meta and prepares the PDF.
func (j *TrialReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, trialMargin, trialMargin, trialMargin, trialMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr

	pageW, _ := pdf.GetPageSize()
	tableW := pageW - 2*trialMargin
	j.colW[0] = tableW * trialNameW
	for i := 1; i < 4; i++ {
		j.colW[i] = tableW * (1 - trialNameW) / 3
	}
	return pdf.Error()
}

// DecodeRow decodes one row and adds it to the tree.
func (j *TrialReportJob) DecodeRow(dec *json.Decoder) error {
	var row TrialRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.rows++

	// Oldest month is the left column.
	var col int
	switch string(row.Urut) {
	case "3":
		col = 0
	case "2":
		col = 1
	case "1":
		col = 2
	default:
		return nil
	}

	var v decimal.Decimal
	if j.kind == trialBalanceKind {
		v = row.Debet.Add(row.InitialValue.Decimal).Sub(row.Credit.Decimal)
	} else {
		v = row.Credit.Sub(row.Debet.Decimal).Add(row.InitialValue.Decimal)
		j.profit[col] = j.profit[col].Add(row.Credit.Sub(row.Debet.Decimal))
	}

	g1 := j.g1idx[row.Header1]
	if g1 == nil {
		g1 = &trialGroup1{name: row.Header1, idx: map[string]*trialGroup2{}}
		j.g1idx[row.Header1] = g1
		j.g1 = append(j.g1, g1)
	}
	g2 := g1.idx[row.Header2]
	if g2 == nil {
		g2 = &trialGroup2{name: row.Header2, idx: map[string]*trialGroup3{}}
		g1.idx[row.Header2] = g2
		g1.g2 = append(g1.g2, g2)
	}
	g3 := g2.idx[row.Header3]
	if g3 == nil {
		g3 = &trialGroup3{name: row.Header3, index: map[string]*trialLeaf{}}
		g2.idx[row.Header3] = g3
		g2.g3 = append(g2.g3, g3)
	}

	// Summary rows are named by header3; detail rows by account.
	name := row.Header3
	if j.detail {
		name = row.NmAcc
	}
	leaf := g3.index[name]
	if leaf == nil {
		leaf = &trialLeaf{name: name}
		g3.index[name] = leaf
		g3.leaves = append(g3.leaves, leaf)
	}
	leaf.val[col] = leaf.val[col].Add(v)
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *TrialReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.file)
}

// Disposition returns "inline" or "attachment".
func (j *TrialReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the buffered tree and writes the PDF.
func (j *TrialReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.AddPage()
	j.drawTitle()
	j.drawPeriod()

	if len(j.g1) == 0 {
		j.pdf.Ln(2)
		j.pdf.SetFont(j.font.Family, "B", trialFontPt)
		j.pdf.CellFormat(0, trialLineH, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}

	for _, g1 := range j.g1 {
		j.drawG1(g1)
	}
	if j.kind == trialProfitLossKind {
		j.line("Total Profit", &j.profit, "B", "L", 1.3)
	}
	return j.pdf.Output(w)
}

func (j *TrialReportJob) drawTitle() {
	t := j.title[0]
	if string(j.meta.Trijaya) == "true" {
		t = j.title[1]
	}
	j.pdf.SetFont(j.font.Family, "B", 13)
	j.pdf.CellFormat(0, 8, j.tr(t), "", 1, "C", false, 0, "")
	j.pdf.Ln(2)
}

func monthLabel(month, year model.FlexString) string {
	m, err := time.Parse("1", strings.TrimLeft(string(month), "0"))
	if err != nil {
		return strings.TrimSpace(string(month) + " " + string(year))
	}
	return m.Month().String() + " " + string(year)
}

func (j *TrialReportJob) drawPeriod() {
	j.pdf.SetFont(j.font.Family, "B", 10)
	j.pdf.CellFormat(j.colW[0], trialLineH+1, "Period :", "", 0, "L", false, 0, "")
	labels := [3]string{
		monthLabel(j.meta.Month2, j.meta.Year2),
		monthLabel(j.meta.Month1, j.meta.Year1),
		monthLabel(j.meta.Month, j.meta.Year),
	}
	for i, l := range labels {
		j.pdf.CellFormat(j.colW[i+1], trialLineH+1, j.tr(l), "", 0, "R", false, 0, "")
	}
	j.pdf.Ln(trialLineH + 1)
}

func (j *TrialReportJob) drawG1(g1 *trialGroup1) {
	var tot1 [3]decimal.Decimal
	j.line(g1.name, nil, "B", "C", 0)
	for _, g2 := range g1.g2 {
		var tot2 [3]decimal.Decimal
		j.line(g2.name, nil, "B", "L", 0)
		for _, g3 := range g2.g3 {
			var tot3 [3]decimal.Decimal
			if j.detail {
				j.line(g3.name, nil, "BI", "L", 0)
			}
			for _, l := range g3.leaves {
				j.line(l.name, &l.val, "", "L", 0)
				for i := range tot3 {
					tot3[i] = tot3[i].Add(l.val[i])
				}
			}
			if j.detail {
				j.line("Total "+g3.name, &tot3, "I", "L", 1)
			}
			for i := range tot2 {
				tot2[i] = tot2[i].Add(tot3[i])
			}
		}
		j.line("Total "+g2.name, &tot2, "B", "L", 1)
		for i := range tot1 {
			tot1[i] = tot1[i].Add(tot2[i])
		}
	}
	j.line("Total "+g1.name, &tot1, "B", "C", 1.5)
}

// line draws one row, moving to a new page first when it does not fit. gap is blank space after the row.
func (j *TrialReportJob) line(label string, vals *[3]decimal.Decimal, style, align string, gap float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+trialLineH > pageH-trialMargin {
		j.pdf.AddPage()
	}
	j.pdf.SetFont(j.font.Family, style, trialFontPt)
	if vals == nil {
		j.pdf.CellFormat(0, trialLineH, j.tr(label), "", 1, align, false, 0, "")
		return
	}
	j.pdf.CellFormat(j.colW[0], trialLineH, j.tr(label), "", 0, align, false, 0, "")
	for i, v := range vals {
		j.pdf.CellFormat(j.colW[i+1], trialLineH, j.fmtVal(v), "", 0, "R", false, 0, "")
	}
	j.pdf.Ln(trialLineH + gap)
}

// Only the summary balance uses 2 decimals with (parentheses) for negatives; the rest follow the old blades with whole numbers.
func (j *TrialReportJob) fmtVal(v decimal.Decimal) string {
	if j.kind == trialBalanceKind && !j.detail {
		return pdfkit.FormatAccounting(v)
	}
	return strings.TrimSuffix(pdfkit.FormatDecimal(v.Round(0)), ".00")
}
