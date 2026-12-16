package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

const (
	budgetMargin = 10.0
	budgetFontPt = 10.0
	budgetLineH  = 8.0
)

var budgetColRatio = [5]float64{0.08, 0.30, 0.22, 0.15, 0.25}

var budgetNormalMargin = [6]string{"1% s/d 2%", "7% s/d 8%", "68% s/d 70%", "2.50%", "2.50%", "2%"}

// BudgetingAsset is one depreciation line; only rent assets of the report month count.
type BudgetingAsset struct {
	DepreciationName string            `json:"depreciation_name"`
	Cost             model.FlexDecimal `json:"cost"`
	Bulan            model.FlexString  `json:"bulan"`
	Tahun            model.FlexString  `json:"tahun"`
}

// BudgetingMeta carries the period and the (small) assets list, which arrives as a top-level field.
type BudgetingMeta struct {
	model.ReportMeta
	Month  model.FlexString `json:"month"`
	Year   model.FlexString `json:"year"`
	Assets []BudgetingAsset `json:"assets"`
}

// BudgetingJob streams the profit-and-loss rows into the cost totals and draws one table at the end.
type BudgetingJob struct {
	pdf  *fpdf.Fpdf
	font pdfkit.FontConfig
	tr   func(string) string
	meta BudgetingMeta

	pendapatan, rt, gaji, hpp, marketing, penyusutan decimal.Decimal
}

// NewBudgetingJob creates a fresh renderer job.
func NewBudgetingJob(font pdfkit.FontConfig) *BudgetingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &BudgetingJob{font: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *BudgetingJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, budgetMargin, budgetMargin, budgetMargin, budgetMargin, j.font)
	if err != nil {
		return err
	}
	j.pdf, j.tr = pdf, tr
	return pdf.Error()
}

// DecodeRow classifies one profit-and-loss row into the cost buckets.
func (j *BudgetingJob) DecodeRow(dec *json.Decoder) error {
	var row TrialRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	amount := row.Credit.Sub(row.Debet.Decimal).Add(row.InitialValue.Decimal)
	cost := amount.Neg()

	if row.Header1 == "PENJUALAN" {
		j.pendapatan = j.pendapatan.Add(amount)
	}
	if strings.Contains(row.NmAcc, "BIAYA RT") {
		j.rt = j.rt.Add(cost)
	}
	if strings.Contains(row.Header3, "BIAYA KARYAWAN") && strings.Contains(row.NmAcc, "BIAYA GAJI") {
		j.gaji = j.gaji.Add(cost)
	}
	if row.Header1 == "HARGA POKOK PENJUALAN" {
		j.hpp = j.hpp.Add(cost)
	}
	if row.Header3 == "BIAYA PROMOSI" {
		j.marketing = j.marketing.Add(cost)
	}
	if strings.Contains(row.Header3, "PENYUSUTAN") {
		j.penyusutan = j.penyusutan.Add(cost)
	}
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *BudgetingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "budgeting.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *BudgetingJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// sewa sums rent assets of the report month. Like the old blade, only a repeat of the previous
// asset name is skipped, not every duplicate.
func (j *BudgetingJob) sewa() decimal.Decimal {
	month, _ := strconv.Atoi(strings.TrimSpace(string(j.meta.Month)))
	year, _ := strconv.Atoi(strings.TrimSpace(string(j.meta.Year)))
	total := decimal.Zero
	prev := ""
	for _, a := range j.meta.Assets {
		bulan, _ := strconv.Atoi(strings.TrimSpace(string(a.Bulan)))
		tahun, _ := strconv.Atoi(strings.TrimSpace(string(a.Tahun)))
		if strings.Contains(a.DepreciationName, "Sewa") && prev != a.DepreciationName && bulan == month && tahun == year {
			total = total.Add(a.Cost.Decimal)
			prev = a.DepreciationName
		}
	}
	return total
}

// RenderTo draws the budgeting table and writes the PDF.
func (j *BudgetingJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	pdf := j.pdf
	pdf.AddPage()
	tableW, _ := pdf.GetPageSize()
	tableW -= 2 * budgetMargin
	var colW [5]float64
	for i, r := range budgetColRatio {
		colW[i] = r * tableW
	}

	month, _ := strconv.Atoi(strings.TrimSpace(string(j.meta.Month)))
	period := string(j.meta.Month)
	if month >= 1 && month <= 12 {
		period = time.Month(month).String()
	}
	pdf.SetFont(j.font.Family, "B", 18)
	pdf.CellFormat(tableW, 10, "Budgeting", "", 1, "C", false, 0, "")
	pdf.SetFont(j.font.Family, "B", 14)
	pdf.CellFormat(tableW, 8, j.tr(fmt.Sprintf("Period: %s %s", period, j.meta.Year)), "", 1, "C", false, 0, "")
	pdf.Ln(4)

	pdf.SetFont(j.font.Family, "", budgetFontPt)
	j.cell(budgetMargin, colW[0], "PENDAPATAN", "L", "")
	j.cell(budgetMargin+colW[0], tableW-colW[0], pdfkit.FormatDecimal(j.pendapatan), "L", "")
	pdf.Ln(budgetLineH)

	pdf.SetFont(j.font.Family, "B", budgetFontPt)
	x := budgetMargin
	for i, h := range [5]string{"NO", "BIAYA", "JUMLAH", "MARGIN", "MARGIN NORMAL"} {
		j.cell(x, colW[i], h, "C", "F")
		x += colW[i]
	}
	pdf.Ln(budgetLineH)

	costs := [6]struct {
		name   string
		amount decimal.Decimal
	}{
		{"RT", j.rt}, {"GAJI", j.gaji}, {"HPP", j.hpp},
		{"SEWA", j.sewa()}, {"PENYUSUTAN", j.penyusutan}, {"MARKETING", j.marketing},
	}
	pdf.SetFont(j.font.Family, "", budgetFontPt)
	total := decimal.Zero
	for i, c := range costs {
		// The old blade divided by zero here. Show 0% when there is no revenue.
		margin := decimal.Zero
		if !j.pendapatan.IsZero() {
			margin = c.amount.Mul(decimal.NewFromInt(100)).DivRound(j.pendapatan, 6)
		}
		x = budgetMargin
		for k, v := range [5]string{
			strconv.Itoa(i + 1), c.name, pdfkit.FormatDecimal(c.amount),
			pdfkit.FormatDecimal(margin) + "%", budgetNormalMargin[i],
		} {
			align := "L"
			switch k {
			case 0:
				align = "C"
			case 2:
				align = "R"
			}
			j.cell(x, colW[k], v, align, "")
			x += colW[k]
		}
		pdf.Ln(budgetLineH)
		total = total.Add(c.amount)
	}

	pdf.SetFont(j.font.Family, "B", budgetFontPt)
	j.cell(budgetMargin, colW[0]+colW[1], "Total", "R", "F")
	j.cell(budgetMargin+colW[0]+colW[1], tableW-colW[0]-colW[1], ": "+pdfkit.FormatDecimal(total), "L", "F")
	pdf.Ln(budgetLineH)
	return pdf.Output(w)
}

// cell draws one bordered cell at x on the current row without moving to the next line.
func (j *BudgetingJob) cell(x, w float64, text, align, fill string) {
	y := j.pdf.GetY()
	style := "D"
	if fill == "F" {
		j.pdf.SetFillColor(242, 242, 242)
		style = "FD"
	}
	j.pdf.Rect(x, y, w, budgetLineH, style)
	j.pdf.SetXY(x+1.5, y)
	j.pdf.CellFormat(w-3, budgetLineH, j.tr(text), "", 0, align, false, 0, "")
	j.pdf.SetXY(x, y)
}
