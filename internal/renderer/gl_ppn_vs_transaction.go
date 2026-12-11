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
	glpMarginL = 10.0
	glpMarginT = 10.0
	glpMarginR = 10.0
	glpMarginB = 12.0
)

// Column width ratios; scaled to the real table width so A3 and A4 both work.
var glpColRatio = [5]float64{0.24, 0.18, 0.19, 0.19, 0.20}

var glpColHeaders = [5]string{"Transaction ID", "Transaction Date", "PPn Jurnal", "PPn Transaction", "Diff"}

var glpColAligns = [5]string{"L", "L", "R", "R", "R"}

// GLPPNMeta adds the month/year the upstream API returns next to the common meta.
type GLPPNMeta struct {
	model.ReportMeta
	Month model.FlexString `json:"month"`
	Year  model.FlexString `json:"year"`
}

// GLPPNRow is one transaction where the PPn in the journal is compared to the PPn in the transaction.
type GLPPNRow struct {
	TransactionID model.FlexString  `json:"transaction_id"`
	Tanggal       string            `json:"tanggal"`
	PPnJurnal     model.FlexDecimal `json:"ppn_jurnal"`
	PPnTrans      model.FlexDecimal `json:"ppn_trans"`
}

// GLPPNVsTransactionJob streams rows into the "GL(PPN) VS Transaction" report PDF.
type GLPPNVsTransactionJob struct {
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   GLPPNMeta
	colW   [5]float64
	tableW float64

	rowCount  int
	totalDiff decimal.Decimal
}

// NewGLPPNVsTransactionJob creates a fresh renderer job.
func NewGLPPNVsTransactionJob(font pdfkit.FontConfig) *GLPPNVsTransactionJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &GLPPNVsTransactionJob{font: font}
}

// InitMeta decodes meta and starts the first page.
func (j *GLPPNVsTransactionJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = "General Ladger PPn"
	}
	return j.onMeta()
}

// DecodeRow decodes and draws one row.
func (j *GLPPNVsTransactionJob) DecodeRow(dec *json.Decoder) error {
	var row GLPPNRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *GLPPNVsTransactionJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "gl_ppn_vs_transaction.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *GLPPNVsTransactionJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the total (or the empty message) and writes the PDF.
func (j *GLPPNVsTransactionJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.SetFont(j.font.Family, "", 8)
	if j.rowCount == 0 {
		j.pdf.CellFormat(j.tableW, 6, "Data tidak ditemukan", "", 1, "C", false, 0, "")
	} else {
		j.ensureSpace(6)
		j.pdf.SetFont(j.font.Family, "B", 8)
		left := j.colW[0] + j.colW[1] + j.colW[2]
		j.pdf.CellFormat(left, 6, "", "", 0, "L", false, 0, "")
		j.pdf.CellFormat(j.colW[3], 6, "Total", "1", 0, "R", false, 0, "")
		j.pdf.CellFormat(j.colW[4], 6, pdfkit.FormatDecimalEU(j.totalDiff), "1", 1, "R", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *GLPPNVsTransactionJob) onMeta() error {
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, glpMarginL, glpMarginT, glpMarginR, glpMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - glpMarginL - glpMarginR
	for i, r := range glpColRatio {
		j.colW[i] = r * j.tableW
	}

	// Header repeats from page 2; page 1 draws title and header itself.
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() > 1 {
			j.drawTableHeader()
		}
	})
	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 7, j.tableW, "")
	})

	pdf.AddPage()
	pdf.SetFont(j.font.Family, "B", 14)
	pdf.CellFormat(j.tableW, 8, j.tr(j.meta.ReportTitle), "", 1, "C", false, 0, "")
	pdf.SetFont(j.font.Family, "", 10)
	pdf.CellFormat(j.tableW, 6, j.tr(fmt.Sprintf("Periode : %s / %s", j.meta.Month, j.meta.Year)), "", 1, "L", false, 0, "")
	pdf.Ln(1.5)
	j.drawTableHeader()
	return pdf.Error()
}

func (j *GLPPNVsTransactionJob) onRow(row GLPPNRow) error {
	diff := row.PPnJurnal.Decimal.Sub(row.PPnTrans.Decimal)
	j.totalDiff = j.totalDiff.Add(diff)
	j.rowCount++

	vals := [5]string{
		string(row.TransactionID),
		pdfkit.FormatDate(row.Tanggal, "02-01-2006"),
		pdfkit.FormatDecimalEU(row.PPnJurnal.Decimal),
		pdfkit.FormatDecimalEU(row.PPnTrans.Decimal),
		pdfkit.FormatDecimalEU(diff),
	}

	const rowH = 5.5
	j.ensureSpace(rowH)
	j.pdf.SetFont(j.font.Family, "", 8)
	for i, v := range vals {
		ln := 0
		if i == 4 {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[i], rowH, j.tr(v), "", ln, glpColAligns[i], false, 0, "")
	}
	return j.pdf.Error()
}

func (j *GLPPNVsTransactionJob) drawTableHeader() {
	j.pdf.SetFont(j.font.Family, "B", 8)
	for i, h := range glpColHeaders {
		ln := 0
		if i == len(glpColHeaders)-1 {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[i], 6.5, h, "1", ln, "C", false, 0, "")
	}
}

func (j *GLPPNVsTransactionJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-glpMarginB {
		j.pdf.AddPage()
	}
}
