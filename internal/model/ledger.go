package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// FlexDecimal accepts JSON numbers, numeric strings, empty strings, or null (treated as 0).
type FlexDecimal struct {
	decimal.Decimal
}

// UnmarshalJSON decodes a numeric JSON value into FlexDecimal.
func (d *FlexDecimal) UnmarshalJSON(b []byte) error {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte(`""`)) {
		d.Decimal = decimal.Zero
		return nil
	}
	return d.Decimal.UnmarshalJSON(trimmed)
}

// FlexString accepts JSON strings, numbers, or null as a string.
type FlexString string

// UnmarshalJSON decodes a string, number, or null into FlexString.
func (s *FlexString) UnmarshalJSON(b []byte) error {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err != nil {
			return err
		}
		*s = FlexString(str)
		return nil
	}
	*s = FlexString(trimmed)
	return nil
}

// ReportMeta contains header, filter, paper, and logo options for stream templates.
type ReportMeta struct {
	ReportTitle    string   `json:"report_title"`
	SDate          string   `json:"sDate"`
	Date           string   `json:"date"`
	PeriodStart    string   `json:"period_start"`
	PeriodEnd      string   `json:"period_end"`
	CountAcc       int      `json:"countAcc"`
	NameAcc        []string `json:"nameAcc"`
	Slip           string   `json:"slip"`
	Paper          string   `json:"paper"`
	Orientation    string   `json:"orientation"`
	Logo           string   `json:"logo"`
	PrintedBy      string   `json:"printed_by"`
	Disposition    string   `json:"disposition"`
	OutputFilename string   `json:"output_filename"`
	Filename       string   `json:"filename"`
}

// NormalizeCommon applies shared paper, orientation, and disposition defaults without requiring dates.
func (m *ReportMeta) NormalizeCommon() error {
	if strings.TrimSpace(m.SDate) == "" {
		m.SDate = m.PeriodStart
	}
	if strings.TrimSpace(m.Date) == "" {
		m.Date = m.PeriodEnd
	}
	var err error
	if m.Paper, err = pdfkit.NormalizePaper(m.Paper); err != nil {
		return err
	}
	if m.Orientation, err = pdfkit.NormalizeOrientation(m.Orientation); err != nil {
		return err
	}
	if m.Disposition, err = pdfkit.NormalizeDisposition(m.Disposition); err != nil {
		return err
	}
	return nil
}

// NormalizeAndValidate applies defaults and requires period dates for Subsidiary Ledger Report MU.
func (m *ReportMeta) NormalizeAndValidate() error {
	if err := m.NormalizeCommon(); err != nil {
		return err
	}
	if strings.TrimSpace(m.SDate) == "" {
		return fmt.Errorf("missing required meta field: sDate (or period_start)")
	}
	if strings.TrimSpace(m.Date) == "" {
		return fmt.Errorf("missing required meta field: date (or period_end)")
	}
	if strings.TrimSpace(m.ReportTitle) == "" {
		m.ReportTitle = "Subsidiary Ledger Report MU"
	}
	return nil
}

// LedgerRow represents one row from the Subsidiary Ledger Report MU payload.
type LedgerRow struct {
	Indexs               FlexString  `json:"indexs"`
	NmAcc                string      `json:"nm_acc"`
	JournalDate          string      `json:"journal_date"`
	JournalID            FlexString  `json:"journal_id"`
	Description          string      `json:"Description"`
	Notes                string      `json:"Notes"`
	Notes2               string      `json:"Notes2"`
	TransactionID        FlexString  `json:"transaction_id"`
	JournalTransactionID FlexString  `json:"journalTransactionID"`
	Debet                FlexDecimal `json:"debet"`
	Credit               FlexDecimal `json:"credit"`
	DebetMu              FlexDecimal `json:"debet_mu"`
	CreditMu             FlexDecimal `json:"credit_mu"`
	CurrencyID           string      `json:"currency_id"`
	CurrencyName         string      `json:"currency_name"`
	Rate                 FlexDecimal `json:"rate"`
	NoAcc4               FlexString  `json:"no_acc4"`
	BalanceCurrency      FlexDecimal `json:"balance_currency"`
	Balance              FlexDecimal `json:"balance"`
}
