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
	salesMarginL = 8.0
	salesMarginT = 10.0
	salesMarginR = 8.0
	salesMarginB = 12.0
	salesFontPt  = 6.0
	salesLineH   = 3.0
	salesMinRowH = 4.2
)

// SalesRow is one invoice line (detail report) or one invoice (summary report).
// One struct serves both templates because the upstream queries share most columns.
type SalesRow struct {
	ShippingID     model.FlexString  `json:"shipping_id"`
	InvoiceID      model.FlexString  `json:"invoice_id"`
	Date           string            `json:"date"`
	ShippingType   model.FlexString  `json:"shipping_type"`
	CustomerName   model.FlexString  `json:"nm_acc6"`
	GroupName      model.FlexString  `json:"group_name"`
	ProjectType    model.FlexString  `json:"project_type"`
	OutletName     model.FlexString  `json:"outlet_name"`
	AreaName       model.FlexString  `json:"area_name"`
	TopInvoice     model.FlexString  `json:"topInvoice"`
	TopCustomer    model.FlexString  `json:"topCustomer"`
	VarietyName    model.FlexString  `json:"variety_name"`
	InventoryName  model.FlexString  `json:"inventory_name"`
	Power          model.FlexString  `json:"power"`
	Qty            model.FlexDecimal `json:"qty"`
	UomID          model.FlexString  `json:"uom_id"`
	Nominal        model.FlexDecimal `json:"Nominal"`
	Disc1          model.FlexDecimal `json:"disc1"`
	Disc2          model.FlexDecimal `json:"disc2"`
	DiscNominal    model.FlexDecimal `json:"discNominal"`
	SubTotal       model.FlexDecimal `json:"sub_total"`
	DiscountGlobal model.FlexDecimal `json:"DiscountGlobal"`
	DPPercentage   model.FlexDecimal `json:"dp_percentage"`
	DP             model.FlexDecimal `json:"DP"`
	Grandtotal     model.FlexDecimal `json:"Grandtotal"`
	VAT            model.FlexDecimal `json:"vat"`
	GrandtotalVAT  model.FlexDecimal `json:"grandtotalVAT"`
}

type salesSpec struct {
	defaultTitle string
	filename     string
	headers      []string
	ratios       []float64
	aligns       []string
	// totalCols are the columns that are safe to add up. Detail repeats invoice-level
	// amounts (VAT, Grandtotal, ...) on every line, so summing them would double count.
	totalCols []int
	// cells gets the 1-based row number and the Product ID label (detail only).
	cells func(r SalesRow, no int, product string) []string
}

func eu(d model.FlexDecimal) string { return pdfkit.FormatDecimalEU(d.Decimal) }

func salesCommon(r SalesRow, no int) []string {
	return []string{
		fmt.Sprint(no),
		string(r.ShippingID),
		string(r.InvoiceID),
		pdfkit.FormatDate(r.Date, "02-01-2006"),
		string(r.ShippingType),
		string(r.CustomerName),
		string(r.GroupName),
		string(r.ProjectType),
		string(r.OutletName),
		string(r.AreaName),
		string(r.TopInvoice),
		string(r.TopCustomer),
	}
}

var salesDetailSpec = salesSpec{
	defaultTitle: "Sales Report By Detail",
	filename:     "sales_report_detail.pdf",
	headers: []string{"No.", "Shipping ID", "Invoice ID", "Invoice Date", "Shipment", "Customer Name",
		"Customer Type", "Project Type", "Outlet", "Area Kirim", "TOP Invoice", "TOP Customer", "Product ID",
		"Quantity", "Uom", "Price", "Discount", "Discount 2", "Discount Nominal", "Total", "Discount Global",
		"Persentasi DP (%)", "Downpayment", "Grandtotal", "VAT", "Grandtotal(VAT)"},
	ratios: []float64{0.02, 0.05, 0.045, 0.035, 0.03, 0.07, 0.04, 0.04, 0.04, 0.04, 0.03, 0.03, 0.07,
		0.03, 0.02, 0.04, 0.035, 0.035, 0.035, 0.04, 0.035, 0.03, 0.04, 0.04, 0.035, 0.045},
	aligns: []string{"R", "L", "L", "L", "L", "L", "L", "L", "L", "L", "L", "L", "L",
		"R", "L", "R", "R", "R", "R", "R", "R", "R", "R", "R", "R", "R"},
	totalCols: []int{18, 19},
	cells: func(r SalesRow, no int, product string) []string {
		out := salesCommon(r, no)
		out = append(out, product, eu(r.Qty), string(r.UomID), eu(r.Nominal), eu(r.Disc1), eu(r.Disc2),
			eu(r.DiscNominal), eu(r.SubTotal), eu(r.DiscountGlobal), eu(r.DPPercentage), eu(r.DP),
			eu(r.Grandtotal), eu(r.VAT), eu(r.GrandtotalVAT))
		return out
	},
}

var salesSummarySpec = salesSpec{
	defaultTitle: "Sales Report By Summary",
	filename:     "sales_report_summary.pdf",
	headers: []string{"No.", "Shipping ID", "Invoice ID", "Invoice Date", "Shipment", "Customer Name",
		"Customer Type", "Project Type", "Outlet", "Area Kirim", "TOP Invoice", "TOP Customer",
		"Discount Global", "Persentasi DP (%)", "Downpayment", "Grandtotal", "VAT", "Grandtotal(VAT)"},
	ratios: []float64{0.03, 0.07, 0.07, 0.05, 0.05, 0.08, 0.06, 0.06, 0.07, 0.06, 0.04, 0.04,
		0.055, 0.045, 0.05, 0.06, 0.05, 0.06},
	aligns: []string{"R", "L", "L", "L", "L", "L", "L", "L", "L", "L", "L", "L",
		"R", "R", "R", "R", "R", "R"},
	totalCols: []int{12, 14, 15, 16, 17},
	cells: func(r SalesRow, no int, _ string) []string {
		out := salesCommon(r, no)
		out = append(out, eu(r.DiscountGlobal), eu(r.DPPercentage), eu(r.DP), eu(r.Grandtotal),
			eu(r.VAT), eu(r.GrandtotalVAT))
		return out
	},
}

// SalesReportJob streams sales rows into the detail or summary PDF.
type SalesReportJob struct {
	spec   salesSpec
	pdf    *fpdf.Fpdf
	font   pdfkit.FontConfig
	tr     func(string) string
	meta   model.ReportMeta
	colW   []float64
	tableW float64

	// formatName is a pattern like "variety_name inventory_name power" that the app
	// stores per company. Doing the replace here avoids a per-row PHP loop over the body.
	formatName string

	rowCount int
	totals   map[int]decimal.Decimal
}

func newSalesJob(spec salesSpec, font pdfkit.FontConfig) *SalesReportJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &SalesReportJob{spec: spec, font: font, totals: make(map[int]decimal.Decimal)}
}

// NewSalesReportDetailJob creates a job for the per-line report.
func NewSalesReportDetailJob(font pdfkit.FontConfig) *SalesReportJob {
	return newSalesJob(salesDetailSpec, font)
}

// NewSalesReportSummaryJob creates a job for the per-invoice report.
func NewSalesReportSummaryJob(font pdfkit.FontConfig) *SalesReportJob {
	return newSalesJob(salesSummarySpec, font)
}

// InitMeta decodes meta and starts the first page.
func (j *SalesReportJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
		var extra struct {
			FormatName string `json:"format_name"`
		}
		if err := json.Unmarshal(raw, &extra); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
		j.formatName = extra.FormatName
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.meta.ReportTitle) == "" {
		j.meta.ReportTitle = j.spec.defaultTitle
	}
	return j.onMeta()
}

// DecodeRow decodes and draws one row.
func (j *SalesReportJob) DecodeRow(dec *json.Decoder) error {
	var row SalesRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *SalesReportJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, j.spec.filename)
}

// Disposition returns "inline" or "attachment".
func (j *SalesReportJob) Disposition() string {
	if j.meta.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo draws the totals (or the empty message) and writes the PDF.
func (j *SalesReportJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.pdf.SetFont(j.font.Family, "", 8)
	if j.rowCount == 0 {
		j.pdf.CellFormat(j.tableW, 6, "Data tidak ditemukan", "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.ensureSpace(6)
	j.pdf.SetFont(j.font.Family, "B", salesFontPt+0.5)
	first := j.spec.totalCols[0]
	skip := 0.0
	for i := 0; i < first-1; i++ {
		skip += j.colW[i]
	}
	j.pdf.CellFormat(skip, 5.5, "", "", 0, "L", false, 0, "")
	j.pdf.CellFormat(j.colW[first-1], 5.5, "Total", "1", 0, "R", false, 0, "")
	last := len(j.colW) - 1
	for i := first; i <= last; i++ {
		ln := 0
		if i == last {
			ln = 1
		}
		txt, border := "", ""
		if t, ok := j.totals[i]; ok {
			txt, border = pdfkit.FormatDecimalEU(t), "1"
		}
		j.pdf.CellFormat(j.colW[i], 5.5, txt, border, ln, "R", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *SalesReportJob) onMeta() error {
	pdf, tr, err := pdfkit.NewPDF(j.meta.Orientation, j.meta.Paper, salesMarginL, salesMarginT, salesMarginR, salesMarginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - salesMarginL - salesMarginR
	j.colW = make([]float64, len(j.spec.ratios))
	for i, r := range j.spec.ratios {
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
	period := fmt.Sprintf("Periode : %s - %s",
		pdfkit.FormatDate(j.meta.SDate, "02-01-2006"), pdfkit.FormatDate(j.meta.Date, "02-01-2006"))
	pdf.CellFormat(j.tableW, 6, j.tr(period), "", 1, "L", false, 0, "")
	pdf.Ln(1.5)
	j.drawTableHeader()
	return pdf.Error()
}

func (j *SalesReportJob) productLabel(r SalesRow) string {
	return strings.NewReplacer(
		"variety_name", string(r.VarietyName),
		"inventory_name", string(r.InventoryName),
		"power", string(r.Power),
	).Replace(j.formatName)
}

func (j *SalesReportJob) onRow(row SalesRow) error {
	j.rowCount++
	vals := j.spec.cells(row, j.rowCount, j.productLabel(row))
	for _, c := range j.spec.totalCols {
		// Cell text is already formatted, so add the raw value, not the text.
		j.totals[c] = j.totals[c].Add(j.rawAmount(row, c))
	}

	j.pdf.SetFont(j.font.Family, "", salesFontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	lines := make([][]string, len(vals))
	maxLines := 1
	for i, v := range vals {
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-1.2)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	rowH := float64(maxLines)*salesLineH + 1.4
	if rowH < salesMinRowH {
		rowH = salesMinRowH
	}
	j.ensureSpace(rowH)

	y0 := j.pdf.GetY()
	x := salesMarginL
	for i := range vals {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, rowH, "D")
		for li, line := range lines[i] {
			j.pdf.SetXY(x+0.6, y0+0.7+float64(li)*salesLineH)
			j.pdf.CellFormat(w-1.2, salesLineH, line, "", 0, j.spec.aligns[i], false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(salesMarginL, y0+rowH)
	return j.pdf.Error()
}

// rawAmount returns the unformatted value for a total column. Kept next to the specs'
// column order: see totalCols in salesDetailSpec / salesSummarySpec.
func (j *SalesReportJob) rawAmount(r SalesRow, col int) decimal.Decimal {
	switch j.spec.headers[col] {
	case "Discount Nominal":
		return r.DiscNominal.Decimal
	case "Total":
		return r.SubTotal.Decimal
	case "Discount Global":
		return r.DiscountGlobal.Decimal
	case "Downpayment":
		return r.DP.Decimal
	case "Grandtotal":
		return r.Grandtotal.Decimal
	case "VAT":
		return r.VAT.Decimal
	case "Grandtotal(VAT)":
		return r.GrandtotalVAT.Decimal
	}
	return decimal.Zero
}

func (j *SalesReportJob) drawTableHeader() {
	j.pdf.SetFont(j.font.Family, "B", salesFontPt+0.5)
	isUTF8 := j.font.UTF8FontPath != ""
	lines := make([][]string, len(j.spec.headers))
	maxLines := 1
	for i, h := range j.spec.headers {
		lines[i] = pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, h, j.colW[i]-1.2)
		if len(lines[i]) > maxLines {
			maxLines = len(lines[i])
		}
	}
	h := float64(maxLines)*salesLineH + 2
	if h < 8 {
		h = 8
	}
	y0 := j.pdf.GetY()
	x := salesMarginL
	for i := range lines {
		w := j.colW[i]
		j.pdf.Rect(x, y0, w, h, "D")
		// Center the block of lines vertically.
		top := y0 + (h-float64(len(lines[i]))*salesLineH)/2
		for li, line := range lines[i] {
			j.pdf.SetXY(x+0.6, top+float64(li)*salesLineH)
			j.pdf.CellFormat(w-1.2, salesLineH, line, "", 0, "C", false, 0, "")
		}
		x += w
	}
	j.pdf.SetXY(salesMarginL, y0+h)
}

func (j *SalesReportJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	if j.pdf.GetY()+h > pageH-salesMarginB {
		j.pdf.AddPage()
	}
}
