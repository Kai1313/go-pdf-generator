package renderer

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// TableColumnSpec defines one column inside a declarative JSON table template.
type TableColumnSpec struct {
	Key      string  `json:"key"`
	Header   string  `json:"header"`
	WidthPct float64 `json:"width_pct"`
	Align    string  `json:"align"`
	Format   string  `json:"format"` // text, date, decimal, accounting
	Total    bool    `json:"total"`
}

// TableTemplateSpec defines a declarative table report loaded from TEMPLATES_DIR/*.json.
type TableTemplateSpec struct {
	Name        string            `json:"name"`
	Title       string            `json:"title"`
	Paper       string            `json:"paper"`
	Orientation string            `json:"orientation"`
	GroupBy     string            `json:"group_by"`
	GrandTotal  bool              `json:"grand_total"`
	Columns     []TableColumnSpec `json:"columns"`
}

// Validate checks a declarative JSON template at startup so broken configs fail fast.
func (s *TableTemplateSpec) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return fmt.Errorf("template name is required")
	}
	if strings.TrimSpace(s.Title) == "" {
		s.Title = s.Name
	}
	var err error
	if s.Paper, err = pdfkit.NormalizePaper(s.Paper); err != nil {
		return err
	}
	if s.Orientation, err = pdfkit.NormalizeOrientation(s.Orientation); err != nil {
		return err
	}
	if len(s.Columns) == 0 {
		return fmt.Errorf("template %q must define at least one column", s.Name)
	}
	totalPct := 0.0
	for i := range s.Columns {
		c := &s.Columns[i]
		c.Key = strings.TrimSpace(c.Key)
		c.Header = strings.TrimSpace(c.Header)
		if c.Key == "" || c.Header == "" || c.WidthPct <= 0 {
			return fmt.Errorf("template %q column %d requires key, header, and positive width_pct", s.Name, i)
		}
		totalPct += c.WidthPct

		switch strings.ToUpper(strings.TrimSpace(c.Align)) {
		case "", "L":
			c.Align = "L"
		case "C":
			c.Align = "C"
		case "R":
			c.Align = "R"
		default:
			return fmt.Errorf("template %q column %q invalid align %q", s.Name, c.Key, c.Align)
		}

		switch strings.ToLower(strings.TrimSpace(c.Format)) {
		case "", "text":
			c.Format = "text"
		case "date", "decimal", "accounting":
			c.Format = strings.ToLower(strings.TrimSpace(c.Format))
		default:
			return fmt.Errorf("template %q column %q invalid format %q", s.Name, c.Key, c.Format)
		}
	}
	if totalPct <= 0 {
		return fmt.Errorf("template %q total width_pct must be positive", s.Name)
	}
	return nil
}

// LoadJSONDir reads and validates all *.json table templates from dir.
// If dir does not exist, it returns nil so the service can still boot with compiled templates only.
func (r *Registry) LoadJSONDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read templates dir %q: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		fullPath := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return fmt.Errorf("read template %q: %w", fullPath, err)
		}
		var spec TableTemplateSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return fmt.Errorf("parse template %q: %w", fullPath, err)
		}
		if err := spec.Validate(); err != nil {
			return fmt.Errorf("invalid template %q: %w", fullPath, err)
		}
		if _, exists := r.entries[spec.Name]; exists {
			return fmt.Errorf("duplicate template name %q in %q", spec.Name, fullPath)
		}
		captured := spec
		r.RegisterStream(captured.Name, "json", func() model.TemplateJob {
			return NewJSONTableJob(captured, pdfkit.FontConfig{Family: "Helvetica"})
		})
	}
	return nil
}

// JSONTableJob renders a declarative TableTemplateSpec using O(1) row streaming.
type JSONTableJob struct {
	spec model.ReportMeta
	tmpl TableTemplateSpec
	font pdfkit.FontConfig
	pdf  *fpdf.Fpdf
	tr   func(string) string

	colW        []float64
	tableW      float64
	fontPt      float64
	lineH       float64
	minH        float64
	hasStarted  bool
	curGroup    string
	groupTotals []decimal.Decimal
	grandTotals []decimal.Decimal
}

// NewJSONTableJob constructs a streaming job for a declarative JSON table template.
func NewJSONTableJob(tmpl TableTemplateSpec, font pdfkit.FontConfig) *JSONTableJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &JSONTableJob{
		tmpl:        tmpl,
		font:        font,
		groupTotals: make([]decimal.Decimal, len(tmpl.Columns)),
		grandTotals: make([]decimal.Decimal, len(tmpl.Columns)),
	}
}

// InitMeta parses optional runtime overrides (title, paper, orientation, disposition, logo, period).
func (j *JSONTableJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.spec); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if strings.TrimSpace(j.spec.ReportTitle) == "" {
		j.spec.ReportTitle = j.tmpl.Title
	}
	if strings.TrimSpace(j.spec.Paper) == "" {
		j.spec.Paper = j.tmpl.Paper
	}
	if strings.TrimSpace(j.spec.Orientation) == "" {
		j.spec.Orientation = j.tmpl.Orientation
	}
	if err := j.spec.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}

	const marginL, marginT, marginR, marginB = 10.0, 10.0, 10.0, 12.0
	pdf, tr, err := pdfkit.NewPDF(j.spec.Orientation, j.spec.Paper, marginL, marginT, marginR, marginB, j.font)
	if err != nil {
		return err
	}
	j.pdf = pdf
	j.tr = tr

	pageW, _ := pdf.GetPageSize()
	j.tableW = pageW - marginL - marginR

	totalPct := 0.0
	for _, c := range j.tmpl.Columns {
		totalPct += c.WidthPct
	}
	j.colW = make([]float64, len(j.tmpl.Columns))
	for i, c := range j.tmpl.Columns {
		j.colW[i] = j.tableW * (c.WidthPct / totalPct)
	}
	if j.tableW >= 300 {
		j.fontPt, j.lineH, j.minH = 8.0, 4.2, 6.0
	} else {
		j.fontPt, j.lineH, j.minH = 7.2, 3.8, 5.4
	}

	pdf.SetHeaderFunc(func() {
		j.drawPageHeader()
	})
	pdf.SetFooterFunc(func() {
		left := ""
		if strings.TrimSpace(j.spec.PrintedBy) != "" {
			left = "Printed by: " + j.spec.PrintedBy
		}
		pdfkit.DrawPageNumberFooter(pdf, j.tr, j.font.Family, 7.0, j.tableW, left)
	})

	pdf.AddPage()
	if strings.TrimSpace(j.spec.Logo) != "" {
		y0 := pdf.GetY()
		if h, err := pdfkit.DrawLogo(pdf, j.spec.Logo, marginL, 8.0, 32.0, 11.0); err != nil {
			return fmt.Errorf("%w: invalid logo: %v", model.ErrInvalidPayload, err)
		} else if h > 0 && y0 < 8.0+h {
			pdf.SetY(8.0 + h + 2)
		}
	}
	return pdf.Error()
}

// DecodeRow decodes one generic JSON object row preserving exact decimal precision.
func (j *JSONTableJob) DecodeRow(dec *json.Decoder) error {
	row := make(map[string]json.RawMessage)
	if err := dec.Decode(&row); err != nil {
		return err
	}
	return j.onRow(row)
}

// Filename returns the sanitized Content-Disposition filename.
func (j *JSONTableJob) Filename() string {
	return pdfkit.SafePDFFilename(j.spec.OutputFilename, j.spec.Filename, j.tmpl.Name+".pdf")
}

// Disposition returns "inline" or "attachment".
func (j *JSONTableJob) Disposition() string {
	if j.spec.Disposition == "inline" {
		return "inline"
	}
	return "attachment"
}

// RenderTo flushes remaining totals and streams the PDF to w.
func (j *JSONTableJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.hasStarted {
		if j.tmpl.GroupBy != "" {
			j.drawSummaryRow("Subtotal "+j.curGroup, j.groupTotals, 245, 247, 250)
		}
		if j.tmpl.GrandTotal {
			j.drawSummaryRow("GRAND TOTAL", j.grandTotals, 224, 230, 238)
		}
	} else {
		j.pdf.SetFont(j.font.Family, "I", 8.5)
		j.pdf.CellFormat(j.tableW, 8, "No rows provided.", "1", 1, "C", false, 0, "")
	}
	return j.pdf.Output(w)
}

func (j *JSONTableJob) onRow(row map[string]json.RawMessage) error {
	if j.tmpl.GroupBy != "" {
		grp := rawToString(row[j.tmpl.GroupBy])
		if !j.hasStarted {
			j.hasStarted = true
			j.curGroup = grp
			j.drawGroupHeading(grp)
		} else if grp != j.curGroup {
			j.drawSummaryRow("Subtotal "+j.curGroup, j.groupTotals, 245, 247, 250)
			for i := range j.groupTotals {
				j.groupTotals[i] = decimal.Zero
			}
			j.curGroup = grp
			j.drawGroupHeading(grp)
		}
	} else {
		j.hasStarted = true
	}

	vals := make([]string, len(j.tmpl.Columns))
	for i, col := range j.tmpl.Columns {
		rawVal := row[col.Key]
		switch col.Format {
		case "decimal", "accounting":
			d, err := rawToDecimal(rawVal)
			if err != nil {
				return fmt.Errorf("%w: column %q: %v", model.ErrInvalidPayload, col.Key, err)
			}
			if col.Total {
				j.groupTotals[i] = j.groupTotals[i].Add(d)
				j.grandTotals[i] = j.grandTotals[i].Add(d)
			}
			if col.Format == "accounting" {
				vals[i] = pdfkit.FormatAccounting(d)
			} else {
				vals[i] = pdfkit.FormatDecimal(d)
			}
		case "date":
			vals[i] = pdfkit.FormatDisplayDate(rawToString(rawVal))
		default:
			vals[i] = rawToString(rawVal)
		}
	}

	j.pdf.SetFont(j.font.Family, "", j.fontPt)
	isUTF8 := j.font.UTF8FontPath != ""
	cellLines := make([][]string, len(vals))
	maxLines := 1
	for i, v := range vals {
		lines := pdfkit.SplitWrapped(j.pdf, j.tr, isUTF8, v, j.colW[i]-2)
		cellLines[i] = lines
		if len(lines) > maxLines {
			maxLines = len(lines)
		}
	}

	rowH := float64(maxLines)*j.lineH + 1.6
	if rowH < j.minH {
		rowH = j.minH
	}
	j.ensureSpace(rowH)

	x0, y0 := 10.0, j.pdf.GetY()
	curX := x0
	for i, col := range j.tmpl.Columns {
		w := j.colW[i]
		lines := cellLines[i]
		if len(lines) == 1 {
			j.pdf.SetXY(curX, y0)
			j.pdf.CellFormat(w, rowH, lines[0], "1", 0, col.Align, false, 0, "")
		} else {
			j.pdf.Rect(curX, y0, w, rowH, "D")
			for li, line := range lines {
				j.pdf.SetXY(curX+1, y0+0.8+float64(li)*j.lineH)
				j.pdf.CellFormat(w-2, j.lineH, line, "", 0, col.Align, false, 0, "")
			}
		}
		curX += w
	}
	j.pdf.SetXY(x0, y0+rowH)
	return j.pdf.Error()
}

func (j *JSONTableJob) drawPageHeader() {
	j.pdf.SetFont(j.font.Family, "B", 11)
	titleW := j.tableW * 0.65
	j.pdf.CellFormat(titleW, 6, j.tr(j.spec.ReportTitle), "", 0, "L", false, 0, "")
	j.pdf.SetFont(j.font.Family, "", 8.5)
	period := ""
	if j.spec.SDate != "" || j.spec.Date != "" {
		period = fmt.Sprintf("Period: %s to %s", pdfkit.FormatDisplayDate(j.spec.SDate), pdfkit.FormatDisplayDate(j.spec.Date))
	}
	j.pdf.CellFormat(j.tableW-titleW, 6, j.tr(period), "", 1, "R", false, 0, "")
	j.pdf.Ln(1.5)

	j.pdf.SetFillColor(235, 238, 242)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	for i, col := range j.tmpl.Columns {
		ln := 0
		if i == len(j.tmpl.Columns)-1 {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[i], 6, j.tr(col.Header), "1", ln, col.Align, true, 0, "")
	}
}

func (j *JSONTableJob) drawGroupHeading(group string) {
	j.ensureSpace(j.minH * 2)
	j.pdf.SetFillColor(224, 230, 238)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)
	j.pdf.CellFormat(j.tableW, j.minH, j.tr(group), "1", 1, "L", true, 0, "")
}

func (j *JSONTableJob) drawSummaryRow(label string, totals []decimal.Decimal, r, g, b int) {
	j.ensureSpace(j.minH)
	j.pdf.SetFillColor(r, g, b)
	j.pdf.SetFont(j.font.Family, "B", j.fontPt)

	firstTotal := -1
	for i, col := range j.tmpl.Columns {
		if col.Total {
			firstTotal = i
			break
		}
	}
	if firstTotal < 0 {
		j.pdf.CellFormat(j.tableW, j.minH, j.tr(label), "1", 1, "L", true, 0, "")
		return
	}

	if firstTotal > 0 {
		spanW := 0.0
		for i := 0; i < firstTotal; i++ {
			spanW += j.colW[i]
		}
		j.pdf.CellFormat(spanW, j.minH, j.tr(label), "1", 0, "R", true, 0, "")
	}
	for i := firstTotal; i < len(j.tmpl.Columns); i++ {
		col := j.tmpl.Columns[i]
		txt := ""
		if col.Total {
			if col.Format == "accounting" {
				txt = pdfkit.FormatAccounting(totals[i])
			} else {
				txt = pdfkit.FormatDecimal(totals[i])
			}
		}
		ln := 0
		if i == len(j.tmpl.Columns)-1 {
			ln = 1
		}
		j.pdf.CellFormat(j.colW[i], j.minH, txt, "1", ln, col.Align, true, 0, "")
	}
}

func (j *JSONTableJob) ensureSpace(h float64) {
	_, pageH := j.pdf.GetPageSize()
	_, _, _, bottom := j.pdf.GetMargins()
	if j.pdf.GetY()+h > pageH-bottom {
		j.pdf.AddPage()
	}
}

func rawToString(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s
		}
	}
	return trimmed
}

func rawToDecimal(raw json.RawMessage) (decimal.Decimal, error) {
	var fd model.FlexDecimal
	if len(raw) == 0 {
		return decimal.Zero, nil
	}
	if err := json.Unmarshal(raw, &fd); err != nil {
		return decimal.Zero, err
	}
	return fd.Decimal, nil
}
