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

// CNDNRow is one line of the CNDN API.
type CNDNRow struct {
	CndnID        model.FlexString  `json:"cndn_id"`
	CndnDate      string            `json:"cndn_date"`
	NmAcc6        string            `json:"nm_acc6"`
	Notes         string            `json:"notes"`
	TransactionID model.FlexString  `json:"transaction_id"`
	SubTotal      model.FlexDecimal `json:"sub_total"`
}

// CNDNJob renders the CNDN report.
type CNDNJob struct {
	biayaTable
	fontCfg  pdfkit.FontConfig
	meta     model.ReportMeta
	rows     int
	subTotal decimal.Decimal
}

// NewCNDNJob creates the CNDN report. The blade prints Notes twice (Description and Notes) and
// used an undefined row number; the number here is a running counter.
func NewCNDNJob(font pdfkit.FontConfig) *CNDNJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &CNDNJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *CNDNJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	ratios := []float64{0.04, 0.13, 0.08, 0.17, 0.20, 0.12, 0.14, 0.12}
	header := []string{"No", "CNDN ID", "Date", "COA6", "Description", "Transaction", "Notes", "Sub Total"}
	if err := j.biayaTable.setup(j.meta, j.fontCfg, ratios, 0, header, nil); err != nil {
		return err
	}
	j.numCols = []bool{false, false, false, false, false, false, false, true}
	return nil
}

func (j *CNDNJob) start() {
	if j.started {
		return
	}
	j.started = true
	j.pdf.AddPage()
	j.pdf.SetFont(j.font.Family, "B", 12)
	j.pdf.CellFormat(j.tableW(), 6, j.tr("CNDN"), "", 1, "C", false, 0, "")
	j.pdf.Ln(2.5)
	j.drawRow(j.header, "B", true)
}

// DecodeRow draws one row.
func (j *CNDNJob) DecodeRow(dec *json.Decoder) error {
	j.start()
	j.rows++
	var r CNDNRow
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.subTotal = j.subTotal.Add(r.SubTotal.Decimal)
	j.drawRow([]string{
		fmt.Sprint(j.rows), string(r.CndnID), pdfkit.FormatDate(r.CndnDate, "02-01-2006"), r.NmAcc6, r.Notes,
		string(r.TransactionID), r.Notes, eu(r.SubTotal),
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *CNDNJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "cndn.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *CNDNJob) Disposition() string { return biayaDisposition(j.meta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *CNDNJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	j.start()
	if j.rows == 0 {
		j.pdf.Ln(1)
		j.pdf.SetFont(j.font.Family, "", biayaFontPt+1)
		j.pdf.CellFormat(j.tableW(), 5, j.tr("Data tidak ditemukan"), "", 1, "C", false, 0, "")
		return j.pdf.Output(w)
	}
	j.drawSpanRow(7, 1, []string{"Total", pdfkit.FormatDecimalEU(j.subTotal)}, "B")
	return j.pdf.Output(w)
}
