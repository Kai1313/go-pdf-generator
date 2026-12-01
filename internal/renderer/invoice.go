package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// InvoiceParty identifies the issuer or recipient on an invoice document.
type InvoiceParty struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Email   string `json:"email"`
}

// InvoiceItem represents a single billable line item.
type InvoiceItem struct {
	Description string            `json:"description"`
	Qty         model.FlexDecimal `json:"qty"`
	UnitPrice   model.FlexDecimal `json:"unit_price"`
}

// InvoiceDoc is the structured payload for the starter "invoice" DocumentJob template.
type InvoiceDoc struct {
	InvoiceNo      string            `json:"invoice_no"`
	IssueDate      string            `json:"issue_date"`
	DueDate        string            `json:"due_date"`
	Currency       string            `json:"currency"`
	Paper          string            `json:"paper"`
	Disposition    string            `json:"disposition"`
	OutputFilename string            `json:"output_filename"`
	Logo           string            `json:"logo"`
	Company        InvoiceParty      `json:"company"`
	Customer       InvoiceParty      `json:"customer"`
	Items          []InvoiceItem     `json:"items"`
	TaxRate        model.FlexDecimal `json:"tax_rate"`
	Notes          string            `json:"notes"`
}

// InvoiceJob renders a structured multi-section invoice using DocumentJob.
type InvoiceJob struct {
	font pdfkit.FontConfig
	doc  InvoiceDoc
	disp string
}

// NewInvoiceJob constructs a compiled Invoice DocumentJob.
func NewInvoiceJob(font pdfkit.FontConfig) *InvoiceJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &InvoiceJob{font: font}
}

// InitDocument parses and validates the nested JSON invoice payload.
func (j *InvoiceJob) InitDocument(raw json.RawMessage) error {
	if err := json.Unmarshal(raw, &j.doc); err != nil {
		return fmt.Errorf("%w: decode invoice: %v", model.ErrInvalidPayload, err)
	}
	if strings.TrimSpace(j.doc.InvoiceNo) == "" {
		return fmt.Errorf("%w: missing invoice_no", model.ErrInvalidPayload)
	}
	if strings.TrimSpace(j.doc.Company.Name) == "" {
		return fmt.Errorf("%w: missing company.name", model.ErrInvalidPayload)
	}
	if strings.TrimSpace(j.doc.Customer.Name) == "" {
		return fmt.Errorf("%w: missing customer.name", model.ErrInvalidPayload)
	}
	if len(j.doc.Items) == 0 {
		return fmt.Errorf("%w: invoice requires at least one item", model.ErrInvalidPayload)
	}
	if strings.TrimSpace(j.doc.Currency) == "" {
		j.doc.Currency = "IDR"
	}
	var err error
	if j.doc.Paper, err = pdfkit.NormalizePaper(j.doc.Paper); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	if j.disp, err = pdfkit.NormalizeDisposition(j.doc.Disposition); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return nil
}

// Filename returns the sanitized PDF download filename.
func (j *InvoiceJob) Filename() string {
	return pdfkit.SafePDFFilename(j.doc.OutputFilename, "", "invoice_"+j.doc.InvoiceNo+".pdf")
}

// Disposition returns "inline" or "attachment".
func (j *InvoiceJob) Disposition() string {
	return j.disp
}

// RenderTo renders the multi-section invoice PDF to w.
func (j *InvoiceJob) RenderTo(w io.Writer) error {
	const marginL, marginT, marginR, marginB = 12.0, 12.0, 12.0, 14.0
	pdf, tr, err := pdfkit.NewPDF("P", j.doc.Paper, marginL, marginT, marginR, marginB, j.font)
	if err != nil {
		return err
	}
	pageW, pageH := pdf.GetPageSize()
	tableW := pageW - marginL - marginR
	isUTF8 := j.font.UTF8FontPath != ""

	pdf.SetFooterFunc(func() {
		pdfkit.DrawPageNumberFooter(pdf, tr, j.font.Family, 8, tableW, "")
	})
	pdf.AddPage()

	y0 := pdf.GetY()
	if drawnH, err := pdfkit.DrawLogo(pdf, j.doc.Logo, marginL, y0, 32, 14); err != nil {
		return fmt.Errorf("%w: invalid logo: %v", model.ErrInvalidPayload, err)
	} else if drawnH > 0 {
		pdf.SetY(y0 + drawnH + 2)
	}

	// Header block
	pdf.SetFont(j.font.Family, "B", 16)
	pdf.CellFormat(tableW*0.55, 8, tr("INVOICE"), "", 0, "L", false, 0, "")
	pdf.SetFont(j.font.Family, "B", 10)
	pdf.CellFormat(tableW*0.45, 8, tr("#"+j.doc.InvoiceNo), "", 1, "R", false, 0, "")

	pdf.SetFont(j.font.Family, "", 9)
	pdf.CellFormat(tableW*0.55, 5, tr(j.doc.Company.Name), "", 0, "L", false, 0, "")
	pdf.CellFormat(tableW*0.45, 5, tr("Issue Date: "+pdfkit.FormatDisplayDate(j.doc.IssueDate)), "", 1, "R", false, 0, "")
	pdf.CellFormat(tableW*0.55, 5, tr(j.doc.Company.Address), "", 0, "L", false, 0, "")
	pdf.CellFormat(tableW*0.45, 5, tr("Due Date: "+pdfkit.FormatDisplayDate(j.doc.DueDate)), "", 1, "R", false, 0, "")
	pdf.Ln(5)

	// Bill-to block
	pdf.SetFont(j.font.Family, "B", 9)
	pdf.CellFormat(tableW, 5, "Bill To:", "", 1, "L", false, 0, "")
	pdf.SetFont(j.font.Family, "", 9)
	pdf.CellFormat(tableW, 5, tr(j.doc.Customer.Name), "", 1, "L", false, 0, "")
	if j.doc.Customer.Address != "" {
		pdf.MultiCell(tableW*0.6, 4.5, tr(j.doc.Customer.Address), "", "L", false)
	}
	if j.doc.Customer.Email != "" {
		pdf.CellFormat(tableW, 5, tr(j.doc.Customer.Email), "", 1, "L", false, 0, "")
	}
	pdf.Ln(4)

	// Line items header
	colW := [4]float64{tableW * 0.50, tableW * 0.12, tableW * 0.19, tableW * 0.19}
	drawItemsHeader := func() {
		pdf.SetFillColor(235, 238, 242)
		pdf.SetFont(j.font.Family, "B", 9)
		pdf.CellFormat(colW[0], 7, "Description", "1", 0, "L", true, 0, "")
		pdf.CellFormat(colW[1], 7, "Qty", "1", 0, "R", true, 0, "")
		pdf.CellFormat(colW[2], 7, "Unit Price ("+j.doc.Currency+")", "1", 0, "R", true, 0, "")
		pdf.CellFormat(colW[3], 7, "Amount ("+j.doc.Currency+")", "1", 1, "R", true, 0, "")
	}
	drawItemsHeader()

	subtotal := decimal.Zero
	const lineH = 4.5
	for _, item := range j.doc.Items {
		amount := item.Qty.Decimal.Mul(item.UnitPrice.Decimal)
		subtotal = subtotal.Add(amount)

		pdf.SetFont(j.font.Family, "", 9)
		lines := pdfkit.SplitWrapped(pdf, tr, isUTF8, item.Description, colW[0]-2)
		rowH := float64(len(lines))*lineH + 2
		if rowH < 6.5 {
			rowH = 6.5
		}
		if pdf.GetY()+rowH > pageH-marginB {
			pdf.AddPage()
			drawItemsHeader()
		}

		x0, yRow := marginL, pdf.GetY()
		pdf.Rect(x0, yRow, colW[0], rowH, "D")
		for li, line := range lines {
			pdf.SetXY(x0+1, yRow+1+float64(li)*lineH)
			pdf.CellFormat(colW[0]-2, lineH, line, "", 0, "L", false, 0, "")
		}
		pdf.SetXY(x0+colW[0], yRow)
		pdf.CellFormat(colW[1], rowH, item.Qty.Decimal.String(), "1", 0, "R", false, 0, "")
		pdf.CellFormat(colW[2], rowH, pdfkit.FormatDecimal(item.UnitPrice.Decimal), "1", 0, "R", false, 0, "")
		pdf.CellFormat(colW[3], rowH, pdfkit.FormatDecimal(amount), "1", 1, "R", false, 0, "")
	}

	// Totals block
	tax := subtotal.Mul(j.doc.TaxRate.Decimal).Div(decimal.NewFromInt(100))
	total := subtotal.Add(tax)
	if pdf.GetY()+24 > pageH-marginB {
		pdf.AddPage()
	}
	pdf.Ln(2)
	labelW := colW[0] + colW[1] + colW[2]
	pdf.SetFont(j.font.Family, "B", 9)
	pdf.CellFormat(labelW, 6.5, "Subtotal", "", 0, "R", false, 0, "")
	pdf.CellFormat(colW[3], 6.5, pdfkit.FormatDecimal(subtotal), "1", 1, "R", false, 0, "")
	if !j.doc.TaxRate.Decimal.IsZero() {
		pdf.CellFormat(labelW, 6.5, fmt.Sprintf("Tax (%s%%)", j.doc.TaxRate.Decimal.String()), "", 0, "R", false, 0, "")
		pdf.CellFormat(colW[3], 6.5, pdfkit.FormatDecimal(tax), "1", 1, "R", false, 0, "")
	}
	pdf.SetFillColor(235, 238, 242)
	pdf.CellFormat(labelW, 7, "Total ("+j.doc.Currency+")", "", 0, "R", false, 0, "")
	pdf.CellFormat(colW[3], 7, pdfkit.FormatDecimal(total), "1", 1, "R", true, 0, "")

	if strings.TrimSpace(j.doc.Notes) != "" {
		pdf.Ln(5)
		pdf.SetFont(j.font.Family, "I", 8.5)
		pdf.MultiCell(tableW, 4.5, tr("Notes: "+j.doc.Notes), "", "L", false)
	}

	return pdf.Output(w)
}
