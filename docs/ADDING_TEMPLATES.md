# Adding New Report Templates

`go-pdf-generator` supports three ways to add a new report template. Choose the simplest option that fits your layout.

---

## Option 1: Declarative JSON Table Template (Zero Go Code)

Drop a `*.json` file into `TEMPLATES_DIR` (default `./templates`) and restart the service. Example `department_ledger.json`:

```json
{
  "name": "department_ledger",
  "title": "Department Ledger",
  "paper": "A4",
  "orientation": "landscape",
  "group_by": "department",
  "grand_total": true,
  "columns": [
    { "key": "date", "header": "Date", "width_pct": 14, "align": "C", "format": "date" },
    { "key": "department", "header": "Department", "width_pct": 18, "align": "L", "format": "text" },
    { "key": "description", "header": "Description", "width_pct": 38, "align": "L", "format": "text" },
    { "key": "debit", "header": "Debit", "width_pct": 15, "align": "R", "format": "decimal", "total": true },
    { "key": "credit", "header": "Credit", "width_pct": 15, "align": "R", "format": "accounting", "total": true }
  ]
}
```

Supported fields:
- `name` (required, unique): template identifier for `"template"` or `/api/v1/reports/{template}`
- `title`: default report title (overridable via `report_title` in request)
- `paper`: `"A4"` (default), `"A3"` or `"A1"`
- `orientation`: `"landscape"` (default) or `"portrait"`
- `group_by`: optional row key for single-level section headings and subtotals
- `grand_total`: `true` / `false`
- `columns[]`:
  - `key`: JSON field name in each row
  - `header`: column title
  - `width_pct`: positive relative width (normalized to 100% of table width)
  - `align`: `"L"`, `"C"`, or `"R"`
  - `format`: `"text"`, `"date"`, `"decimal"`, or `"accounting"`
  - `total`: `true` to sum into group subtotals and grand total (for `decimal`/`accounting` columns)

---

## Option 2: Compiled Streaming Template (`model.TemplateJob`)

Use this when a bulk report (50k+ rows) needs custom multi-row headers, running balances, or multi-level grouping in O(1) JSON RAM (see [subsidiary_ledger.go](../internal/renderer/subsidiary_ledger.go)).

1. Create `internal/renderer/my_report.go` implementing `model.TemplateJob`:
   - `InitMeta(raw json.RawMessage) error`
   - `DecodeRow(dec *json.Decoder) error`
   - `Filename() string`
   - `Disposition() string`
   - `RenderTo(w io.Writer) error`
2. Reuse [internal/pdfkit](../internal/pdfkit/pdfkit.go) helpers (`NewPDF`, `SplitWrapped`, `DrawLogo`, `DrawPageNumberFooter`, `FormatDecimal`, `FormatAccounting`, `FormatDisplayDate`).
3. Register in [registry.go](../internal/renderer/registry.go) via `r.RegisterStream("my_report", "compiled", ...)`.

---

## Option 3: Compiled Document Template (`model.DocumentJob`)

Use this for structured multi-section PDFs (invoices, POs, receipts, statements) with nested objects and multiple arrays (see [invoice.go](../internal/renderer/invoice.go)).

1. Create `internal/renderer/my_doc.go` implementing `model.DocumentJob`:
   - `InitDocument(raw json.RawMessage) error`
   - `Filename() string`
   - `Disposition() string`
   - `RenderTo(w io.Writer) error`
2. Register in [registry.go](../internal/renderer/registry.go) via `r.RegisterDocument("my_doc", "compiled", ...)`.
