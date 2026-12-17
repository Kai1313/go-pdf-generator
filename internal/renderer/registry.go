package renderer

import (
	"fmt"
	"sort"

	"github.com/Kai1313/go-pdf-generator/internal/model"
	"github.com/Kai1313/go-pdf-generator/internal/pdfkit"
)

// TemplateInfo describes a registered template returned by GET /api/v1/templates.
type TemplateInfo struct {
	Name   string             `json:"name"`
	Mode   model.TemplateMode `json:"mode"`
	Source string             `json:"source"`
}

type registryEntry struct {
	info    TemplateInfo
	factory func() model.TemplateSpec
}

// Registry maps template names to compiled or declarative PDF job constructors.
type Registry struct {
	entries map[string]registryEntry
}

// NewDefaultRegistry creates a Registry with built-in compiled templates and loads any
// declarative *.json table templates found in templatesDir.
func NewDefaultRegistry(templatesDir string) (*Registry, error) {
	r := &Registry{entries: make(map[string]registryEntry)}
	r.RegisterStream("subsidiary_ledger_mu", "compiled", func() model.TemplateJob {
		return NewSubsidiaryLedgerJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("subsidiary_ledger", "compiled", func() model.TemplateJob {
		return NewSubsidiaryLedgerDefaultJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("journal_memorial", "compiled", func() model.TemplateJob {
		return NewJournalMemorialJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("gl_ppn_vs_transaction", "compiled", func() model.TemplateJob {
		return NewGLPPNVsTransactionJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("pav_outstanding_detail", "compiled", func() model.TemplateJob {
		return NewPAVOutstandingDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("pav_outstanding_summary", "compiled", func() model.TemplateJob {
		return NewPAVOutstandingSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("sales_report_detail", "compiled", func() model.TemplateJob {
		return NewSalesReportDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("sales_report_summary", "compiled", func() model.TemplateJob {
		return NewSalesReportSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("slip_report", "compiled", func() model.TemplateJob {
		return NewSlipReportJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("slip_cash_report", "compiled", func() model.TemplateJob {
		return NewSlipCashReportJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("slip_bank_report", "compiled", func() model.TemplateJob {
		return NewSlipBankReportJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("trial_balance_summary", "compiled", func() model.TemplateJob {
		return NewTrialBalanceSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("trial_balance_detail", "compiled", func() model.TemplateJob {
		return NewTrialBalanceDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("trial_profit_loss_summary", "compiled", func() model.TemplateJob {
		return NewTrialProfitLossSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("trial_profit_loss_detail", "compiled", func() model.TemplateJob {
		return NewTrialProfitLossDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("profit_loss_summary", "compiled", func() model.TemplateJob {
		return NewProfitLossSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("profit_loss_detail", "compiled", func() model.TemplateJob {
		return NewProfitLossDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_balance_summary", "compiled", func() model.TemplateJob {
		return NewAnnualBalanceSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_balance_detail", "compiled", func() model.TemplateJob {
		return NewAnnualBalanceDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_profit_loss_summary", "compiled", func() model.TemplateJob {
		return NewAnnualProfitLossSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_profit_loss_detail", "compiled", func() model.TemplateJob {
		return NewAnnualProfitLossDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("custom_profit_loss_summary", "compiled", func() model.TemplateJob {
		return NewCustomProfitLossSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("custom_profit_loss_detail", "compiled", func() model.TemplateJob {
		return NewCustomProfitLossDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("biaya_tahunan", "compiled", func() model.TemplateJob {
		return NewBiayaTahunanJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("biaya_bulanan", "compiled", func() model.TemplateJob {
		return NewBiayaBulananJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("general_ledger", "compiled", func() model.TemplateJob {
		return NewGeneralLedgerJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("customer_top_up_summary", "compiled", func() model.TemplateJob {
		return NewCustomerTopUpSummaryJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("customer_top_up_detail", "compiled", func() model.TemplateJob {
		return NewCustomerTopUpDetailJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("deposit_outstanding", "compiled", func() model.TemplateJob {
		return NewDepositOutstandingJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("dp_outstanding", "compiled", func() model.TemplateJob {
		return NewDPOutstandingJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("cndn", "compiled", func() model.TemplateJob {
		return NewCNDNJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("tax_number", "compiled", func() model.TemplateJob {
		return NewTaxNumberJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("shipment_outstanding", "compiled", func() model.TemplateJob {
		return NewShipmentOutstandingJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("payment_pembayaran", "compiled", func() model.TemplateJob {
		return NewPaymentJob(pdfkit.FontConfig{Family: "Helvetica"}, paymentSpecs["payment_pembayaran"])
	})
	r.RegisterStream("payment_penjualan", "compiled", func() model.TemplateJob {
		return NewPaymentJob(pdfkit.FontConfig{Family: "Helvetica"}, paymentSpecs["payment_penjualan"])
	})
	r.RegisterStream("payment_retur_penjualan", "compiled", func() model.TemplateJob {
		return NewPaymentJob(pdfkit.FontConfig{Family: "Helvetica"}, paymentSpecs["payment_retur_penjualan"])
	})
	r.RegisterStream("payment_uang_muka_dc", "compiled", func() model.TemplateJob {
		return NewPaymentJob(pdfkit.FontConfig{Family: "Helvetica"}, paymentSpecs["payment_uang_muka_dc"])
	})
	r.RegisterStream("annual_cogs", "compiled", func() model.TemplateJob {
		return NewAnnualCogsJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_bs", "compiled", func() model.TemplateJob {
		return NewAnnualBSJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("annual_bs_retur", "compiled", func() model.TemplateJob {
		return NewAnnualBSReturJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("omzet", "compiled", func() model.TemplateJob {
		return NewOmzetJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterDocument("material_packaging", "compiled", func() model.DocumentJob {
		return NewMaterialPackagingJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	r.RegisterStream("budgeting", "compiled", func() model.TemplateJob {
		return NewBudgetingJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	for name, ctor := range map[string]func(pdfkit.FontConfig) *BalanceReportJob{
		"balance_summary_vertical":           NewBalanceSummaryVerticalJob,
		"balance_summary_horizontal":         NewBalanceSummaryHorizontalJob,
		"balance_detail_vertical":            NewBalanceDetailVerticalJob,
		"balance_detail_horizontal":          NewBalanceDetailHorizontalJob,
		"initial_balance_summary_vertical":   NewInitialBalanceSummaryVerticalJob,
		"initial_balance_summary_horizontal": NewInitialBalanceSummaryHorizontalJob,
		"initial_balance_detail_vertical":    NewInitialBalanceDetailVerticalJob,
		"initial_balance_detail_horizontal":  NewInitialBalanceDetailHorizontalJob,
	} {
		r.RegisterStream(name, "compiled", func() model.TemplateJob {
			return ctor(pdfkit.FontConfig{Family: "Helvetica"})
		})
	}
	r.RegisterDocument("invoice", "compiled", func() model.DocumentJob {
		return NewInvoiceJob(pdfkit.FontConfig{Family: "Helvetica"})
	})
	if templatesDir != "" {
		if err := r.LoadJSONDir(templatesDir); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// RegisterStream registers a streaming row-based template.
func (r *Registry) RegisterStream(name, source string, factory func() model.TemplateJob) {
	r.entries[name] = registryEntry{
		info: TemplateInfo{Name: name, Mode: model.ModeStream, Source: source},
		factory: func() model.TemplateSpec {
			return model.TemplateSpec{Mode: model.ModeStream, Stream: factory()}
		},
	}
}

// RegisterDocument registers a structured multi-section document template.
func (r *Registry) RegisterDocument(name, source string, factory func() model.DocumentJob) {
	r.entries[name] = registryEntry{
		info: TemplateInfo{Name: name, Mode: model.ModeDocument, Source: source},
		factory: func() model.TemplateSpec {
			return model.TemplateSpec{Mode: model.ModeDocument, Doc: factory()}
		},
	}
}

// Open constructs a new TemplateSpec for the requested template name.
func (r *Registry) Open(name string) (model.TemplateSpec, error) {
	entry, ok := r.entries[name]
	if !ok {
		return model.TemplateSpec{}, fmt.Errorf("%w: unknown template %q", model.ErrInvalidPayload, name)
	}
	return entry.factory(), nil
}

// List returns metadata for all registered templates sorted by name.
func (r *Registry) List() []TemplateInfo {
	out := make([]TemplateInfo, 0, len(r.entries))
	for _, entry := range r.entries {
		out = append(out, entry.info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}
