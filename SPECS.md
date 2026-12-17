# SPEC.md — go-pdf-generator (Native Go PDF Sidecar)

## 1. Overview
`go-pdf-generator` is a stateless, high-performance native Go PDF rendering sidecar (no Chromium, no HTML DOM). Callers send JSON payloads (optionally Gzip-compressed), select a template by name (in JSON or URL), and receive a streamed PDF binary.

It serves as a starter engine supporting three template paths:
1. **Declarative JSON Table Templates** (`TEMPLATES_DIR/*.json`): zero-code tabular reports with column formatting, single-level `group_by` subtotals, and optional `grand_total`.
2. **Compiled Streaming Templates (`TemplateJob`)**: O(1)-RAM streaming Go renderers for high-volume (50k+ row) complex reports (e.g., `subsidiary_ledger_mu`).
3. **Compiled Document Templates (`DocumentJob`)**: structured multi-section Go renderers for nested payloads such as invoices, POs, or financial statements (starter: `invoice`).

* **Out of Scope:** Direct database connections, async job queues, and client-specific ERP glue code.

---

## 2. Architecture & Data Flow

```text
[Any Caller / Service]
   │ GET  /api/v1/templates
   │ POST /api/v1/reports  (or POST /api/v1/reports/{template})
   │ Headers: X-API-Key, Content-Type: application/json, Content-Encoding: gzip (optional)
   ▼
[go-pdf-generator (Go)]
   │ 1. RequestLogger & Panic Recovery (500 JSON + slog stack trace)
   │ 2. Authenticate (X-API-Key) & acquire semaphore slot (MAX_CONCURRENT_JOBS)
   │ 3. Decompress gzip (if set) & enforce MAX_BODY_MB limit
   │ 4. Resolve template from Registry (compiled stream, compiled document, or JSON table)
   │ 5. Stream-parse rows in O(1) RAM (spools to TMP_DIR if out-of-order) or decode document
   │ ◀── 6. Stream application/pdf Binary
   ▼
[Caller / Service]
```

---

## 3. Tech Stack
* **Language:** Go 1.22+ (module: `github.com/Kai1313/go-pdf-generator`)
* **HTTP Server:** Go standard library `net/http` (native streaming & gzip)
* **PDF Engine:** `github.com/go-pdf/fpdf` + shared `internal/pdfkit` helpers
* **Financial Math:** `github.com/shopspring/decimal` (strict fixed-point arithmetic; no `float64`)
* **Deployment:** Docker (multi-stage build, final `alpine` image)

---

## 4. Configuration (Environment Variables)
| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | HTTP listen port |
| `API_KEY` | `""` | Required shared secret for `X-API-Key` (empty rejects `/api/v1/*` with `401`) |
| `MAX_CONCURRENT_JOBS` | `3` | Max concurrent PDF render jobs (`503` when full) |
| `MAX_BODY_MB` | `50` | Max compressed and decompressed request body size in MiB (`413` on overflow) |
| `LOG_LEVEL` | `info` | `slog` level (`debug`, `info`, `warn`, `error`) |
| `TMP_DIR` | `""` | Optional temp directory for out-of-order JSON `"data"`/`"model"`/`"balance"` spooling (defaults to OS temp dir) |
| `TEMPLATES_DIR` | `"./templates"` | Directory of declarative `*.json` table templates loaded and validated at startup |

---

## 5. API Specification

### Health Check (Public)
* **Endpoint:** `GET /health`
* **Response:** `200 OK`
```json
{
  "status": "ok",
  "active_jobs": 0,
  "max_jobs": 3
}
```

### List Registered Templates (`X-API-Key` Required)
* **Endpoint:** `GET /api/v1/templates`
* **Response:** `200 OK`
```json
{
  "templates": [
    { "name": "subsidiary_ledger_mu", "mode": "stream", "source": "compiled" },
    { "name": "subsidiary_ledger", "mode": "stream", "source": "compiled" },
    { "name": "journal_memorial", "mode": "stream", "source": "compiled" },
    { "name": "gl_ppn_vs_transaction", "mode": "stream", "source": "compiled" },
    { "name": "pav_outstanding_detail", "mode": "stream", "source": "compiled" },
    { "name": "pav_outstanding_summary", "mode": "stream", "source": "compiled" },
    { "name": "sales_report_detail", "mode": "stream", "source": "compiled" },
    { "name": "sales_report_summary", "mode": "stream", "source": "compiled" },
    { "name": "slip_report", "mode": "stream", "source": "compiled" },
    { "name": "slip_cash_report", "mode": "stream", "source": "compiled" },
    { "name": "slip_bank_report", "mode": "stream", "source": "compiled" },
    { "name": "trial_balance_summary", "mode": "stream", "source": "compiled" },
    { "name": "trial_balance_detail", "mode": "stream", "source": "compiled" },
    { "name": "trial_profit_loss_summary", "mode": "stream", "source": "compiled" },
    { "name": "trial_profit_loss_detail", "mode": "stream", "source": "compiled" },
    { "name": "profit_loss_summary", "mode": "stream", "source": "compiled" },
    { "name": "profit_loss_detail", "mode": "stream", "source": "compiled" },
    { "name": "balance_summary_vertical", "mode": "stream", "source": "compiled" },
    { "name": "balance_summary_horizontal", "mode": "stream", "source": "compiled" },
    { "name": "balance_detail_vertical", "mode": "stream", "source": "compiled" },
    { "name": "balance_detail_horizontal", "mode": "stream", "source": "compiled" },
    { "name": "initial_balance_summary_vertical", "mode": "stream", "source": "compiled" },
    { "name": "initial_balance_summary_horizontal", "mode": "stream", "source": "compiled" },
    { "name": "initial_balance_detail_vertical", "mode": "stream", "source": "compiled" },
    { "name": "initial_balance_detail_horizontal", "mode": "stream", "source": "compiled" },
    { "name": "annual_balance_summary", "mode": "stream", "source": "compiled" },
    { "name": "annual_balance_detail", "mode": "stream", "source": "compiled" },
    { "name": "annual_profit_loss_summary", "mode": "stream", "source": "compiled" },
    { "name": "annual_profit_loss_detail", "mode": "stream", "source": "compiled" },
    { "name": "custom_profit_loss_summary", "mode": "stream", "source": "compiled" },
    { "name": "custom_profit_loss_detail", "mode": "stream", "source": "compiled" },
    { "name": "biaya_tahunan", "mode": "stream", "source": "compiled" },
    { "name": "biaya_bulanan", "mode": "stream", "source": "compiled" },
    { "name": "budgeting", "mode": "stream", "source": "compiled" },
    { "name": "general_ledger", "mode": "stream", "source": "compiled" },
    { "name": "customer_top_up_summary", "mode": "stream", "source": "compiled" },
    { "name": "customer_top_up_detail", "mode": "stream", "source": "compiled" },
    { "name": "deposit_outstanding", "mode": "stream", "source": "compiled" },
    { "name": "dp_outstanding", "mode": "stream", "source": "compiled" },
    { "name": "cndn", "mode": "stream", "source": "compiled" },
    { "name": "tax_number", "mode": "stream", "source": "compiled" },
    { "name": "shipment_outstanding", "mode": "stream", "source": "compiled" },
    { "name": "payment_pembayaran", "mode": "stream", "source": "compiled" },
    { "name": "payment_penjualan", "mode": "stream", "source": "compiled" },
    { "name": "payment_retur_penjualan", "mode": "stream", "source": "compiled" },
    { "name": "payment_uang_muka_dc", "mode": "stream", "source": "compiled" },
    { "name": "annual_cogs", "mode": "stream", "source": "compiled" },
    { "name": "annual_bs", "mode": "stream", "source": "compiled" },
    { "name": "annual_bs_retur", "mode": "stream", "source": "compiled" },
    { "name": "omzet", "mode": "stream", "source": "compiled" },
    { "name": "material_packaging", "mode": "document", "source": "compiled" },
    { "name": "invoice", "mode": "document", "source": "compiled" }
  ]
}
```

### Render Templated PDF Report (`X-API-Key` Required)
* **Endpoints:** `POST /api/v1/reports` or `POST /api/v1/reports/{template}` (URL `{template}` is used as fallback when `"template"` is omitted in JSON)
* **Headers:**
  * `X-API-Key`: `<shared_secret>` (Required)
  * `Content-Type`: `application/json` (Required)
  * `Content-Encoding`: `gzip` (Recommended for payloads > 1 MB)

* **Stream Mode Request Envelope (`subsidiary_ledger_mu` & JSON table templates):**
  Metadata fields may be nested under `"meta"` or sent flat at the top level alongside `"template"` and `"data"` (or `"model"` / `"balance"` / `"profitloss"` / `"rkp"` / `"generalledger"` / `"customerTopUp"`).
```json
{
  "template": "subsidiary_ledger_mu",
  "meta": {
    "report_title": "Subsidiary Ledger Report MU",
    "sDate": "2026-02-01",
    "date": "2026-02-06",
    "countAcc": 0,
    "nameAcc": [],
    "paper": "A4",
    "orientation": "landscape",
    "disposition": "inline",
    "output_filename": "subsidiaryLedger.pdf",
    "logo": "data:image/png;base64,..."
  },
  "data": [
    {
      "indexs": "1",
      "nm_acc": "KAS KANTOR",
      "journal_date": "2026-02-01",
      "journal_id": null,
      "Description": "Initial Balance",
      "Notes": null,
      "transaction_id": null,
      "journalTransactionID": null,
      "debet": "0.00000000",
      "credit": "0.00000000",
      "debet_mu": "0.00000000",
      "credit_mu": "0.00000000",
      "currency_name": "IDR",
      "rate": "0.00000000",
      "no_acc4": "111.01",
      "balance_currency": "0.00000000",
      "balance": "13517300.00000000"
    }
  ]
}
```

* **Document Mode Request Envelope (`invoice` starter):**
  Structured multi-section JSON decoded directly by the template (`company`, `customer`, `items[]`, `tax_rate`, `currency`, `notes`, `paper`, `disposition`, `output_filename`, `logo`).

* **Success Response:**
  * `200 OK`
  * `Content-Type: application/pdf`
  * `Content-Disposition: attachment; filename="..."` (or `inline` / custom `output_filename` when specified)
  * Body: Raw PDF binary stream.

* **Error Responses (`application/json`):**
  * `400 Bad Request` — Unsupported `Content-Type`/`Content-Encoding`, malformed JSON, missing/unknown `template`, invalid `paper` (allowed: `A4`, `A3`, `A1`) / `logo`, or missing required template fields.
  * `401 Unauthorized` — Missing or invalid `X-API-Key`.
  * `413 Payload Too Large` — Exceeds `MAX_BODY_MB` (compressed or decompressed).
  * `503 Service Unavailable` — Concurrency limit reached (`MAX_CONCURRENT_JOBS`).
  * `500 Internal Server Error` — Rendering failure or recovered panic.

---

## 6. Non-Functional Requirements & Guardrails
* **Performance:** Render a 50,000-row `subsidiary_ledger_mu` in under **15 seconds**.
* **Memory Safety:**
  * Stream-parse `data`/`model`/`balance` row-by-row using `json.NewDecoder`; when rows precede `template` or metadata, spool individual rows to a temporary file in `TMP_DIR` to maintain O(1) JSON memory.
  * Cap concurrent PDF generations via a buffered channel semaphore (`MAX_CONCURRENT_JOBS`).
* **Fault Isolation:** Panic recovery middleware catches rendering panics, logs stack traces via `slog`, and returns `500` JSON without dropping connections.
* **Timeouts:**
  * HTTP `ReadTimeout`: `120s`, `WriteTimeout`: `300s`, `IdleTimeout`: `60s`.
