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
	mpMargin = 10.0
	mpLineH  = 3.6
	mpFontPt = 7.5
)

// MaterialPackagingItem is one purchased item with its price movement.
type MaterialPackagingItem struct {
	ItemName                string            `json:"item_name"`
	AvgPricePrevious        model.FlexDecimal `json:"avg_price_previous"`
	AvgPriceCurrent         model.FlexDecimal `json:"avg_price_current"`
	PurchaseDifference      model.FlexDecimal `json:"purchase_difference"`
	UsageQty                model.FlexDecimal `json:"usage_qty"`
	TotalPurchaseDifference model.FlexDecimal `json:"total_purchase_difference"`
}

// MaterialPackagingCogs holds the COGS percentages of the two months.
type MaterialPackagingCogs struct {
	PreviousCogs model.FlexDecimal `json:"previous_cogs"`
	CurrentCogs  model.FlexDecimal `json:"current_cogs"`
	Difference   model.FlexDecimal `json:"difference"`
}

// MaterialPackagingDoc is the payload: `data` holds an object, so this is a document job.
type MaterialPackagingDoc struct {
	Month          model.FlexString `json:"month"`
	Year           model.FlexString `json:"year"`
	Paper          string           `json:"paper"`
	Orientation    string           `json:"orientation"`
	Disposition    string           `json:"disposition"`
	OutputFilename string           `json:"output_filename"`
	Data           struct {
		Details []MaterialPackagingItem `json:"details"`
		Cogs    MaterialPackagingCogs   `json:"cogs"`
	} `json:"data"`
}

// MaterialPackagingJob renders the material and packaging purchase impact on COGS. Port of the reportAnalyzer blade.
type MaterialPackagingJob struct {
	font  pdfkit.FontConfig
	doc   MaterialPackagingDoc
	month int
	disp  string
}

// NewMaterialPackagingJob creates a fresh renderer job.
func NewMaterialPackagingJob(font pdfkit.FontConfig) *MaterialPackagingJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &MaterialPackagingJob{font: font}
}

// InitDocument decodes and validates the payload.
func (j *MaterialPackagingJob) InitDocument(raw json.RawMessage) error {
	if err := json.Unmarshal(raw, &j.doc); err != nil {
		return fmt.Errorf("%w: decode material packaging: %v", model.ErrInvalidPayload, err)
	}
	var m int
	if _, err := fmt.Sscanf(string(j.doc.Month), "%d", &m); err != nil || m < 1 || m > 12 {
		return fmt.Errorf("%w: invalid month %q", model.ErrInvalidPayload, j.doc.Month)
	}
	j.month = m
	var err error
	if j.doc.Paper, err = pdfkit.NormalizePaper(j.doc.Paper); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if j.doc.Orientation, err = pdfkit.NormalizeOrientation(j.doc.Orientation); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if j.disp, err = pdfkit.NormalizeDisposition(j.doc.Disposition); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return nil
}

// Filename returns the sanitized Content-Disposition filename.
func (j *MaterialPackagingJob) Filename() string {
	return pdfkit.SafePDFFilename(j.doc.OutputFilename, "", "material-packaging-analysis.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *MaterialPackagingJob) Disposition() string { return j.disp }

// labels mirror the blade: the long labels use PHP's mktime default year (current year), the COGS labels use the report year.
func (j *MaterialPackagingJob) labels() (prevLabel, currLabel, prevCogs, currCogs, full string) {
	prevMonth, prevYear := time.Month(j.month-1), string(j.doc.Year)
	if j.month == 1 {
		prevMonth = 12
		var y int
		fmt.Sscanf(string(j.doc.Year), "%d", &y)
		prevYear = fmt.Sprint(y - 1)
	}
	cur := time.Month(j.month)
	nowYear := time.Now().Year()
	prevLabel = fmt.Sprintf("%s %d", prevMonth, nowYear)
	currLabel = fmt.Sprintf("%s %d", cur, nowYear)
	prevCogs = strings.ToUpper(prevMonth.String()[:3]) + " " + prevYear
	currCogs = strings.ToUpper(cur.String()[:3]) + " " + string(j.doc.Year)
	full = strings.ToUpper(cur.String())
	return
}

func mpPct(d decimal.Decimal) string { return pdfkit.FormatDecimal(d) + "%" }

// RenderTo draws the item table, the TOTAL row and the COGS table.
func (j *MaterialPackagingJob) RenderTo(w io.Writer) error {
	pdf, tr, err := pdfkit.NewPDF(j.doc.Orientation, j.doc.Paper, mpMargin, mpMargin, mpMargin, mpMargin, j.font)
	if err != nil {
		return err
	}
	pageW, pageH := pdf.GetPageSize()
	tableW := pageW - 2*mpMargin
	isUTF8 := j.font.UTF8FontPath != ""
	prevLabel, currLabel, prevCogs, currCogs, full := j.labels()

	pct := [8]float64{3, 24, 12, 12, 12, 8, 13, 16}
	var widths [8]float64
	for i, p := range pct {
		widths[i] = tableW * p / 100
	}

	pdf.AddPage()
	pdf.SetFont(j.font.Family, "B", 12)
	pdf.CellFormat(tableW, 6, tr("ANALYSIS REPORT ON THE IMPACT OF MATERIAL AND PACKAGING PURCHASES ON COGS"), "", 1, "C", false, 0, "")
	pdf.SetFont(j.font.Family, "", 10.5)
	pdf.CellFormat(tableW, 5, tr(full+" "+string(j.doc.Year)), "", 1, "C", false, 0, "")
	pdf.Ln(3)

	box := func(x, y, wd, h float64, grey int) {
		pdf.SetFillColor(grey, grey, grey)
		pdf.Rect(x, y, wd, h, "DF")
	}

	headers := [8][2]string{
		{"No", ""}, {"Item Name", ""},
		{"Average Price", prevLabel}, {"Average Price", currLabel},
		{"Purchase Price", "Increase / Decrease"}, {"Usage Qty", ""},
		{"Total Purchase Price", "Increase / Decrease"}, {"Impact On COGS", ""},
	}
	pdf.SetFont(j.font.Family, "B", mpFontPt)
	var hLines [8][]string
	maxLines := 1
	for i, h := range headers {
		for _, part := range h {
			if part != "" {
				hLines[i] = append(hLines[i], pdfkit.SplitWrapped(pdf, tr, isUTF8, part, widths[i]-3)...)
			}
		}
		if len(hLines[i]) > maxLines {
			maxLines = len(hLines[i])
		}
	}
	headerH := float64(maxLines)*mpLineH + 2
	drawHeader := func() {
		x, y := mpMargin, pdf.GetY()
		pdf.SetFont(j.font.Family, "B", mpFontPt)
		for i := range headers {
			box(x, y, widths[i], headerH, 0xff)
			top := y + (headerH-float64(len(hLines[i]))*mpLineH)/2
			for li, line := range hLines[i] {
				pdf.SetXY(x, top+float64(li)*mpLineH)
				pdf.CellFormat(widths[i], mpLineH, line, "", 0, "C", false, 0, "")
			}
			x += widths[i]
		}
		pdf.SetXY(mpMargin, y+headerH)
	}
	drawHeader()

	total := decimal.Zero
	for n, it := range j.doc.Data.Details {
		pdf.SetFont(j.font.Family, "", mpFontPt)
		lines := pdfkit.SplitWrapped(pdf, tr, isUTF8, it.ItemName, widths[1]-3)
		rowH := float64(len(lines))*mpLineH + 2
		if rowH < 6 {
			rowH = 6
		}
		if pdf.GetY()+rowH > pageH-mpMargin {
			pdf.AddPage()
			drawHeader()
		}
		x, y := mpMargin, pdf.GetY()
		vals := [8]string{
			fmt.Sprint(n + 1), "",
			pdfkit.FormatAccounting(it.AvgPricePrevious.Decimal),
			pdfkit.FormatAccounting(it.AvgPriceCurrent.Decimal),
			pdfkit.FormatAccounting(it.PurchaseDifference.Decimal),
			pdfkit.FormatAccounting(it.UsageQty.Decimal),
			pdfkit.FormatAccounting(it.TotalPurchaseDifference.Decimal),
			"",
		}
		for i := range widths {
			box(x, y, widths[i], rowH, 0xff)
			switch i {
			case 0:
				pdf.SetXY(x, y)
				pdf.CellFormat(widths[i], rowH, vals[i], "", 0, "C", false, 0, "")
			case 1:
				for li, line := range lines {
					pdf.SetXY(x+1.5, y+1+float64(li)*mpLineH)
					pdf.CellFormat(widths[i]-3, mpLineH, line, "", 0, "L", false, 0, "")
				}
			case 7:
			default:
				pdf.SetXY(x+1.5, y)
				pdf.CellFormat(widths[i]-3, rowH, vals[i], "", 0, "R", false, 0, "")
			}
			x += widths[i]
		}
		total = total.Add(it.TotalPurchaseDifference.Decimal)
		pdf.SetXY(mpMargin, y+rowH)
	}

	if pdf.GetY()+6 > pageH-mpMargin {
		pdf.AddPage()
		drawHeader()
	}
	x, y := mpMargin, pdf.GetY()
	labelW := widths[0] + widths[1] + widths[2] + widths[3] + widths[4] + widths[5]
	pdf.SetFont(j.font.Family, "B", mpFontPt)
	box(x, y, labelW, 6, 0xf0)
	pdf.SetXY(x, y)
	pdf.CellFormat(labelW, 6, "TOTAL", "", 0, "C", false, 0, "")
	box(x+labelW, y, widths[6], 6, 0xf0)
	pdf.SetXY(x+labelW, y)
	pdf.CellFormat(widths[6]-1.5, 6, pdfkit.FormatAccounting(total), "", 0, "R", false, 0, "")
	box(x+labelW+widths[6], y, widths[7], 6, 0xf0)
	pdf.SetXY(mpMargin, y+6)

	pdf.Ln(4)
	j.drawCogs(pdf, tr, pageW, pageH, prevCogs, currCogs)
	return pdf.Output(w)
}

func (j *MaterialPackagingJob) drawCogs(pdf *fpdf.Fpdf, tr func(string) string, pageW, pageH float64, prevCogs, currCogs string) {
	const colW, hdrH, rowH = 46.0, 7.0, 7.0
	if pdf.GetY()+hdrH+rowH > pageH-mpMargin {
		pdf.AddPage()
	}
	x0, y := pageW-mpMargin-3*colW, pdf.GetY()
	cg := j.doc.Data.Cogs
	heads := [3]string{"COGS " + prevCogs, "COGS " + currCogs, "DIFFERENCE"}
	vals := [3]string{mpPct(cg.PreviousCogs.Decimal), mpPct(cg.CurrentCogs.Decimal), mpPct(cg.Difference.Decimal)}
	for i := 0; i < 3; i++ {
		x := x0 + float64(i)*colW
		pdf.SetFillColor(0xff, 0xff, 0xff)
		pdf.SetFont(j.font.Family, "B", 8)
		pdf.Rect(x, y, colW, hdrH, "DF")
		pdf.SetXY(x, y)
		pdf.CellFormat(colW, hdrH, tr(heads[i]), "", 0, "C", false, 0, "")
		style := ""
		if i == 2 {
			style = "B"
		}
		pdf.SetFont(j.font.Family, style, 8)
		pdf.Rect(x, y+hdrH, colW, rowH, "DF")
		pdf.SetXY(x+2, y+hdrH)
		pdf.CellFormat(colW-4, rowH, vals[i], "", 0, "R", false, 0, "")
	}
	pdf.SetXY(mpMargin, y+hdrH+rowH)
}
