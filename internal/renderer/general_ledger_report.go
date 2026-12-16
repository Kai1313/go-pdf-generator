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

// GeneralLedgerMeta carries the period. month_name is separate because the API body already has a numeric "month".
type GeneralLedgerMeta struct {
	model.ReportMeta
	MonthName model.FlexString `json:"month_name"`
	Year      model.FlexString `json:"year"`
}

// GeneralLedgerRow is one account line from sp_rpt_a_generalledger.
type GeneralLedgerRow struct {
	NoTransaction  model.FlexString  `json:"no_transaction"`
	NmAcc          string            `json:"nm_acc"`
	InitialBalance model.FlexDecimal `json:"InitialBalance"`
	Debet          model.FlexDecimal `json:"debet"`
	Credit         model.FlexDecimal `json:"credit"`
}

// GeneralLedgerJob streams the General Ledger rows straight into the table.
type GeneralLedgerJob struct {
	biayaTable
	fontCfg pdfkit.FontConfig
	meta    GeneralLedgerMeta
	rows    int
	initial decimal.Decimal
	debet   decimal.Decimal
	credit  decimal.Decimal
}

// NewGeneralLedgerJob creates a fresh renderer job.
func NewGeneralLedgerJob(font pdfkit.FontConfig) *GeneralLedgerJob {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	return &GeneralLedgerJob{fontCfg: font}
}

// InitMeta decodes meta and prepares the PDF.
func (j *GeneralLedgerJob) InitMeta(raw json.RawMessage) error {
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &j.meta); err != nil {
			return fmt.Errorf("%w: decode meta: %v", model.ErrInvalidPayload, err)
		}
	}
	if err := j.meta.NormalizeCommon(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidPayload, err)
	}
	return j.biayaTable.setup(j.meta.ReportMeta, j.fontCfg,
		[]float64{0.17, 0.25, 0.145, 0.145, 0.145, 0.145}, 2,
		[]string{"Account ID", "Account Name", "Initial Balance", "Debet", "Credit", "End Balance"},
		[]string{
			"GENERAL LEDGER REPORT",
			fmt.Sprintf("Period : %s %s", j.meta.MonthName, j.meta.Year),
		})
}

// DecodeRow draws one account row and adds it to the totals.
func (j *GeneralLedgerJob) DecodeRow(dec *json.Decoder) error {
	var row GeneralLedgerRow
	if err := dec.Decode(&row); err != nil {
		return fmt.Errorf("%w: decode data row: %v", model.ErrInvalidPayload, err)
	}
	j.start()
	j.rows++
	end := row.InitialBalance.Decimal.Add(row.Debet.Decimal).Sub(row.Credit.Decimal)
	j.initial = j.initial.Add(row.InitialBalance.Decimal)
	j.debet = j.debet.Add(row.Debet.Decimal)
	j.credit = j.credit.Add(row.Credit.Decimal)
	j.drawRow([]string{
		string(row.NoTransaction), row.NmAcc,
		pdfkit.FormatAccounting(row.InitialBalance.Decimal),
		pdfkit.FormatAccounting(row.Debet.Decimal),
		pdfkit.FormatAccounting(row.Credit.Decimal),
		pdfkit.FormatAccounting(end),
	}, "", false)
	return j.pdf.Error()
}

// Filename returns the sanitized Content-Disposition filename.
func (j *GeneralLedgerJob) Filename() string {
	return pdfkit.SafePDFFilename(j.meta.OutputFilename, j.meta.Filename, "general-ledger.pdf")
}

// Disposition returns "inline" or "attachment".
func (j *GeneralLedgerJob) Disposition() string { return biayaDisposition(j.meta.ReportMeta) }

// RenderTo draws the total row (or the empty message) and writes the PDF.
func (j *GeneralLedgerJob) RenderTo(w io.Writer) error {
	if j.pdf == nil {
		return fmt.Errorf("pdf not initialized")
	}
	if j.rows == 0 {
		j.drawEmpty()
		return j.pdf.Output(w)
	}
	end := j.initial.Add(j.debet).Sub(j.credit)
	j.drawRow([]string{
		"", "Total",
		pdfkit.FormatAccounting(j.initial),
		pdfkit.FormatAccounting(j.debet),
		pdfkit.FormatAccounting(j.credit),
		pdfkit.FormatAccounting(end),
	}, "B", false)
	return j.pdf.Output(w)
}
